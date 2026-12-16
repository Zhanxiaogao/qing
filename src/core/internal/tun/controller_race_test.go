package tun

import (
	"io"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type blockingMemDev struct {
	closed chan struct{}
	once   sync.Once
}

func newBlockingMemDev() *blockingMemDev {
	return &blockingMemDev{closed: make(chan struct{})}
}

func (d *blockingMemDev) Read(p []byte) (int, error) {
	<-d.closed
	return 0, io.EOF
}

func (d *blockingMemDev) Write(p []byte) (int, error) {
	select {
	case <-d.closed:
		return 0, io.ErrClosedPipe
	default:
		return len(p), nil
	}
}

func (d *blockingMemDev) Close() error {
	d.once.Do(func() { close(d.closed) })
	return nil
}

func TestR01_ControllerConcurrentStartStopSerialized(t *testing.T) {
	snap := filepath.Join(t.TempDir(), "routes.json")
	ctrl := NewController(nil, snap)

	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			dev := newBlockingMemDev()
			_ = ctrl.StartWithDevice(dev, DefaultConfig())
		}()
		go func() {
			defer wg.Done()
			time.Sleep(2 * time.Millisecond)
			_ = ctrl.Stop()
		}()
	}
	wg.Wait()

	if err := ctrl.Stop(); err != nil {
		t.Fatalf("final Stop failed: %v", err)
	}
	if st := ctrl.Status(); st.Running {
		t.Fatalf("expected controller stopped after final Stop, got running=true")
	}
}
