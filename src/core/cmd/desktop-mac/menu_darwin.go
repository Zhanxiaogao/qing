//go:build darwin

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"qing/core/internal/i18n"
)

// buildMacAppMenu 构造符合 Apple HIG 的 macOS 顶部应用菜单栏：
// 保留标准 App/Edit/Window 菜单（保证 ⌘C/V/X/A/Z 与 ⌘,/⌘Q/⌘M 正常工作），
// 刻意不加入默认 ViewMenu，避免 ⌘R Reload 与 ⌘+/-/0 Zoom 劫持抓包工具快捷键。
func buildMacAppMenu(app *application.App, locale string, openSettings func()) *application.Menu {
	menu := app.NewMenu()

	appMenu := menu.AddSubmenu("qing")
	appMenu.AddRole(application.About)
	appMenu.AddSeparator()
	settingsItem := appMenu.Add(i18n.T(locale, i18n.KeyShellMenuSettings))
	settingsItem.SetAccelerator("Cmd+,")
	if openSettings != nil {
		settingsItem.OnClick(func(_ *application.Context) {
			openSettings()
		})
	}
	appMenu.AddSeparator()
	appMenu.AddRole(application.ServicesMenu)
	appMenu.AddSeparator()
	appMenu.AddRole(application.Hide)
	appMenu.AddRole(application.HideOthers)
	appMenu.AddRole(application.UnHide)
	appMenu.AddSeparator()
	appMenu.AddRole(application.Quit)

	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)
	return menu
}
