//go:build windows && arm64

package tun

import _ "embed"

//go:embed embed/arm64/wintun.dll
var embeddedWintunDLL []byte

const (
	embeddedWintunVersion = "0.14.1"
	embeddedWintunArch    = "arm64"
	embeddedWintunSHA256  = "f7ba89005544be9d85231a9e0d5f23b2d15b3311667e2dad0debd344918a3f80"
)
