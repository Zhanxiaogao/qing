package main

import "testing"

func TestSnapButtonRect(t *testing.T) {
	for _, tc := range []struct {
		name           string
		button, client winRect
		border         int32
		want           winRect
	}{
		{"main", winRect{908, 0, 954, 35}, winRect{0, 0, 1000, 640}, 8, winRect{908, 8, 954, 35}},
		{"narrow child at 150 percent", winRect{162, 0, 231, 54}, winRect{0, 0, 300, 800}, 12, winRect{162, 12, 231, 54}},
		{"maximized", winRect{908, 0, 954, 36}, winRect{0, 0, 1000, 640}, 0, winRect{908, 0, 954, 36}},
		{"clipped", winRect{-40, -3, 18, 36}, winRect{0, 0, 64, 24}, 8, winRect{0, 8, 18, 24}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := snapRect(tc.button, tc.client, tc.border); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCaptionSystemCommands(t *testing.T) {
	for _, tc := range []struct {
		cmd            uintptr
		normal, zoomed bool
	}{
		{scRestore, false, true}, {scMove, true, false}, {scSize, true, false}, {scMaximize, true, false}, {scMinimize, true, true}, {scClose, true, true},
	} {
		if captionCommandEnabled(tc.cmd, false) != tc.normal || captionCommandEnabled(tc.cmd, true) != tc.zoomed {
			t.Errorf("wrong system menu state for %#x", tc.cmd)
		}
	}
	p := winPoint{-1429, -225}
	if got := messagePoint(packMessagePoint(p)); got != p {
		t.Errorf("screen point %+v became %+v", p, got)
	}
}
