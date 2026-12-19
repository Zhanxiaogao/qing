//go:build darwin && !purego

package main

import "unsafe"

func setNativeWindowAppearance(unsafe.Pointer, string)  {}
func installDocumentStartScript(unsafe.Pointer, string) {}
func activateProcessByPID(int) bool                     { return false }
func startNativeWindowDrag(unsafe.Pointer)              {}
