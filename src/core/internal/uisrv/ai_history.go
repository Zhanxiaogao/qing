package uisrv

// AI 对话历史（P2）：按天落 `%APPDATA%\qing\ai-history\YYYY-MM-DD.jsonl`。
//
// 端点（写操作沿用 `/api/*` 的 JSON 约定）：
//
// GET /api/ai/history 取日期列表 + 指定日（默认今天）的记录
// DELETE /api/ai/history?date=… 删除某天（date=all 或不带 = 清空全部）
//
// 开关 = 配置项 `historyEnabled`（默认关；见 ai.Config）。关闭时**不落盘**，
// 但已存在的历史仍可读（否则用户一关开关就看不到旧记录了）。

import (
	"bufio"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"qing/core/internal/ai"
	"qing/core/internal/i18n"
	"qing/core/internal/proxy"
)

const aiHistoryDirName = "ai-history"

// aiHistoryRecord 是一条对话记录（只存「问了什么 / 答了什么」，不存整个消息流）。
type aiHistoryRecord struct {
	// ID 是稳定记录 id：供历史抽屉「删除单条」用。
	// 历史遗留记录没有 id，删除时回退按 ts 匹配。
	ID             string    `json:"id,omitempty"`
	TS             string    `json:"ts"`
	ConversationID string    `json:"conversationId,omitempty"`
	FlowIDs        []string  `json:"flowIds,omitempty"`
	Question       string    `json:"question"`
	Answer         string    `json:"answer"`
	Tools          int       `json:"tools,omitempty"`
	Usage          *ai.Usage `json:"usage,omitempty"`
	// Images 是随该条发过的图片的**文件名**（相对 `ai-history/images/<日期>/`）。
	// 图片本体落盘（按内容 hash 去重），jsonl 只记路径 ⇒ 历史文件保持可读、可单独清理。
	Images []string `json:"images,omitempty"`
}

func (a *Server) aiHistoryDir() string {
	if a.configPath == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(a.configPath), aiHistoryDirName)
}

func (a *Server) aiHistoryFile(day string) string {
	dir := a.aiHistoryDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, day+".jsonl")
}

// appendAIHistory 追加一条记录（失败只记日志，绝不影响对话本身）。
func (a *Server) appendAIHistory(rec aiHistoryRecord) {
	if rec.ID == "" {
		rec.ID = newHistoryID()
	}
	p := a.aiHistoryFile(time.Now().Format("2006-01-02"))
	if p == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	data, err := json.Marshal(rec)
	if err != nil {
		return
	}
	_, _ = f.Write(append(data, '\n'))
}

// newHistoryID 生成一条记录的稳定 id（12 位 hex）。失败时退回纳秒时间戳。
func newHistoryID() string {
	var b [6]byte
	if _, err := cryptorand.Read(b[:]); err != nil {
		return fmt.Sprintf("%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// deleteAIHistoryRecord 从某天的 jsonl 里删掉一条记录（按 id；遗留记录按 ts 匹配）。
// 返回 true = 真的删掉了。文件被删空时连文件一起删（日期列表随之消失）。
func (a *Server) deleteAIHistoryRecord(day, id string) (bool, error) {
	p := a.aiHistoryFile(day)
	if p == "" {
		return false, fmt.Errorf("%s", i18n.T(a.EffectiveLocale(), i18n.KeyCoreErrNoConfigDir))
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	kept := make([]string, 0, 64)
	matched := false
	for _, ln := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(ln)
		if line == "" {
			continue
		}
		var rec aiHistoryRecord
		if json.Unmarshal([]byte(line), &rec) == nil {
			if rec.ID == id || (rec.ID == "" && rec.TS == id) {
				matched = true
				continue
			}
		}
		kept = append(kept, line)
	}
	if !matched {
		return false, nil
	}
	if len(kept) == 0 {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return false, err
		}
		return true, nil
	}
	if err := atomicWriteFile(p, []byte(strings.Join(kept, "\n")+"\n"), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// aiHistoryDates 列出有记录的日期（倒序）。
func (a *Server) aiHistoryDates() []string {
	dir := a.aiHistoryDir()
	if dir == "" {
		return []string{}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []string{}
	}
	days := make([]string, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		days = append(days, strings.TrimSuffix(name, ".jsonl"))
	}
	sort.Sort(sort.Reverse(sort.StringSlice(days)))
	return days
}

func (a *Server) readAIHistory(day string, limit int) []aiHistoryRecord {
	p := a.aiHistoryFile(day)
	if p == "" {
		return []aiHistoryRecord{}
	}
	f, err := os.Open(p)
	if err != nil {
		return []aiHistoryRecord{}
	}
	defer f.Close()
	out := []aiHistoryRecord{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var rec aiHistoryRecord
		if json.Unmarshal([]byte(line), &rec) != nil {
			continue
		}
		out = append(out, rec)
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// aiHistoryImageDir 是某天的图片目录（`ai-history/images/<日期>/`）。
func (a *Server) aiHistoryImageDir(day string) string {
	dir := a.aiHistoryDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "images", day)
}

// saveHistoryImages 把本轮图片落盘（**按内容 hash 去重**），返回文件名列表。
// 任何一张失败都只跳过它，不阻断对话与其它图片。
func (a *Server) saveHistoryImages(imgs []ai.ImageRef) []string {
	if len(imgs) == 0 {
		return nil
	}
	dir := a.aiHistoryImageDir(time.Now().Format("2006-01-02"))
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	out := make([]string, 0, len(imgs))
	for _, im := range imgs {
		data, err := base64.StdEncoding.DecodeString(im.DataBase64)
		if err != nil || len(data) == 0 {
			continue
		}
		sum := sha256.Sum256(data)
		name := hex.EncodeToString(sum[:8]) + "." + imageExtOf(im.MIME) // 16 位 hex，够用且短
		p := filepath.Join(dir, name)
		if _, statErr := os.Stat(p); statErr == nil {
			out = append(out, name) // 去重：同图只存一份
			continue
		}
		if err := atomicWriteFile(p, data, 0o644); err != nil {
			continue
		}
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func imageExtOf(mimeType string) string {
	switch strings.ToLower(strings.TrimPrefix(mimeType, "image/")) {
	case "jpeg", "jpg":
		return "jpg"
	case "webp":
		return "webp"
	case "gif":
		return "gif"
	default:
		return "png"
	}
}

// reHistImageName / reHistImageDate 是**严格白名单**（防目录穿越）。
var (
	reHistImageName = regexp.MustCompile(`^[0-9a-f]{16}\.(png|jpg|webp|gif)$`)
	reHistImageDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// handleAIHistoryImage 读回历史里的一张图片（历史面板的缩略图/大图走它）。
func (a *Server) handleAIHistoryImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	day := strings.TrimSpace(q.Get("date"))
	name := strings.TrimSpace(q.Get("name"))
	if !reHistImageDate.MatchString(day) || !reHistImageName.MatchString(name) {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrInvalidParams), http.StatusBadRequest)
		return
	}
	p := filepath.Join(a.aiHistoryImageDir(day), name)
	data, err := os.ReadFile(p)
	if err != nil {
		http.Error(w, a.tReq(r, i18n.KeyCoreErrImageNotFound), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", mimeOfImageName(name))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(data)
}

func mimeOfImageName(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	default:
		return "image/png"
	}
}

func (a *Server) handleAIHistory(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		day := strings.TrimSpace(r.URL.Query().Get("date"))
		if day == "" {
			day = time.Now().Format("2006-01-02")
		}
		writeJSON(w, 200, map[string]any{
			"dates":   a.aiHistoryDates(),
			"date":    day,
			"records": a.readAIHistory(day, 200),
			"enabled": a.aiStore.Snapshot().HistoryEnabled,
		})

	case http.MethodDelete:
		day := strings.TrimSpace(r.URL.Query().Get("date"))
		if id := strings.TrimSpace(r.URL.Query().Get("id")); id != "" {
			if day == "" {
				day = time.Now().Format("2006-01-02")
			}
			ok, err := a.deleteAIHistoryRecord(day, id)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if !ok {
				http.Error(w, a.tReq(r, i18n.KeyCoreErrRecordNotFound), http.StatusNotFound)
				return
			}
			writeJSON(w, 200, map[string]string{"status": "ok", "deleted": id})
			return
		}
		dir := a.aiHistoryDir()
		if dir == "" {
			http.Error(w, a.tReq(r, i18n.KeyCoreErrNoConfigDir), http.StatusBadRequest)
			return
		}
		if day == "" || day == "all" {
			if err := os.RemoveAll(dir); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			writeJSON(w, 200, map[string]string{"status": "ok", "cleared": "all"})
			return
		}
		if err := os.Remove(a.aiHistoryFile(day)); err != nil && !os.IsNotExist(err) {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, 200, map[string]string{"status": "ok", "cleared": day})

	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// aiHistoryFromMessages 从「本轮追加的消息」里抽出要留档的内容。
// 约定：最后一条 assistant（无 tool calls）是最终回答；其余 assistant 视为中间步骤。
func aiHistoryFromMessages(msgs []ai.Message) (answer string, tools int) {
	for _, m := range msgs {
		if m.Role == ai.RoleAssistant {
			if len(m.ToolCalls) > 0 {
				tools += len(m.ToolCalls)
				continue
			}
			if strings.TrimSpace(m.Content) != "" {
				answer = m.Content
			}
		}
	}
	return answer, tools
}

var _ = fmt.Sprintf
var _ = proxy.Flow{}
