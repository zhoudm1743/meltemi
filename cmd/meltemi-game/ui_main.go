package main

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zhoudm1743/meltemi/ui"
)

// openMainWindows builds and shows the main and stats windows. It runs on
// the UI thread from finishAuth.
func (d *gameUI) openMainWindows() {
	d.buildMainWindow()
	d.buildStatsWindow()
	d.mainWin.Show()
	d.statsWin.Show()
	d.refreshScene()
	d.refreshStats()
	d.updateBattleUI()
}

// buildMainWidgets creates the scene header, the log view and the action
// buttons; buildMainWindow adds the window around them. Tests drive the
// widgets without an app.
//
// The log view is a disabled TextArea: Label renders a single line only, so
// a multi-line log joined with "\n" would show nothing past the first line;
// a disabled TextArea renders every line and scrolls, while staying
// non-editable. The bound string is rewritten wholesale on every append.
func (d *gameUI) buildMainWidgets() {
	d.sceneLabel = ui.Label("").ID("scene")
	d.logView = ui.TextArea(&d.logText).ID("log")
	d.logView.SetEnabled(false)

	d.exploreBtn = ui.Button("探索").ID("explore").OnClick(d.onExplore)
	d.attackBtn = ui.Button("攻击").ID("attack").OnClick(d.onAttack)
	d.skillBtn = ui.Button("技能").ID("skill").OnClick(d.onSkill)
	d.fleeBtn = ui.Button("逃跑").ID("flee").OnClick(d.onFlee)
	d.potionBtn = ui.Button("喝药").ID("potion").OnClick(d.onPotion)
	d.restBtn = ui.Button("休息").ID("rest").OnClick(d.onRest)
	d.saveBtn = ui.Button("存档").ID("save").OnClick(d.onSave)
	d.statsBtn = ui.Button("属性").ID("stats").OnClick(d.onOpenStats)
	d.saveStatus = ui.Label("").ID("saveStatus")
}

// buildMainWindow composes the scene header, the scrolling adventure log
// and the action buttons. Battle actions stay disabled until an encounter
// starts. Closing the window hides it to the tray instead of quitting.
func (d *gameUI) buildMainWindow() {
	d.buildMainWidgets()
	d.mainWin = d.app.Window(windowTitle).
		Size(620, 520).
		MinSize(520, 440).
		Icon(d.icon).
		CloseAction(ui.CloseHide).
		OnClose(d.mainWindowOnClose).
		MenuBar(
			ui.Menu("文件",
				ui.MenuItem("存档").Shortcut(ui.ModCtrl, 's').OnClick(d.onSave),
				ui.MenuSeparator(),
				ui.MenuItem("导出存档…").OnClick(d.onExportSave),
				ui.MenuItem("导入存档…").OnClick(d.onImportSave),
				ui.MenuSeparator(),
				ui.MenuItem("退出").OnClick(d.quitGame),
			),
			ui.Menu("视图",
				ui.MenuItem("属性窗口").OnClick(d.onOpenStats),
				ui.MenuItem("设置…").OnClick(d.onOpenSettings),
			),
			ui.Menu("帮助",
				ui.MenuItem("关于…").OnClick(d.showAbout),
			),
		).
		Content(
			ui.Column(
				d.sceneLabel,
				d.logView,
				ui.Row(d.exploreBtn, d.attackBtn, d.skillBtn, d.fleeBtn).Gap(8),
				ui.Row(d.potionBtn, d.restBtn, d.saveBtn, d.statsBtn).Gap(8),
				d.saveStatus,
			).Gap(10).Padding(14),
		)
}

// appendLog adds lines to the adventure log, trims it to maxLogLines and
// pins the view to the newest entry: the caret moves to the end, which the
// TextArea keeps visible.
func (d *gameUI) appendLog(lines ...string) {
	if len(lines) == 0 {
		return
	}
	d.logLines = append(d.logLines, lines...)
	if len(d.logLines) > maxLogLines {
		d.logLines = d.logLines[len(d.logLines)-maxLogLines:]
	}
	d.logText = strings.Join(d.logLines, "\n")
	d.logView.SetValue(d.logText)
	end := utf8.RuneCountInString(d.logText)
	d.logView.SetSelection(end, end)
}

// refreshAfterAction is the single funnel for every game action: log the
// outcome, then re-sync both windows with the hero state.
func (d *gameUI) refreshAfterAction(lines []string) {
	d.appendLog(lines...)
	d.refreshScene()
	d.updateBattleUI()
	d.refreshStats()
	if d.game.Died {
		fee := d.game.DeathFee
		d.game.Died = false
		d.game.DeathFee = 0
		d.showDeathModal(fee)
	}
}

// showAbout presents the about modal from the 帮助 menu.
func (d *gameUI) showAbout() {
	var m *ui.ModalWidget
	ok := ui.Button("确定").OnClick(func() { m.Close() })
	m = ui.Modal(ui.Column(
		ui.Label("Meltemi 勇者传").ID("aboutTitle"),
		ui.Label("用 Meltemi 组件全家桶写的文字 RPG 演示："),
		ui.Label("Tabs · RadioGroup · Checkbox · Slider · Select"),
		ui.Label("MenuBar · Modal · Tray · FileDialog · ProgressBar"),
		ui.Label("存档：gorm + SQLite · 导出/导入 JSON"),
		ok,
	).Gap(8).Padding(16))
	if err := d.mainWin.ShowModal(m); err != nil {
		d.appendLog(fmt.Sprintf("无法显示关于框：%v", err))
	}
}

// showDeathModal presents the death notice after the hero is revived.
func (d *gameUI) showDeathModal(fee int) {
	var m *ui.ModalWidget
	ok := ui.Button("重新出发").OnClick(func() { m.Close() })
	m = ui.Modal(ui.Column(
		ui.Label("你倒下了……").ID("aboutTitle"),
		ui.Label(fmt.Sprintf("被好心人抬回新手村，医药费 %d 金币。", fee)),
		ui.Label("生命与魔法已恢复，继续加油！"),
		ok,
	).Gap(8).Padding(16))
	if err := d.mainWin.ShowModal(m); err != nil {
		d.appendLog(fmt.Sprintf("无法显示死亡提示：%v", err))
	}
}

// refreshScene updates the main window's scene header.
func (d *gameUI) refreshScene() {
	d.sceneLabel.SetText(fmt.Sprintf("场景：%s · %s · Lv.%d",
		scenes[d.game.Hero.Scene], d.game.Hero.Name, d.game.Hero.Level))
}

// updateBattleUI enables the battle buttons only while a fight runs and the
// exploration buttons only while it does not.
func (d *gameUI) updateBattleUI() {
	inBattle := d.game.InBattle()
	d.exploreBtn.SetEnabled(!inBattle)
	d.restBtn.SetEnabled(!inBattle)
	d.attackBtn.SetEnabled(inBattle)
	d.skillBtn.SetEnabled(inBattle)
	d.fleeBtn.SetEnabled(inBattle)
}

func (d *gameUI) onExplore() { d.refreshAfterAction(d.game.Explore()) }
func (d *gameUI) onAttack()  { d.refreshAfterAction(d.game.Attack()) }
func (d *gameUI) onSkill()   { d.refreshAfterAction(d.game.Skill()) }
func (d *gameUI) onFlee()    { d.refreshAfterAction(d.game.Flee()) }

func (d *gameUI) onPotion() {
	d.refreshAfterAction(d.game.DrinkPotion())
}

func (d *gameUI) onRest() {
	d.refreshAfterAction(d.game.Rest())
}

// onSave persists the hero on a worker goroutine and reports the outcome in
// the status line; the button is disabled while the write is in flight.
func (d *gameUI) onSave() {
	d.saveBtn.SetEnabled(false)
	d.saveStatus.SetText("存档中…")
	d.saveAsync(func(err error) {
		d.saveBtn.SetEnabled(true)
		if err != nil {
			d.saveStatus.SetText(fmt.Sprintf("存档失败：%v", err))
			return
		}
		d.saveStatus.SetText(fmt.Sprintf("已存档 %s", time.Now().Format("15:04:05")))
	})
}

// saveAsync snapshots the hero on the UI thread and writes the row on a
// worker; done runs back on the UI thread.
func (d *gameUI) saveAsync(done func(error)) {
	ch := characterFromHero(d.user.ID, d.game.Hero)
	d.goWork(func() {
		err := d.store.SaveCharacter(&ch)
		d.postUI(func() { done(err) })
	})
}

// onOpenStats reopens the stats window after the user closed it, or brings
// the hidden one back.
func (d *gameUI) onOpenStats() {
	if d.statsWin != nil {
		d.statsWin.Show()
		d.refreshStats()
		return
	}
	d.buildStatsWindow()
	d.statsWin.Show()
	d.refreshStats()
}

// mainWindowOnClose runs when the main window's close button is pressed.
// The window hides to the tray (CloseHide) instead of quitting; the hero is
// saved and the satellite windows hide with it. The explicit quit path is
// 文件→退出 or the tray menu.
func (d *gameUI) mainWindowOnClose() bool {
	if d.game != nil && d.user != nil {
		ch := characterFromHero(d.user.ID, d.game.Hero)
		if err := d.store.SaveCharacter(&ch); err != nil {
			fmt.Printf("meltemi-game: hide-time save failed: %v\n", err)
		}
	}
	if d.statsWin != nil {
		d.statsWin.Hide()
	}
	if d.settingsWin != nil {
		d.settingsWin.Hide()
	}
	return true
}
