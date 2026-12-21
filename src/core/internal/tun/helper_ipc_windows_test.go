//go:build windows

package tun

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"testing"
)

func TestPipePacketDevice_FramingAndSentinelEOF(t *testing.T) {
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	stopCalled := false
	dev := newPipePacketDevice(c1, func() error {
		stopCalled = true
		return nil
	})

	// 1. 写入一帧模拟 IPv4 包，验证长度头与载荷完整一致
	samplePkt := []byte{0x45, 0x00, 0x00, 0x1c, 0x12, 0x34, 0x40, 0x00, 0x40, 0x11}
	doneWrite := make(chan error, 1)
	go func() {
		_, err := dev.Write(samplePkt)
		doneWrite <- err
	}()

	var hdr [4]byte
	if _, err := io.ReadFull(c2, hdr[:]); err != nil {
		t.Fatal(err)
	}
	if gotLen := int(binary.LittleEndian.Uint32(hdr[:])); gotLen != len(samplePkt) {
		t.Fatalf("frame length mismatch: got=%d want=%d", gotLen, len(samplePkt))
	}
	gotBody := make([]byte, len(samplePkt))
	if _, err := io.ReadFull(c2, gotBody); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotBody, samplePkt) {
		t.Fatalf("frame payload mismatch")
	}
	if err := <-doneWrite; err != nil {
		t.Fatalf("dev.Write error: %v", err)
	}

	// 2. Helper 发来 0 长度结束哨兵时，Read 应返回 io.EOF 但保持底层连接可复用
	go func() {
		var zero [4]byte
		_, _ = c2.Write(zero[:])
	}()
	buf := make([]byte, 1500)
	if _, err := dev.Read(buf); err != io.EOF {
		t.Fatalf("expected io.EOF on zero sentinel frame, got %v", err)
	}

	if err := dev.Close(); err != nil || !stopCalled {
		t.Fatalf("expected Close to invoke onStop callback, err=%v called=%v", err, stopCalled)
	}
}
