//go:build darwin && !purego

package sysproc

func nsWorkspaceIconPNG(string) []byte { return nil }
