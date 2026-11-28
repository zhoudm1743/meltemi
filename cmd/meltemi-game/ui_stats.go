package main

import (
	"fmt"

	"github.com/zhoudm1743/meltemi/ui"
)

// buildStatsWidgets creates the vitals bars, the attribute readouts and the
// stat-point buttons; buildStatsWindow adds the window around them.
func (d *gameUI) buildStatsWidgets() {
	d.statsAvatar = ui.Image(d.avatar).ID("avatar")
	d.statsName = ui.Label("").ID("statName")
	d.statsLevel = ui.Label("").ID("statLevel")
	d.statsExp = ui.Label("").ID("statExp")
	d.statsHP = ui.Label("").ID("statHP")
	d.statsMP = ui.Label("").ID("statMP")
	d.expBar = ui.ProgressBar(0).ID("expBar")
	d.hpBar = ui.ProgressBar(0).ID("hpBar")
	d.mpBar = ui.ProgressBar(0).ID("mpBar")
	d.statsAtk = ui.Label("").ID("statAtk")
	d.statsDef = ui.Label("").ID("statDef")
	d.statsGold = ui.Label("").ID("statGold")
	d.statsPot = ui.Label("").ID("statPot")
	d.statsPoints = ui.Label("").ID("statPoints")

	d.addAtkBtn = ui.Button("攻击 +").ID("addAtk").OnClick(func() { d.onAllocate("attack") })
	d.addDefBtn = ui.Button("防御 +").ID("addDef").OnClick(func() { d.onAllocate("defense") })
	d.addHpBtn = ui.Button("生命 +").ID("addHp").OnClick(func() { d.onAllocate("hp") })
	d.addMpBtn = ui.Button("魔法 +").ID("addMp").OnClick(func() { d.onAllocate("mp") })
}

// buildStatsWindow composes the vitals bars, the attribute readouts and the
// stat-point buttons. The window can be closed and reopened from the main
// window; every handle is rebuilt here so no stale widget is ever touched.
func (d *gameUI) buildStatsWindow() {
	d.buildStatsWidgets()
	d.statsWin = d.app.Window(statsTitle).
		Size(320, 520).
		MinSize(280, 460).
		Icon(d.icon).
		OnClose(func() bool {
			d.statsWin = nil
			return true
		}).
		Content(
			ui.Column(
				d.statsAvatar,
				d.statsName,
				d.statsLevel,
				ui.Label("经验").Class("barLabel"),
				d.expBar,
				d.statsHP,
				d.hpBar,
				d.statsMP,
				d.mpBar,
				ui.Label("属性").Class("barLabel"),
				d.statsAtk,
				d.statsDef,
				d.statsGold,
				d.statsPot,
				d.statsPoints,
				ui.Row(
					ui.Tooltip(d.addAtkBtn, "每点攻击 +2"),
					ui.Tooltip(d.addDefBtn, "每点防御 +1"),
				).Gap(8),
				ui.Row(
					ui.Tooltip(d.addHpBtn, "每点生命上限 +10"),
					ui.Tooltip(d.addMpBtn, "每点魔法上限 +5"),
				).Gap(8),
			).Gap(8).Padding(14),
		)
}

// onAllocate spends one stat point and funnels the result through the main
// log like every other action.
func (d *gameUI) onAllocate(stat string) {
	d.refreshAfterAction(d.game.AllocatePoint(stat))
}

// refreshStats mirrors the hero into both windows. The stats window may be
// closed, so its widgets are only touched while it is open; the main window
// scene header is owned by refreshAfterAction.
func (d *gameUI) refreshStats() {
	if d.statsWin == nil || d.game == nil {
		return
	}
	h := d.game.Hero
	d.statsName.SetText(fmt.Sprintf("勇者：%s", h.Name))
	d.statsLevel.SetText(fmt.Sprintf("等级：%d", h.Level))
	d.statsExp.SetText(fmt.Sprintf("经验：%d/%d", h.Exp, ExpToNext(h.Level)))
	d.statsHP.SetText(fmt.Sprintf("生命：%d/%d", h.HP, h.MaxHP))
	d.statsMP.SetText(fmt.Sprintf("魔法：%d/%d", h.MP, h.MaxMP))
	d.expBar.SetValue(percent(h.Exp, ExpToNext(h.Level)))
	d.hpBar.SetValue(percent(h.HP, h.MaxHP))
	d.mpBar.SetValue(percent(h.MP, h.MaxMP))
	d.statsAtk.SetText(fmt.Sprintf("攻击：%d", h.Attack))
	d.statsDef.SetText(fmt.Sprintf("防御：%d", h.Defense))
	d.statsGold.SetText(fmt.Sprintf("金币：%d", h.Gold))
	d.statsPot.SetText(fmt.Sprintf("药水：%d", h.Potions))
	d.statsPoints.SetText(fmt.Sprintf("可用属性点：%d", h.StatPoints))

	d.addAtkBtn.SetEnabled(h.StatPoints > 0)
	d.addDefBtn.SetEnabled(h.StatPoints > 0)
	d.addHpBtn.SetEnabled(h.StatPoints > 0)
	d.addMpBtn.SetEnabled(h.StatPoints > 0)
}

// percent converts a value/max pair to the 0-100 range ProgressBar takes.
func percent(value, max int) float64 {
	if max <= 0 {
		return 0
	}
	return float64(value) / float64(max) * 100
}
