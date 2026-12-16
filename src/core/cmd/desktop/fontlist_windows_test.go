//go:build windows

package main

import (
	"strings"
	"testing"
)

func TestFontListHook_Windows(t *testing.T) {
	hook := newFontListHook()
	if hook == nil {
		t.Fatal("newFontListHook() returned nil")
	}
	fonts, err := hook()
	if err != nil {
		t.Fatalf("newFontListHook()() failed: %v", err)
	}
	if len(fonts) == 0 {
		t.Fatal("newFontListHook()() returned empty font list")
	}
	for i, f := range fonts {
		if f.Family == "" {
			t.Fatalf("fonts[%d].Family is empty", i)
		}
		if strings.HasPrefix(f.Family, "@") {
			t.Fatalf("fonts[%d].Family should exclude vertical font %q", i, f.Family)
		}
		if i > 0 && !(fonts[i-1].Family < f.Family) {
			t.Fatalf("fonts not strictly sorted & deduplicated at %d: %q vs %q", i, fonts[i-1].Family, f.Family)
		}
	}
}
