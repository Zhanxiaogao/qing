//go:build windows

package tun

// Windows 按需 UAC 提权 Helper 客户端与受保护 Named Pipe IPC 通道。

import (
	"bufio"
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modShell32TUN                   = windows.NewLazySystemDLL("shell32.dll")
	procShellExecuteExW             = modShell32TUN.NewProc("ShellExecuteExW")
	modKernel32TUN                  = windows.NewLazySystemDLL("kernel32.dll")
	procGetNamedPipeClientProcessId = modKernel32TUN.NewProc("GetNamedPipeClientProcessId")
)

const (
	seeMaskNoCloseProcess = 0x00000040
	seeMaskFlagNoUI       = 0x00000400
	swHide                = 0
	errCancelled          = 1223 // ERROR_CANCELLED（用户取消 UAC 弹窗）

	fileFlagFirstPipeInstance = 0x00080000
	maxTUNFrameSize           = 65536
)

type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       windows.Handle
}

type helperBootstrap struct {
	ParentPID int    `json:"parentPid"`
	CtrlPipe  string `json:"ctrlPipe"`
	DataPipe  string `json:"dataPipe"`
	Token     string `json:"token"`
}

type helperHandshake struct {
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

type helperRequest struct {
	Cmd               string   `json:"cmd"` // "ping" | "start" | "stop" | "recover" | "shutdown"
	Config            Config   `json:"config,omitempty"`
	SnapshotPath      string   `json:"snapshotPath,omitempty"`
	OutboundIndex     uint32   `json:"outboundIndex,omitempty"`
	OutboundIPv6Index uint32   `json:"outboundIpv6Index,omitempty"`
	InterfaceName     string   `json:"interfaceName,omitempty"`
	Routes            []string `json:"routes,omitempty"`
}

type helperResponse struct {
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	LUID      uint64 `json:"luid,omitempty"`
	Recovered bool   `json:"recovered,omitempty"`
}

// helperClient 管理与提权 Helper 子进程的受保护控制管道与数据管道。
type helperClient struct {
	mu       sync.Mutex
	cmdMu    sync.Mutex
	ctrlFile *os.File
	ctrlRd   *bufio.Reader
	dataFile *os.File
	procH    windows.Handle
	helperID uint32
	closed   atomic.Bool
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func currentUserSIDString() (string, error) {
	tok := windows.GetCurrentProcessToken()
	usr, err := tok.GetTokenUser()
	if err != nil {
		return "", err
	}
	return usr.User.Sid.String(), nil
}

func buildOwnerOnlySecurityAttributes() (*windows.SecurityAttributes, error) {
	sidStr, err := currentUserSIDString()
	if err != nil {
		return nil, err
	}
	// 仅允许 BUILTIN\Administrators (BA)、Owner (OW) 与当前用户 SID 完全访问，拒绝其他账户与低完整性沙箱。
	sddl := fmt.Sprintf("D:(A;;GA;;;BA)(A;;GA;;;OW)(A;;GA;;;%s)", sidStr)
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return nil, err
	}
	return &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
		InheritHandle:      0,
	}, nil
}

func createSecureNamedPipe(pipeName string, sa *windows.SecurityAttributes) (windows.Handle, error) {
	ptr, err := windows.UTF16PtrFromString(pipeName)
	if err != nil {
		return windows.InvalidHandle, err
	}
	openMode := uint32(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_OVERLAPPED | fileFlagFirstPipeInstance)
	pipeMode := uint32(windows.PIPE_TYPE_BYTE | windows.PIPE_READMODE_BYTE | windows.PIPE_WAIT)
	h, err := windows.CreateNamedPipe(ptr, openMode, pipeMode, 1, 65536, 65536, 0, sa)
	if err != nil {
		return windows.InvalidHandle, fmt.Errorf("CreateNamedPipe(%s): %w", pipeName, err)
	}
	return h, nil
}

func acceptNamedPipeWithTimeout(h windows.Handle, timeout time.Duration) error {
	evt, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(evt)

	var ov windows.Overlapped
	ov.HEvent = evt
	err = windows.ConnectNamedPipe(h, &ov)
	if err == nil || errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
		return nil
	}
	if !errors.Is(err, windows.ERROR_IO_PENDING) {
		return fmt.Errorf("ConnectNamedPipe: %w", err)
	}
	waitMs := uint32(timeout.Milliseconds())
	if waitMs == 0 {
		waitMs = 15000
	}
	rc, werr := windows.WaitForSingleObject(evt, waitMs)
	if rc == windows.WAIT_OBJECT_0 {
		var transferred uint32
		return windows.GetOverlappedResult(h, &ov, &transferred, false)
	}
	_ = windows.CancelIoEx(h, &ov)
	if werr != nil {
		return werr
	}
	return errors.New("timed out waiting for elevated TUN helper connection")
}

func getNamedPipeClientPID(h windows.Handle) (uint32, error) {
	var pid uint32
	r1, _, err := procGetNamedPipeClientProcessId.Call(uintptr(h), uintptr(unsafe.Pointer(&pid)))
	if r1 == 0 {
		return 0, fmt.Errorf("GetNamedPipeClientProcessId: %w", err)
	}
	return pid, nil
}

func isProcessElevatedByPID(pid uint32) bool {
	if pid == 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var tok windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &tok); err != nil {
		return false
	}
	defer tok.Close()
	return tok.IsElevated()
}

func helperBootstrapDir() string {
	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		if d, err := os.UserCacheDir(); err == nil && d != "" {
			base = d
		} else {
			base = os.TempDir()
		}
	}
	return filepath.Join(base, "qing", "run")
}

// launchElevatedHelper 通过 ShellExecuteExW("runas") 弹 UAC 拉起当前可执行文件的 --tun-helper 模式，
// 并完成双向 Named Pipe 创建、Token 与对端 PID/管理员权限握手校验。
func launchElevatedHelper() (*helperClient, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("failed to resolve executable path: %w", err)
	}
	nonce, err := randomHex(8)
	if err != nil {
		return nil, err
	}
	token, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	pid := os.Getpid()
	ctrlPipe := fmt.Sprintf(`\\.\pipe\qing-tun-ctrl-%d-%s`, pid, nonce)
	dataPipe := fmt.Sprintf(`\\.\pipe\qing-tun-data-%d-%s`, pid, nonce)

	sa, err := buildOwnerOnlySecurityAttributes()
	if err != nil {
		return nil, fmt.Errorf("failed to build pipe security descriptor: %w", err)
	}
	ctrlH, err := createSecureNamedPipe(ctrlPipe, sa)
	if err != nil {
		return nil, err
	}
	dataH, err := createSecureNamedPipe(dataPipe, sa)
	if err != nil {
		_ = windows.CloseHandle(ctrlH)
		return nil, err
	}

	runDir := helperBootstrapDir()
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		_ = windows.CloseHandle(ctrlH)
		_ = windows.CloseHandle(dataH)
		return nil, err
	}
	bootPath := filepath.Join(runDir, fmt.Sprintf("tun-helper-%d-%s.json", pid, nonce))
	bootBytes, _ := json.Marshal(helperBootstrap{
		ParentPID: pid,
		CtrlPipe:  ctrlPipe,
		DataPipe:  dataPipe,
		Token:     token,
	})
	if err := os.WriteFile(bootPath, bootBytes, 0o600); err != nil {
		_ = windows.CloseHandle(ctrlH)
		_ = windows.CloseHandle(dataH)
		return nil, err
	}
	defer func() { _ = os.Remove(bootPath) }()

	// 先在后台等待两个管道接入，避免 ShellExecuteExW 返回后竞态错过连接
	type acceptRes struct {
		err error
	}
	ctrlCh := make(chan acceptRes, 1)
	dataCh := make(chan acceptRes, 1)
	go func() { ctrlCh <- acceptRes{err: acceptNamedPipeWithTimeout(ctrlH, 25*time.Second)} }()
	go func() { dataCh <- acceptRes{err: acceptNamedPipeWithTimeout(dataH, 25*time.Second)} }()

	verbPtr, _ := windows.UTF16PtrFromString("runas")
	filePtr, _ := windows.UTF16PtrFromString(exe)
	params := fmt.Sprintf(`--tun-helper --bootstrap "%s"`, bootPath)
	paramPtr, _ := windows.UTF16PtrFromString(params)
	dirPtr, _ := windows.UTF16PtrFromString(filepath.Dir(exe))

	sei := shellExecuteInfoW{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		fMask:        seeMaskNoCloseProcess | seeMaskFlagNoUI,
		lpVerb:       verbPtr,
		lpFile:       filePtr,
		lpParameters: paramPtr,
		lpDirectory:  dirPtr,
		nShow:        swHide,
	}
	r1, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r1 == 0 {
		_ = windows.CloseHandle(ctrlH)
		_ = windows.CloseHandle(dataH)
		if errno, ok := callErr.(syscall.Errno); ok && errno == errCancelled {
			return nil, ErrElevationCancelled
		}
		return nil, fmt.Errorf("failed to request administrator elevation: %v", callErr)
	}

	cleanupAll := func() {
		_ = windows.CloseHandle(ctrlH)
		_ = windows.CloseHandle(dataH)
		if sei.hProcess != 0 {
			_ = windows.TerminateProcess(sei.hProcess, 1)
			_ = windows.CloseHandle(sei.hProcess)
		}
	}

	if r := <-ctrlCh; r.err != nil {
		cleanupAll()
		return nil, r.err
	}
	if r := <-dataCh; r.err != nil {
		cleanupAll()
		return nil, r.err
	}

	ctrlPID, err := getNamedPipeClientPID(ctrlH)
	if err != nil {
		cleanupAll()
		return nil, err
	}
	dataPID, err := getNamedPipeClientPID(dataH)
	if err != nil || ctrlPID == 0 || ctrlPID != dataPID {
		cleanupAll()
		return nil, errors.New("TUN helper pipe client PID mismatch")
	}
	if !isProcessElevatedByPID(ctrlPID) {
		cleanupAll()
		return nil, errors.New("TUN helper process is not elevated")
	}

	ctrlFile := os.NewFile(uintptr(ctrlH), ctrlPipe)
	dataFile := os.NewFile(uintptr(dataH), dataPipe)
	ctrlRd := bufio.NewReaderSize(ctrlFile, 16*1024)
	dataRd := bufio.NewReaderSize(dataFile, 16*1024)

	if err := verifyPipeHandshake(ctrlFile, ctrlRd, token, ctrlPID); err != nil {
		_ = ctrlFile.Close()
		_ = dataFile.Close()
		if sei.hProcess != 0 {
			_ = windows.CloseHandle(sei.hProcess)
		}
		return nil, err
	}
	if err := verifyPipeHandshake(dataFile, dataRd, token, ctrlPID); err != nil {
		_ = ctrlFile.Close()
		_ = dataFile.Close()
		if sei.hProcess != 0 {
			_ = windows.CloseHandle(sei.hProcess)
		}
		return nil, err
	}

	return &helperClient{
		ctrlFile: ctrlFile,
		ctrlRd:   ctrlRd,
		dataFile: dataFile,
		procH:    sei.hProcess,
		helperID: ctrlPID,
	}, nil
}

func verifyPipeHandshake(f *os.File, rd *bufio.Reader, expectedToken string, expectedPID uint32) error {
	_ = f.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer func() { _ = f.SetReadDeadline(time.Time{}) }()

	line, err := rd.ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("failed to read TUN helper handshake: %w", err)
	}
	var hs helperHandshake
	if err := json.Unmarshal(line, &hs); err != nil {
		return fmt.Errorf("failed to decode TUN helper handshake: %w", err)
	}
	if uint32(hs.PID) != expectedPID {
		return fmt.Errorf("TUN helper handshake PID mismatch: got=%d want=%d", hs.PID, expectedPID)
	}
	if subtle.ConstantTimeCompare([]byte(hs.Token), []byte(expectedToken)) != 1 {
		return errors.New("TUN helper handshake token verification failed")
	}
	return nil
}

func (c *helperClient) isAlive() bool {
	if c == nil || c.closed.Load() {
		return false
	}
	if c.procH != 0 {
		var code uint32
		if err := windows.GetExitCodeProcess(c.procH, &code); err != nil || code != 259 {
			return false
		}
	}
	return true
}

func (c *helperClient) call(req helperRequest, timeout time.Duration) (helperResponse, error) {
	var resp helperResponse
	if c == nil || c.closed.Load() {
		return resp, errors.New("helper client closed")
	}
	c.cmdMu.Lock()
	defer c.cmdMu.Unlock()

	raw, err := json.Marshal(req)
	if err != nil {
		return resp, err
	}
	raw = append(raw, '\n')
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	_ = c.ctrlFile.SetDeadline(time.Now().Add(timeout))
	defer func() { _ = c.ctrlFile.SetDeadline(time.Time{}) }()

	if _, err := c.ctrlFile.Write(raw); err != nil {
		return resp, err
	}
	line, err := c.ctrlRd.ReadBytes('\n')
	if err != nil {
		return resp, err
	}
	if err := json.Unmarshal(line, &resp); err != nil {
		return resp, err
	}
	if !resp.OK {
		if resp.Error == "" {
			resp.Error = "helper command failed"
		}
		return resp, errors.New(resp.Error)
	}
	return resp, nil
}

func (c *helperClient) close() {
	if c == nil || !c.closed.CompareAndSwap(false, true) {
		return
	}
	_, _ = c.call(helperRequest{Cmd: "shutdown"}, 2*time.Second)
	if c.ctrlFile != nil {
		_ = c.ctrlFile.Close()
	}
	if c.dataFile != nil {
		_ = c.dataFile.Close()
	}
	if c.procH != 0 {
		_ = windows.CloseHandle(c.procH)
	}
}

// pipePacketDevice 把双向帧协议（uint32 LE length + raw IP packet）适配为 io.ReadWriteCloser，
// 供主进程 gVisor 协议栈与提权 Helper 之间无损交换原始 IPv4/IPv6 包。
type pipePacketDevice struct {
	rw      io.ReadWriteCloser
	writeMu sync.Mutex
	closed  atomic.Bool
	onStop  func() error
}

func newPipePacketDevice(rw io.ReadWriteCloser, onStop func() error) *pipePacketDevice {
	return &pipePacketDevice{
		rw:     rw,
		onStop: onStop,
	}
}

func (d *pipePacketDevice) Read(p []byte) (int, error) {
	if d.closed.Load() {
		return 0, io.EOF
	}
	var hdr [4]byte
	if _, err := io.ReadFull(d.rw, hdr[:]); err != nil {
		return 0, err
	}
	n := int(binary.LittleEndian.Uint32(hdr[:]))
	if n == 0 {
		// 0 长度帧为单次会话结束哨兵，保持底层管道可复用于后续重开
		return 0, io.EOF
	}
	if n > maxTUNFrameSize {
		return 0, fmt.Errorf("invalid TUN frame size: %d", n)
	}
	if n <= len(p) {
		if _, err := io.ReadFull(d.rw, p[:n]); err != nil {
			return 0, err
		}
		return n, nil
	}
	tmp := make([]byte, n)
	if _, err := io.ReadFull(d.rw, tmp); err != nil {
		return 0, err
	}
	return copy(p, tmp), nil
}

func (d *pipePacketDevice) Write(p []byte) (int, error) {
	if d.closed.Load() {
		return 0, io.ErrClosedPipe
	}
	if len(p) == 0 || len(p) > maxTUNFrameSize {
		return 0, fmt.Errorf("invalid outgoing packet length: %d", len(p))
	}
	d.writeMu.Lock()
	defer d.writeMu.Unlock()
	if d.closed.Load() {
		return 0, io.ErrClosedPipe
	}
	var hdr [4]byte
	binary.LittleEndian.PutUint32(hdr[:], uint32(len(p)))
	if _, err := d.rw.Write(hdr[:]); err != nil {
		return 0, err
	}
	if _, err := d.rw.Write(p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (d *pipePacketDevice) Close() error {
	if !d.closed.CompareAndSwap(false, true) {
		return nil
	}
	if d.onStop != nil {
		return d.onStop()
	}
	return nil
}
