//go:build !windows

package tun

import (
	"errors"
	"io"
	"time"
)

// RunTUNHelper 在非 Windows 平台恒返回 false。
func RunTUNHelper([]string) bool { return false }

type helperClient struct {
	dataFile io.ReadWriteCloser
}

func launchElevatedHelper() (*helperClient, error) {
	return nil, errors.New("Windows only")
}

func (c *helperClient) isAlive() bool { return false }

func (c *helperClient) call(helperRequest, time.Duration) (helperResponse, error) {
	return helperResponse{}, errors.New("Windows only")
}

func (c *helperClient) close() {}

type helperRequest struct {
	Cmd               string
	Config            Config
	SnapshotPath      string
	OutboundIndex     uint32
	OutboundIPv6Index uint32
	InterfaceName     string
	Routes            []string
}

type helperResponse struct {
	OK        bool
	Error     string
	LUID      uint64
	Recovered bool
}

func newPipePacketDevice(io.ReadWriteCloser, func() error) io.ReadWriteCloser { return nil }
