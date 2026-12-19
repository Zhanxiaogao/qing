//go:build darwin && !purego

package main

import "unsafe"

func setNativeWindowAppearance(func() unsafe.Pointer, string)  {}
func installDocumentStartScript(func() unsafe.Pointer, string) {}
func activateProcessByPID(int) bool                            { return false }
func startNativeWindowDrag(func() unsafe.Pointer)              {}
func clearWindowMouseDown(unsafe.Pointer)                      {}
