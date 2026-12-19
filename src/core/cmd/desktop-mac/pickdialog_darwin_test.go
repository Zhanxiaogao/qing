//go:build darwin

package main

import (
	"reflect"
	"testing"
)

func TestBuildWailsFilterPattern(t *testing.T) {
	if got := buildWailsFilterPattern([]string{"pem", "crt", "cer"}); got != "*.pem;*.crt;*.cer" {
		t.Fatalf("buildWailsFilterPattern = %q, want *.pem;*.crt;*.cer", got)
	}
	if got := buildWailsFilterPattern([]string{".HAR", " har ", ".flow"}); got != "*.har;*.flow" {
		t.Fatalf("buildWailsFilterPattern = %q, want *.har;*.flow", got)
	}
	if got := buildWailsFilterPattern(nil); got != "" {
		t.Fatalf("nil input = %q, want empty", got)
	}
}

func TestNormalizePickExts(t *testing.T) {
	got := normalizePickExts([]string{".PEM", " crt ", "", "crt", ".Cer"})
	want := []string{"pem", "crt", "cer"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizePickExts = %v, want %v", got, want)
	}
}

func TestNormalizePickExts_EmptyStaysEmpty(t *testing.T) {
	if got := normalizePickExts(nil); len(got) != 0 {
		t.Fatalf("nil 输入应返回空列表, got %v", got)
	}
}
