//go:build windows

package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

// makOpenFileBuf 按对话框的行为拼缓冲：每段以 \0 结尾，末尾再补一个 \0，
// 并按真实调用那样在后面留一大片零值（nMaxFile 很大）。
func makOpenFileBuf(parts ...string) []uint16 {
	buf := make([]uint16, 0, 32768)
	for _, p := range parts {
		buf = appendUTF16(buf, p)
		buf = append(buf, 0)
	}
	buf = append(buf, 0)
	return append(buf, make([]uint16, 1024)...)
}

func TestParseOpenFileBufferSingle(t *testing.T) {
	buf := makOpenFileBuf(`C:\Users\a\Desktop\会话.har`)
	got := parseOpenFileBuffer(buf)
	want := []string{`C:\Users\a\Desktop\会话.har`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("单选解析错误: got %q want %q", got, want)
	}
}

func TestParseOpenFileBufferMulti(t *testing.T) {
	buf := makOpenFileBuf(`C:\抓包`, "a.har", "b.flow", "c.json")
	got := parseOpenFileBuffer(buf)
	want := []string{
		filepath.Join(`C:\抓包`, "a.har"),
		filepath.Join(`C:\抓包`, "b.flow"),
		filepath.Join(`C:\抓包`, "c.json"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("多选解析错误: got %q want %q", got, want)
	}
}

// 勾了多选、但用户只选一个文件时，返回的是「目录\0文件名\0\0」而不是完整路径，
// 这条分支最容易被漏掉（会拼出目录当路径）。
func TestParseOpenFileBufferMultiSingleItem(t *testing.T) {
	buf := makOpenFileBuf(`D:\仅一个`, "唯一.har")
	got := parseOpenFileBuffer(buf)
	want := []string{filepath.Join(`D:\仅一个`, "唯一.har")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("多选单选一解析错误: got %q want %q", got, want)
	}
}

func TestParseOpenFileBufferEmpty(t *testing.T) {
	if got := parseOpenFileBuffer(make([]uint16, 32768)); got != nil {
		t.Fatalf("全零缓冲应返回 nil，得到 %q", got)
	}
	if got := parseOpenFileBuffer(nil); got != nil {
		t.Fatalf("空切片应返回 nil，得到 %q", got)
	}
}
