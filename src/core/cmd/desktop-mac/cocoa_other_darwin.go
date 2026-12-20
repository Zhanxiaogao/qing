//go:build darwin && !purego

package main

import (
	"unsafe"

	"qing/core/internal/uisrv"
	"qing/core/internal/winmgr"
)

func setNativeWindowAppearance(func() unsafe.Pointer, string)                          {}
func installDocumentStartScript(func() unsafe.Pointer, string)                         {}
func evalMainWindowJS(func() unsafe.Pointer, string)                                   {}
func activateProcessByPID(int) bool                                                    { return false }
func startNativeWindowDrag(func() unsafe.Pointer)                                      {}
func clearWindowMouseDown(unsafe.Pointer)                                              {}
func installNativeMacMenu(*uisrv.Server, *winmgr.Manager, *winPlatform, *macMenuStateStore) {}
func refreshNativeMacMenu(string) bool                                                     { return false }
