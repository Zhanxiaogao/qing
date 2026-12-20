//go:build darwin

package i18n

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var (
	darwinLocaleOnce sync.Once
	darwinLocaleVal  string
)

func detectSystemLocale() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	darwinLocaleOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		out, err := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleLanguages").Output()
		if err != nil {
			return
		}
		for _, line := range strings.Split(string(out), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || line == "(" || line == ")" {
				continue
			}
			line = strings.Trim(line, `", `)
			if line != "" {
				darwinLocaleVal = line
				return
			}
		}
	})
	return darwinLocaleVal
}
