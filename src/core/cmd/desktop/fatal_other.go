//go:build !windows

package main

import "log"

// showFatalError 在非 Windows 平台直接记日志并终止。
func showFatalError(msg string, err error) {
	log.Fatalf("%s: %v", msg, err)
}
