package main

import (
	"fmt"
	"strings"
	"time"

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
func (d *gameUI) buildMainWidgets() {
	d.sceneLabel = ui.Label("").ID("scene")
	d.logLabel = ui.Label("").ID("log")
	d.logScroll = ui.Scroll(d.logLabel).ID("logScroll")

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
// starts.
func (d *gameUI) buildMainWindow() {
	d.buildMainWidgets()
	d.mainWin = d.app.Window(windowTitle).
		Size(620, 520).
		MinSize(520, 440).
		OnClose(d.mainWindowOnClose).
		Content(
			ui.Column(
				d.sceneLabel,
				d.logScroll,
				ui.Row(d.exploreBtn, d.attackBtn, d.skillBtn, d.fleeBtn).Gap(8),
				ui.Row(d.potionBtn, d.restBtn, d.saveBtn, d.statsBtn).Gap(8),
				d.saveStatus,
			).Gap(10).Padding(14),
		)
}

// appendLog adds lines to the adventure log, trims it to maxLogLines and
// pins the scroll viewport to the newest entry.
func (d *gameUI) appendLog(lines ...string) {
	if len(lines) == 0 {
		return
	}
	d.logLines = append(d.logLines, lines...)
	if len(d.logLines) > maxLogLines {
		d.logLines = d.logLines[len(d.logLines)-maxLogLines:]
	}
	d.logLabel.SetText(strings.Join(d.logLines, "\n"))
	d.logScroll.SetOffset(0, 1e9)
}

// refreshAfterAction is the single funnel for every game action: log the
// outcome, then re-sync both windows with the hero state.
func (d *gameUI) refreshAfterAction(lines []string) {
	d.appendLog(lines...)
	d.refreshScene()
	d.updateBattleUI()
	d.refreshStats()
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

// onOpenStats reopens the stats window after the user closed it.
func (d *gameUI) onOpenStats() {
	if d.statsWin != nil {
		return
	}
	d.buildStatsWindow()
	d.statsWin.Show()
	d.refreshStats()
}

// mainWindowOnClose is the final save: the hero row is written synchronously
// (a single SQLite upsert) so quitting never loses progress, then the stats
// window follows. Returning true lets the close proceed; the default
// last-window-quit policy ends Run once both windows are gone.
func (d *gameUI) mainWindowOnClose() bool {
	if d.game != nil && d.user != nil {
		ch := characterFromHero(d.user.ID, d.game.Hero)
		if err := d.store.SaveCharacter(&ch); err != nil {
			fmt.Printf("meltemi-game: final save failed: %v\n", err)
		}
	}
	if d.statsWin != nil {
		d.statsWin.Close()
	}
	return true
}
