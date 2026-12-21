//go:build !windows && !darwin

// Package sysops 在非 Windows、非 macOS 平台上的剪贴板桩实现。
// 写图片剪贴板仅 Windows 需要；其他平台返回「不支持」，保证跨平台可编译。
package sysops

// SetClipboardImagePNG 非 Windows/macOS 平台不支持（前端另有浏览器 Clipboard API 兜底）。
func SetClipboardImagePNG([]byte) error { return errUnsupported }

// SetClipboardText 非 Windows/macOS 平台不支持（前端另有浏览器 Clipboard API 兜底）。
func SetClipboardText(string) error { return errUnsupported }
