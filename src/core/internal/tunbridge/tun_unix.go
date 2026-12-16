//go:build android || linux

package tunbridge

import (
	"errors"
	"io"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// TunFD 包装 Android VpnService.establish() 返回的 TUN 文件描述符。
// 构造时执行 unix.Dup 独立管理生命周期，并配对一个非阻塞唤醒管道：
//   - 空闲读阻塞在无限超时 poll(tunFd, wakeRd) 上，零周期 CPU 唤醒，避免移动系统省电查杀；
//   - Close() 只触发唤醒管道并标记关闭，待在途 Read/Write 全部退出后才真正 close(fd)，
//     彻底消除并发关闭导致的 Linux fd 复用踩踏。
type TunFD struct {
	fd     int
	wakeRd int
	wakeWr int

	closed atomic.Bool
	mu     sync.Mutex
	inUse  int
	freed  bool
}

func OpenTunFD(origFD int) (*TunFD, error) {
	if origFD < 0 {
		return nil, errors.New("invalid tun fd")
	}
	dupFD, err := unix.Dup(origFD)
	if err != nil {
		return nil, err
	}
	unix.CloseOnExec(dupFD)
	if err := unix.SetNonblock(dupFD, true); err != nil {
		_ = unix.Close(dupFD)
		return nil, err
	}

	var pipeFDs [2]int
	if err := unix.Pipe2(pipeFDs[:], unix.O_NONBLOCK|unix.O_CLOEXEC); err != nil {
		_ = unix.Close(dupFD)
		return nil, err
	}

	return &TunFD{
		fd:     dupFD,
		wakeRd: pipeFDs[0],
		wakeWr: pipeFDs[1],
	}, nil
}

func (t *TunFD) acquire() (int, int, bool) {
	t.mu.Lock()
	if t.closed.Load() || t.freed {
		t.mu.Unlock()
		return -1, -1, false
	}
	t.inUse++
	fd, wakeRd := t.fd, t.wakeRd
	t.mu.Unlock()
	return fd, wakeRd, true
}

func (t *TunFD) release() {
	t.mu.Lock()
	t.inUse--
	shouldFree := t.inUse == 0 && t.closed.Load() && !t.freed
	if shouldFree {
		t.freed = true
	}
	fd, wakeRd, wakeWr := t.fd, t.wakeRd, t.wakeWr
	t.mu.Unlock()
	if shouldFree {
		_ = unix.Close(fd)
		_ = unix.Close(wakeRd)
		_ = unix.Close(wakeWr)
	}
}

func (t *TunFD) Read(p []byte) (int, error) {
	fd, wakeRd, ok := t.acquire()
	if !ok {
		return 0, io.EOF
	}
	defer t.release()

	fds := []unix.PollFd{
		{Fd: int32(fd), Events: unix.POLLIN},
		{Fd: int32(wakeRd), Events: unix.POLLIN},
	}

	for {
		if t.closed.Load() {
			return 0, io.EOF
		}
		n, err := unix.Read(fd, p)
		if err == nil {
			return n, nil
		}
		if err == unix.EINTR {
			continue
		}
		if err == unix.EAGAIN || err == unix.EWOULDBLOCK {
			fds[0].Revents = 0
			fds[1].Revents = 0
			_, perr := unix.Poll(fds, -1)
			if perr == unix.EINTR {
				continue
			}
			if perr != nil {
				return 0, perr
			}
			if t.closed.Load() || fds[1].Revents != 0 {
				return 0, io.EOF
			}
			if fds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
				return 0, io.EOF
			}
			continue
		}
		return 0, err
	}
}

func (t *TunFD) Write(p []byte) (int, error) {
	fd, wakeRd, ok := t.acquire()
	if !ok {
		return 0, io.ErrClosedPipe
	}
	defer t.release()

	fds := []unix.PollFd{
		{Fd: int32(fd), Events: unix.POLLOUT},
		{Fd: int32(wakeRd), Events: unix.POLLIN},
	}

	for {
		if t.closed.Load() {
			return 0, io.ErrClosedPipe
		}
		n, err := unix.Write(fd, p)
		if err == nil {
			return n, nil
		}
		if err == unix.EINTR {
			continue
		}
		if err == unix.EAGAIN || err == unix.EWOULDBLOCK {
			fds[0].Revents = 0
			fds[1].Revents = 0
			_, perr := unix.Poll(fds, -1)
			if perr == unix.EINTR {
				continue
			}
			if perr != nil || t.closed.Load() || fds[1].Revents != 0 {
				return 0, io.ErrClosedPipe
			}
			if fds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
				return 0, io.ErrClosedPipe
			}
			continue
		}
		return 0, err
	}
}

func (t *TunFD) Close() error {
	if !t.closed.CompareAndSwap(false, true) {
		return nil
	}
	// 向唤醒管道写 1 字节，立刻中断阻塞中的 poll；真正 close(fd) 由最后退出的持有人执行。
	t.mu.Lock()
	wakeWr := t.wakeWr
	shouldFree := t.inUse == 0 && !t.freed
	if shouldFree {
		t.freed = true
	}
	fd, wakeRd := t.fd, t.wakeRd
	t.mu.Unlock()

	_, _ = unix.Write(wakeWr, []byte{1})
	if shouldFree {
		err := unix.Close(fd)
		_ = unix.Close(wakeRd)
		_ = unix.Close(wakeWr)
		return err
	}
	return nil
}
