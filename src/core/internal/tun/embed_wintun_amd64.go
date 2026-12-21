//go:build windows && amd64

package tun

import _ "embed"

//go:embed embed/amd64/wintun.dll
var embeddedWintunDLL []byte

const (
	embeddedWintunVersion = "0.14.1"
	embeddedWintunArch    = "amd64"
	embeddedWintunSHA256  = "e5da8447dc2c320edc0fc52fa01885c103de8c118481f683643cacc3220dafce"
)
