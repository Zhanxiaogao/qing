//go:build !windows || (!amd64 && !arm64)

package tun

var embeddedWintunDLL []byte

const (
	embeddedWintunVersion = "0.14.1"
	embeddedWintunArch    = ""
	embeddedWintunSHA256  = ""
)
