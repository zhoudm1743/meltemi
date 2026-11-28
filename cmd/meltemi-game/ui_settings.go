package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/zhoudm1743/meltemi/ui"
)

// themeLabel/themeFromLabel map between the stored theme key and the
// Select's display label.
func themeLabel(theme string) string {
	if theme == ThemeDark {
		return "深色"
	}
	return "浅色"
}

func themeFromLabel(label string) string {
	if label == "深色" {
		return ThemeDark
	}
	return ThemeLight
}

func logLinesLabel(n int) string { return fmt.Sprintf("%d 行", n) }

func parseLogLines(label string) int {
	n, err := strconv.Atoi(strings.TrimSuffix(label, " 行"))
	if err != nil || n <= 0 {
		return defaultMaxLogLines
	}
	return n
}

func thresholdText(v float64) string {
	return fmt.Sprintf("生命低于 %d%% 时自动喝药", int(v))
}

// onOpenSettings opens (or rebuilds) the settings window. Its widgets bind
// to the set* mirror fields, initialized from the hero on every open.
func (d *gameUI) onOpenSettings() {
	if d.settingsWin != nil {
		d.settingsWin.Show()
		return
	}
	d.buildSettingsWindow()
	d.settingsWin.Show()
}

// buildSettingsWindow composes the two-tab settings sheet: game rules
// (difficulty, auto-potion) and interface (theme, log retention). Every
// change applies immediately through applySettings and is persisted with
// the next save like any other hero state.
func (d *gameUI) buildSettingsWindow() {
	h := d.game.Hero
	d.setDifficulty = h.Difficulty
	d.setAutoPotion = h.AutoPotion
	d.setThreshold = float64(h.PotionThreshold)
	d.setTheme = themeLabel(h.Theme)
	d.setLogLines = logLinesLabel(d.maxLogLines)

	d.difficultyRadio = ui.RadioGroup(&d.setDifficulty, DifficultyEasy, DifficultyNormal, DifficultyHard).
		OnChange(func(string) { d.applySettings() })
	d.autoPotionCheck = ui.Checkbox("生命过低时自动喝药", &d.setAutoPotion).
		OnChange(func(bool) { d.applySettings() })
	d.thresholdLabel = ui.Label(thresholdText(d.setThreshold)).Class("barLabel")
	d.thresholdSlider = ui.Slider(&d.setThreshold).Range(10, 90).Step(5).
		OnChange(func(v float64) {
			d.thresholdLabel.SetText(thresholdText(v))
			d.applySettings()
		})
	d.themeSelect = ui.Select(&d.setTheme, "浅色", "深色").
		OnChange(func(string) { d.applySettings() })
	d.logLinesSelect = ui.Select(&d.setLogLines, "100 行", "300 行", "500 行", "1000 行").
		OnChange(func(string) { d.applySettings() })

	gamePage := ui.Column(
		ui.Label("难度（影响怪物强度与奖励）").Class("barLabel"),
		d.difficultyRadio,
		d.autoPotionCheck,
		d.thresholdLabel,
		d.thresholdSlider,
	).Gap(10).Padding(14)
	uiPage := ui.Column(
		ui.Label("主题").Class("barLabel"),
		d.themeSelect,
		ui.Label("日志保留行数").Class("barLabel"),
		d.logLinesSelect,
	).Gap(10).Padding(14)

	d.settingsWin = d.app.Window(settingsTitle).
		Size(340, 420).
		MinSize(320, 380).
		Icon(d.icon).
		OnClose(func() bool {
			d.settingsWin = nil
			return true
		}).
		Content(ui.Tabs(&d.settingsTab,
			ui.Tab("游戏", gamePage),
			ui.Tab("界面", uiPage),
		))
}

// applySettings copies the mirror fields into the hero and applies the
// side-effecting ones (theme, log cap). It runs on every widget change.
func (d *gameUI) applySettings() {
	if d.game == nil {
		return
	}
	h := &d.game.Hero
	h.Difficulty = d.setDifficulty
	h.AutoPotion = d.setAutoPotion
	h.PotionThreshold = int(d.setThreshold)
	h.Theme = themeFromLabel(d.setTheme)
	if h.Theme != d.theme {
		d.applyTheme(h.Theme)
	}
	d.maxLogLines = parseLogLines(d.setLogLines)
	d.trimLog()
}

// applyTheme loads the embedded stylesheet for theme into every window and
// switches the window clear color to match.
func (d *gameUI) applyTheme(theme string) {
	path, ok := d.themePaths[theme]
	if !ok {
		return
	}
	if err := d.app.LoadStyles(path); err != nil {
		d.appendLog(fmt.Sprintf("主题切换失败：%v", err))
		return
	}
	if theme == ThemeDark {
		d.app.SetWindowBackground(0.067, 0.094, 0.153, 1) // #111827
	} else {
		d.app.SetWindowBackground(1, 1, 1, 1)
	}
	d.theme = theme
}

// trimLog enforces the current retention cap immediately.
func (d *gameUI) trimLog() {
	if len(d.logLines) > d.maxLogLines {
		d.logLines = d.logLines[len(d.logLines)-d.maxLogLines:]
		d.logText = strings.Join(d.logLines, "\n")
		if d.logView != nil {
			d.logView.SetValue(d.logText)
		}
	}
}
