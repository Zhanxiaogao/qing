package uisrv

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"qing/core/internal/appver"
	"qing/core/internal/i18n"
	"strings"
	"sync"
	"time"
)

const (
	updateDownloadMaxSize      = 512 << 20 // 512 MiB 硬上限，防止异常响应撑爆磁盘
	updateChecksumFetchTimeout = 8 * time.Second
)

var updateDownloadHeaderTimeout = 12 * time.Second

// updateDownloadsDirFunc 返回桌面端安装包默认保存目录，允许单测注入临时目录。
var updateDownloadsDirFunc = defaultDownloadsDir

// updateAllowInsecureLocalURLForTest 仅用于单测连接 httptest 本地服务。
var updateAllowInsecureLocalURLForTest = false

type updateDownloadCandidate struct {
	SourceID string
	URL      string
}

type updateDownloadStatus struct {
	OK            bool   `json:"ok"`
	State         string `json:"state"` // idle | starting | downloading | verifying | done | error | cancelled
	AssetName     string `json:"assetName,omitempty"`
	FilePath      string `json:"filePath,omitempty"`
	BytesDone     int64  `json:"bytesDone"`
	BytesTotal    int64  `json:"bytesTotal"`
	SpeedBps      int64  `json:"speedBps"`
	Attempt       int    `json:"attempt"`
	TotalAttempts int    `json:"totalAttempts"`
	CurrentSource string `json:"currentSource,omitempty"`
	SHA256        string `json:"sha256,omitempty"`
	Verified      bool   `json:"verified"`
	Reused        bool   `json:"reused"`
	MissingSHA    bool   `json:"missingSha,omitempty"`
	OfficialURL   string `json:"officialUrl,omitempty"`
	Error         string `json:"error,omitempty"`
}

// updateRuntimeState 持有最近一次检查更新的产物缓存与当前内置下载任务状态。
type updateRuntimeState struct {
	mu           sync.Mutex
	lastSnapshot *updateCheckResponse
	status       updateDownloadStatus
	cancelFunc   context.CancelFunc
	runSeq       uint64
}

func (u *updateRuntimeState) storeSnapshot(resp updateCheckResponse) {
	cp := resp
	cp.Assets = append([]updateAssetInfo(nil), resp.Assets...)
	cp.Mirrors = append([]string(nil), resp.Mirrors...)
	u.mu.Lock()
	u.lastSnapshot = &cp
	u.mu.Unlock()
}

func (u *updateRuntimeState) findAsset(name string) (asset updateAssetInfo, checksumAsset *updateAssetInfo, mirrors []string, ok bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.lastSnapshot == nil {
		return updateAssetInfo{}, nil, nil, false
	}
	target := strings.TrimSpace(name)
	for i := range u.lastSnapshot.Assets {
		it := u.lastSnapshot.Assets[i]
		if it.Kind == "checksum" && checksumAsset == nil && strings.Contains(strings.ToLower(it.Name), "sha256") {
			c := it
			checksumAsset = &c
		}
		if it.Name == target {
			asset = it
			ok = true
		}
	}
	mirrors = append([]string(nil), u.lastSnapshot.Mirrors...)
	return asset, checksumAsset, mirrors, ok
}

func (u *updateRuntimeState) getStatus() updateDownloadStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	st := u.status
	st.OK = true
	if st.State == "" {
		st.State = "idle"
	}
	return st
}

func defaultDownloadsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return "", fmt.Errorf("resolve user home: %w", err)
	}
	dir := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func sanitizeDownloadFileName(raw string) string {
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "" || base == "." || base == ".." || strings.ContainsAny(base, `/\:*?"<>|`) {
		return ""
	}
	return base
}

func buildDownloadCandidates(asset updateAssetInfo, sourceMode, customMirror string, mirrors []string, proxyMode string) []updateDownloadCandidate {
	gh := strings.TrimSpace(asset.GitHubURL)
	if gh == "" {
		gh = strings.TrimSpace(asset.DownloadURL)
	}
	var out []updateDownloadCandidate
	seen := make(map[string]struct{}, 8)
	add := func(srcID, rawURL string) {
		u := strings.TrimSpace(rawURL)
		if u == "" {
			return
		}
		if !updateAllowInsecureLocalURLForTest && !isSafePublicHTTPSURL(u) {
			return
		}
		if _, dup := seen[u]; dup {
			return
		}
		seen[u] = struct{}{}
		out = append(out, updateDownloadCandidate{SourceID: srcID, URL: u})
	}

	addCN := func() {
		for _, cu := range asset.CNURLs {
			add("cnb", cu)
		}
	}
	addCustom := func() {
		if customMirror != "" && gh != "" {
			add("custom", customMirror+gh)
		}
	}
	addMirrors := func() {
		ms := mirrors
		if len(ms) == 0 && !updateAllowInsecureLocalURLForTest {
			ms = appver.DefaultMirrors()
		}
		for _, m := range ms {
			if gh != "" {
				add("mirror", m+gh)
			}
		}
	}
	addGitHub := func() {
		add("github", gh)
	}

	switch sourceMode {
	case updateSourceGitHub:
		addGitHub()
	case updateSourceCustom:
		addCustom()
		addCN()
		addMirrors()
		addGitHub()
	case updateSourceCN:
		addCN()
		addCustom()
		addMirrors()
		addGitHub()
	default: // auto
		if proxyMode == updateProxyUpstream || proxyMode == updateProxySystem {
			addGitHub()
			addCN()
			addMirrors()
		} else {
			addCN()
			addCustom()
			addMirrors()
			addGitHub()
		}
	}
	return out
}

// handleUpdateDownloadStart 启动应用内流式安装包下载（仅允许下载最近一次检查更新缓存中的产物）。
func (a *Server) handleUpdateDownloadStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "application/json") {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]any{"ok": false, "error": "content-type must be application/json"})
		return
	}

	var req struct {
		Name         string `json:"name"`
		Source       string `json:"source"`
		CustomMirror string `json:"customMirror"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreUpdDlInvalidReq)})
		return
	}

	asset, checksumAsset, mirrors, ok := a.updState.findAsset(req.Name)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreUpdDlInvalidReq)})
		return
	}
	safeName := sanitizeDownloadFileName(asset.Name)
	if safeName == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": a.tReq(r, i18n.KeyCoreUpdDlInvalidReq)})
		return
	}

	sourceMode, customMirror := a.updateSourceConfig()
	if m := normalizeUpdateSourceMode(req.Source); m != "" && strings.TrimSpace(req.Source) != "" {
		sourceMode = m
	}
	if strings.TrimSpace(req.CustomMirror) != "" {
		if norm, err := normalizeCustomMirrorPrefix(req.CustomMirror); err == nil {
			customMirror = norm
		}
	}

	cli, proxyMode := a.newUpdateHTTPClient(0)
	// 若走 GitHub API 兜底导致产物缺少 SHA256，先尝试从同版本的 SHA256SUMS.txt 补齐校验值。
	expectedSHA := normalizeSHA256(asset.SHA256)
	if expectedSHA == "" && checksumAsset != nil {
		expectedSHA = a.fetchSHA256ForAsset(r.Context(), cli, checksumAsset, asset.Name, sourceMode, customMirror, mirrors, proxyMode)
	}
	officialURL := strings.TrimSpace(asset.GitHubURL)
	if officialURL == "" {
		officialURL = strings.TrimSpace(asset.DownloadURL)
	}
	if expectedSHA == "" {
		writeJSON(w, http.StatusOK, updateDownloadStatus{
			OK:          false,
			State:       "error",
			AssetName:   safeName,
			MissingSHA:  true,
			OfficialURL: officialURL,
			Error:       a.tReq(r, i18n.KeyCoreUpdDlMissingSha),
		})
		return
	}

	dlDir, err := updateDownloadsDirFunc()
	if err != nil {
		writeJSON(w, http.StatusOK, updateDownloadStatus{
			OK:        false,
			State:     "error",
			AssetName: safeName,
			Error:     a.tReq(r, i18n.KeyCoreUpdDlDirFail, "err", err),
		})
		return
	}
	finalPath := filepath.Join(dlDir, safeName)

	// 目标目录已存在同名且 SHA256 一致的文件时直接秒复用。
	if existingSHA, serr := computeFileSHA256(finalPath); serr == nil && existingSHA == expectedSHA {
		fi, _ := os.Stat(finalPath)
		var sz int64
		if fi != nil {
			sz = fi.Size()
		}
		st := updateDownloadStatus{
			OK:         true,
			State:      "done",
			AssetName:  safeName,
			FilePath:   finalPath,
			BytesDone:  sz,
			BytesTotal: sz,
			SHA256:     expectedSHA,
			Verified:   true,
			Reused:     true,
		}
		a.updState.mu.Lock()
		if a.updState.cancelFunc == nil {
			a.updState.status = st
		}
		a.updState.mu.Unlock()
		writeJSON(w, http.StatusOK, st)
		return
	}

	candidates := buildDownloadCandidates(asset, sourceMode, customMirror, mirrors, proxyMode)
	if len(candidates) == 0 {
		writeJSON(w, http.StatusOK, updateDownloadStatus{
			OK:          false,
			State:       "error",
			AssetName:   safeName,
			OfficialURL: officialURL,
			Error:       a.tReq(r, i18n.KeyCoreUpdDlNoSources),
		})
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.updState.mu.Lock()
	if a.updState.cancelFunc != nil && (a.updState.status.State == "starting" || a.updState.status.State == "downloading" || a.updState.status.State == "verifying") {
		a.updState.mu.Unlock()
		cancel()
		writeJSON(w, http.StatusConflict, map[string]any{
			"ok":    false,
			"error": a.tReq(r, i18n.KeyCoreUpdDlBusy),
		})
		return
	}
	a.updState.runSeq++
	seq := a.updState.runSeq
	a.updState.cancelFunc = cancel
	a.updState.status = updateDownloadStatus{
		OK:            true,
		State:         "starting",
		AssetName:     safeName,
		FilePath:      finalPath,
		BytesTotal:    asset.Size,
		Attempt:       1,
		TotalAttempts: len(candidates),
		CurrentSource: candidates[0].SourceID,
		SHA256:        expectedSHA,
		OfficialURL:   officialURL,
	}
	initSt := a.updState.status
	a.updState.mu.Unlock()

	errCancelled := a.tReq(r, i18n.KeyCoreUpdDlCancelled)
	errMismatch := a.tReq(r, i18n.KeyCoreUpdDlShaMismatch)
	loc := a.RequestLocale(r)

	go a.runUpdateDownload(ctx, seq, cli, candidates, finalPath, expectedSHA, asset.Size, officialURL, loc, errCancelled, errMismatch)
	writeJSON(w, http.StatusOK, initSt)
}

func (a *Server) handleUpdateDownloadStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, a.updState.getStatus())
}

func (a *Server) handleUpdateDownloadCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	a.updState.mu.Lock()
	cancel := a.updState.cancelFunc
	a.updState.cancelFunc = nil
	if a.updState.status.State == "starting" || a.updState.status.State == "downloading" || a.updState.status.State == "verifying" {
		a.updState.status.State = "cancelled"
		a.updState.status.Error = a.tReq(r, i18n.KeyCoreUpdDlCancelled)
	}
	st := a.updState.status
	st.OK = true
	a.updState.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, st)
}

func (a *Server) runUpdateDownload(
	ctx context.Context,
	seq uint64,
	cli *http.Client,
	candidates []updateDownloadCandidate,
	finalPath string,
	expectedSHA string,
	expectedSize int64,
	officialURL string,
	loc string,
	errCancelled string,
	errMismatch string,
) {
	defer func() {
		a.updState.mu.Lock()
		if a.updState.runSeq == seq {
			a.updState.cancelFunc = nil
		}
		a.updState.mu.Unlock()
	}()

	partPath := finalPath + ".part"
	var lastErr string

	for idx, cand := range candidates {
		if ctx.Err() != nil {
			_ = os.Remove(partPath)
			a.setDownloadTerminal(seq, "cancelled", errCancelled, "")
			return
		}
		a.updState.mu.Lock()
		if a.updState.runSeq != seq {
			a.updState.mu.Unlock()
			return
		}
		a.updState.status.State = "starting"
		a.updState.status.Attempt = idx + 1
		a.updState.status.TotalAttempts = len(candidates)
		a.updState.status.CurrentSource = cand.SourceID
		a.updState.status.BytesDone = 0
		a.updState.status.SpeedBps = 0
		a.updState.mu.Unlock()

		gotSHA, totalBytes, err := a.downloadOneCandidate(ctx, seq, cli, cand.URL, partPath, expectedSize)
		if err != nil {
			_ = os.Remove(partPath)
			if ctx.Err() != nil {
				a.setDownloadTerminal(seq, "cancelled", errCancelled, "")
				return
			}
			lastErr = err.Error()
			continue
		}

		a.updState.mu.Lock()
		if a.updState.runSeq == seq {
			a.updState.status.State = "verifying"
		}
		a.updState.mu.Unlock()

		if gotSHA != expectedSHA {
			_ = os.Remove(partPath)
			lastErr = errMismatch
			continue
		}

		if err := atomicPromoteDownload(partPath, finalPath); err != nil {
			_ = os.Remove(partPath)
			lastErr = err.Error()
			continue
		}

		a.updState.mu.Lock()
		if a.updState.runSeq == seq {
			a.updState.status.State = "done"
			a.updState.status.FilePath = finalPath
			a.updState.status.BytesDone = totalBytes
			if a.updState.status.BytesTotal <= 0 {
				a.updState.status.BytesTotal = totalBytes
			}
			a.updState.status.SpeedBps = 0
			a.updState.status.Verified = true
			a.updState.status.Reused = false
			a.updState.status.Error = ""
			a.updState.status.OfficialURL = officialURL
		}
		a.updState.mu.Unlock()
		return
	}

	_ = os.Remove(partPath)
	msg := i18n.T(loc, i18n.KeyCoreUpdDlAllFailed, "err", lastErr)
	a.setDownloadTerminal(seq, "error", msg, officialURL)
}

func (a *Server) setDownloadTerminal(seq uint64, state, errMsg, officialURL string) {
	a.updState.mu.Lock()
	defer a.updState.mu.Unlock()
	if a.updState.runSeq != seq {
		return
	}
	a.updState.status.State = state
	a.updState.status.SpeedBps = 0
	a.updState.status.Error = errMsg
	if officialURL != "" {
		a.updState.status.OfficialURL = officialURL
	}
}

func (a *Server) downloadOneCandidate(
	ctx context.Context,
	seq uint64,
	cli *http.Client,
	rawURL string,
	partPath string,
	hintSize int64,
) (shaHex string, written int64, err error) {
	// 仅对响应头阶段加短超时，避免下载大包时整包触发固定总超时。
	reqCtx, cancelReq := context.WithCancelCause(ctx)
	defer cancelReq(nil)

	headerTimer := time.AfterFunc(updateDownloadHeaderTimeout, func() {
		cancelReq(context.DeadlineExceeded)
	})
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		headerTimer.Stop()
		return "", 0, err
	}
	req.Header.Set("User-Agent", "qing/"+appver.Current())

	resp, err := cli.Do(req)
	stopped := headerTimer.Stop()
	if err != nil {
		if ctx.Err() == nil && errors.Is(context.Cause(reqCtx), context.DeadlineExceeded) {
			return "", 0, fmt.Errorf("response header timeout: %w", context.DeadlineExceeded)
		}
		return "", 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if !stopped && ctx.Err() == nil {
		return "", 0, fmt.Errorf("response header timeout: %w", context.DeadlineExceeded)
	}

	if resp.StatusCode != http.StatusOK {
		return "", 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = hintSize
	}
	if total > updateDownloadMaxSize {
		return "", 0, fmt.Errorf("file size exceeds limit (%d)", total)
	}

	_ = os.Remove(partPath)
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", 0, err
	}
	closed := false
	defer func() {
		if !closed {
			_ = f.Close()
		}
	}()

	hasher := sha256.New()
	buf := make([]byte, 32*1024)
	startAt := time.Now()
	lastTick := startAt

	a.updState.mu.Lock()
	if a.updState.runSeq == seq {
		a.updState.status.State = "downloading"
		a.updState.status.BytesTotal = total
	}
	a.updState.mu.Unlock()

	for {
		if ctx.Err() != nil {
			return "", written, ctx.Err()
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > updateDownloadMaxSize {
				return "", written, errors.New("download exceeded max size limit")
			}
			if _, werr := f.Write(buf[:n]); werr != nil {
				return "", written, werr
			}
			_, _ = hasher.Write(buf[:n])

			now := time.Now()
			if now.Sub(lastTick) >= 120*time.Millisecond {
				elapsed := now.Sub(startAt).Seconds()
				var speed int64
				if elapsed > 0.05 {
					speed = int64(float64(written) / elapsed)
				}
				a.updState.mu.Lock()
				if a.updState.runSeq == seq {
					a.updState.status.BytesDone = written
					if total > 0 {
						a.updState.status.BytesTotal = total
					}
					a.updState.status.SpeedBps = speed
				}
				a.updState.mu.Unlock()
				lastTick = now
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", written, rerr
		}
	}

	if err := f.Sync(); err != nil {
		return "", written, err
	}
	if err := f.Close(); err != nil {
		return "", written, err
	}
	closed = true
	return strings.ToLower(hex.EncodeToString(hasher.Sum(nil))), written, nil
}

func atomicPromoteDownload(partPath, finalPath string) error {
	if err := os.Rename(partPath, finalPath); err == nil {
		return nil
	}
	// Windows 下目标文件已存在时 os.Rename 会失败，先清理旧文件再落盘。
	_ = os.Remove(finalPath)
	return os.Rename(partPath, finalPath)
}

func computeFileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return strings.ToLower(hex.EncodeToString(h.Sum(nil))), nil
}

func (a *Server) fetchSHA256ForAsset(
	parentCtx context.Context,
	cli *http.Client,
	checksumAsset *updateAssetInfo,
	targetName string,
	sourceMode, customMirror string,
	mirrors []string,
	proxyMode string,
) string {
	cands := buildDownloadCandidates(*checksumAsset, sourceMode, customMirror, mirrors, proxyMode)
	for _, c := range cands {
		ctx, cancel := context.WithTimeout(parentCtx, updateChecksumFetchTimeout)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("User-Agent", "qing/"+appver.Current())
		resp, err := cli.Do(req)
		if err != nil {
			cancel()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			cancel()
			continue
		}
		body, rerr := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		_ = resp.Body.Close()
		cancel()
		if rerr != nil {
			continue
		}
		if sha := parseSHA256FromSums(string(body), targetName); sha != "" {
			return sha
		}
	}
	return ""
}

func parseSHA256FromSums(text, targetName string) string {
	want := strings.TrimSpace(targetName)
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		digest := normalizeSHA256(fields[0])
		if digest == "" {
			continue
		}
		fname := strings.TrimPrefix(strings.TrimSpace(fields[len(fields)-1]), "*")
		if filepath.Base(fname) == want {
			return digest
		}
	}
	return ""
}
