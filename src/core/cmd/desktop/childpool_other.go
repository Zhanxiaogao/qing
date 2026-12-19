//go:build !windows

package main

import (
	"time"

	webview "github.com/webview/webview_go"
)

func scheduleChildShellWarmup(_ webview.WebView, _ time.Duration) {}

func invalidateChildPoolTheme(_ string) {}
