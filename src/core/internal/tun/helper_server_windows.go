//go:build windows

package tun

// 提权 Helper 子进程入口（qing.exe --tun-helper --bootstrap <path>）：
// 仅负责持有 Wintun 虚拟网卡与系统路由表，并通过受保护 Named Pipe 向普通权限主进程透传原始 IP 包。
// 内置双看门狗：监听父进程句柄退出 + 控制管道断开，主程序一旦崩溃或强杀即毫秒级自动恢复路由并退出。

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

type activeHelperSession struct {
	dev          *WintunDevice
	snapshotPath string
	ifaceName    string
	luid         uint64
	routes       []string
	stopOnce     sync.Once
	wg           sync.WaitGroup
}

// RunTUNHelper 检查命令行参数是否包含 --tun-helper；若是则接管进程生命周期并在结束时 os.Exit。
func RunTUNHelper(args []string) bool {
	isHelper := false
	bootPath := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--tun-helper":
			isHelper = true
		case "--bootstrap":
			if i+1 < len(args) {
				bootPath = strings.TrimSpace(args[i+1])
				i++
			}
		}
	}
	if !isHelper {
		return false
	}
	if bootPath == "" || !IsAdmin() {
		os.Exit(2)
		return true
	}

	rawBoot, err := os.ReadFile(bootPath)
	_ = os.Remove(bootPath) // 立即销毁含一次性密钥的引导文件
	if err != nil {
		os.Exit(3)
		return true
	}
	var boot helperBootstrap
	if err := json.Unmarshal(rawBoot, &boot); err != nil || boot.Token == "" || boot.CtrlPipe == "" || boot.DataPipe == "" {
		os.Exit(4)
		return true
	}

	var (
		sessMu      sync.Mutex
		activeSess  *activeHelperSession
		dataWriteMu sync.Mutex
		exiting     atomic.Bool
	)

	stopSession := func(overrideSnap, overrideIface string, overrideRoutes []string) error {
		sessMu.Lock()
		s := activeSess
		activeSess = nil
		sessMu.Unlock()

		if s == nil {
			if overrideSnap != "" {
				return RestoreRoutesByLUID(overrideSnap, 0, overrideIface, overrideRoutes)
			}
			return nil
		}
		var stopErr error
		s.stopOnce.Do(func() {
			if s.dev != nil {
				_ = s.dev.Close()
			}
			s.wg.Wait()
			snap := s.snapshotPath
			if overrideSnap != "" {
				snap = overrideSnap
			}
			iface := s.ifaceName
			if overrideIface != "" {
				iface = overrideIface
			}
			routes := s.routes
			if len(overrideRoutes) > 0 {
				routes = overrideRoutes
			}
			stopErr = RestoreRoutesByLUID(snap, s.luid, iface, routes)
		})
		return stopErr
	}

	cleanupAndExit := func(code int) {
		if !exiting.CompareAndSwap(false, true) {
			return
		}
		_ = stopSession("", "", nil)
		os.Exit(code)
	}

	// 看门狗 1：监听父进程 PID，父进程崩溃/强杀/退出时立刻清理路由并自退
	if boot.ParentPID > 0 {
		if ph, perr := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(boot.ParentPID)); perr == nil && ph != 0 {
			go func() {
				_, _ = windows.WaitForSingleObject(ph, windows.INFINITE)
				_ = windows.CloseHandle(ph)
				cleanupAndExit(0)
			}()
		} else {
			cleanupAndExit(5)
			return true
		}
	}

	ctrlFile, err := dialNamedPipeWithRetry(boot.CtrlPipe, 4*time.Second)
	if err != nil {
		cleanupAndExit(6)
		return true
	}
	dataFile, err := dialNamedPipeWithRetry(boot.DataPipe, 4*time.Second)
	if err != nil {
		_ = ctrlFile.Close()
		cleanupAndExit(7)
		return true
	}

	hsBytes, _ := json.Marshal(helperHandshake{
		Token: boot.Token,
		PID:   os.Getpid(),
	})
	hsBytes = append(hsBytes, '\n')
	if _, err := ctrlFile.Write(hsBytes); err != nil {
		_ = ctrlFile.Close()
		_ = dataFile.Close()
		cleanupAndExit(8)
		return true
	}
	if _, err := dataFile.Write(hsBytes); err != nil {
		_ = ctrlFile.Close()
		_ = dataFile.Close()
		cleanupAndExit(9)
		return true
	}

	writeDataFrame := func(pkt []byte) error {
		dataWriteMu.Lock()
		defer dataWriteMu.Unlock()
		var hdr [4]byte
		binary.LittleEndian.PutUint32(hdr[:], uint32(len(pkt)))
		if _, err := dataFile.Write(hdr[:]); err != nil {
			return err
		}
		if len(pkt) > 0 {
			if _, err := dataFile.Write(pkt); err != nil {
				return err
			}
		}
		return nil
	}

	// 持续从 dataPipe 读出主进程发来的下行 IP 包并写入当前活跃 WintunDevice
	go func() {
		var hdr [4]byte
		buf := make([]byte, maxTUNFrameSize)
		for {
			if _, err := io.ReadFull(dataFile, hdr[:]); err != nil {
				cleanupAndExit(0)
				return
			}
			n := int(binary.LittleEndian.Uint32(hdr[:]))
			if n == 0 {
				continue
			}
			if n > maxTUNFrameSize {
				cleanupAndExit(10)
				return
			}
			if _, err := io.ReadFull(dataFile, buf[:n]); err != nil {
				cleanupAndExit(0)
				return
			}
			sessMu.Lock()
			s := activeSess
			sessMu.Unlock()
			if s != nil && s.dev != nil {
				_, _ = s.dev.Write(buf[:n])
			}
		}
	}()

	ctrlRd := bufio.NewReaderSize(ctrlFile, 16*1024)
	reply := func(resp helperResponse) {
		b, _ := json.Marshal(resp)
		b = append(b, '\n')
		_, _ = ctrlFile.Write(b)
	}

	for {
		line, err := ctrlRd.ReadBytes('\n')
		if err != nil {
			// 看门狗 2：控制管道断开（主进程退出或关闭），立即恢复路由并自退
			cleanupAndExit(0)
			return true
		}
		var req helperRequest
		if err := json.Unmarshal(line, &req); err != nil {
			reply(helperResponse{OK: false, Error: "invalid request json"})
			continue
		}
		switch req.Cmd {
		case "ping":
			reply(helperResponse{OK: true})

		case "recover":
			rec, rerr := RecoverStaleRoutes(req.SnapshotPath)
			if rerr != nil {
				reply(helperResponse{OK: false, Error: rerr.Error()})
			} else {
				reply(helperResponse{OK: true, Recovered: rec})
			}

		case "start":
			_ = stopSession("", "", nil)
			cfg := req.Config.normalized()
			dev, oerr := OpenWintunDevice(cfg.InterfaceName)
			if oerr != nil {
				reply(helperResponse{OK: false, Error: oerr.Error()})
				continue
			}
			luid := dev.LUID()
			if cerr := ConfigureInterfaceAndRoutes(req.SnapshotPath, luid, cfg, req.OutboundIndex); cerr != nil {
				_ = dev.Close()
				reply(helperResponse{OK: false, Error: cerr.Error()})
				continue
			}
			sess := &activeHelperSession{
				dev:          dev,
				snapshotPath: req.SnapshotPath,
				ifaceName:    cfg.InterfaceName,
				luid:         luid,
				routes:       managedRoutesForConfig(cfg),
			}
			sess.wg.Add(1)
			go func(s *activeHelperSession) {
				defer s.wg.Done()
				buf := make([]byte, int(cfg.MTU)+256)
				for {
					n, rerr := s.dev.Read(buf)
					if n > 0 {
						if werr := writeDataFrame(buf[:n]); werr != nil {
							return
						}
					}
					if rerr != nil {
						// 通知主进程本轮设备流结束，但不关闭可复用的 dataPipe
						_ = writeDataFrame(nil)
						return
					}
				}
			}(sess)

			sessMu.Lock()
			activeSess = sess
			sessMu.Unlock()
			reply(helperResponse{OK: true, LUID: luid})

		case "stop":
			serr := stopSession(req.SnapshotPath, req.InterfaceName, req.Routes)
			if serr != nil {
				reply(helperResponse{OK: false, Error: serr.Error()})
			} else {
				reply(helperResponse{OK: true})
			}

		case "shutdown":
			_ = stopSession("", "", nil)
			reply(helperResponse{OK: true})
			_ = ctrlFile.Close()
			_ = dataFile.Close()
			os.Exit(0)
			return true

		default:
			reply(helperResponse{OK: false, Error: fmt.Sprintf("unknown helper cmd: %s", req.Cmd)})
		}
	}
}

func dialNamedPipeWithRetry(pipeName string, timeout time.Duration) (*os.File, error) {
	ptr, err := windows.UTF16PtrFromString(pipeName)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(timeout)
	for {
		h, err := windows.CreateFile(
			ptr,
			windows.GENERIC_READ|windows.GENERIC_WRITE,
			0,
			nil,
			windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED,
			0,
		)
		if err == nil && h != windows.InvalidHandle {
			return os.NewFile(uintptr(h), pipeName), nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("CreateFile(%s): %w", pipeName, err)
		}
		if errors.Is(err, windows.ERROR_PIPE_BUSY) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			time.Sleep(30 * time.Millisecond)
			continue
		}
		return nil, fmt.Errorf("CreateFile(%s): %w", pipeName, err)
	}
}
