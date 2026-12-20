//go:build !windows

package main

import "qing/core/internal/i18n"

func shellLocale() string {
	if uiServerRef != nil {
		return uiServerRef.EffectiveLocale()
	}
	return i18n.EffectiveSystemLocale()
}

func shellT(key string, args ...any) string {
	return i18n.T(shellLocale(), key, args...)
}

func syncAllChildTitles(string) {}
