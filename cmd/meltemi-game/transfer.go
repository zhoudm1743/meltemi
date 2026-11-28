package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/zhoudm1743/meltemi/ui"
)

// saveExport is the JSON envelope written by 导出存档. Version guards
// against importing a future incompatible layout.
type saveExport struct {
	Version int  `json:"version"`
	Hero    Hero `json:"hero"`
}

func exportSaveJSON(h Hero) ([]byte, error) {
	return json.MarshalIndent(saveExport{Version: 1, Hero: h}, "", "  ")
}

// importSaveJSON validates an exported save. Structural problems are
// rejected; missing settings are filled with the defaults like old saves.
func importSaveJSON(data []byte) (Hero, error) {
	var ex saveExport
	if err := json.Unmarshal(data, &ex); err != nil {
		return Hero{}, fmt.Errorf("存档文件格式错误：%w", err)
	}
	if ex.Version != 1 {
		return Hero{}, fmt.Errorf("不支持的存档版本 %d", ex.Version)
	}
	h := ex.Hero
	if h.Name == "" {
		return Hero{}, errors.New("存档缺少角色名")
	}
	if h.Level < 1 || h.MaxHP <= 0 || h.MaxMP <= 0 {
		return Hero{}, errors.New("存档数值不完整")
	}
	if h.HP < 0 || h.HP > h.MaxHP || h.MP < 0 || h.MP > h.MaxMP {
		return Hero{}, errors.New("存档生命/魔法越界")
	}
	normalizeHeroSettings(&h)
	return h, nil
}

var jsonSaveFilters = []ui.FileFilter{
	{
		Name:     "JSON 存档",
		Patterns: []ui.FileFilterPattern{{Kind: ui.FileFilterPatternGlob, Pattern: "*.json"}},
	},
}

// onExportSave asks for a target file through the native save dialog and
// writes the current hero as JSON.
func (d *gameUI) onExportSave() {
	if d.game == nil {
		return
	}
	_, err := d.app.SaveFile(ui.SaveFileOptions{
		Title:       "导出存档",
		AcceptLabel: "导出",
		CurrentName: "meltemi-hero.json",
		Filters:     jsonSaveFilters,
	}, func(path string, err error) {
		switch {
		case err != nil:
			d.saveStatus.SetText(fmt.Sprintf("导出失败：%v", err))
		case path == "":
			d.saveStatus.SetText("导出已取消")
		default:
			data, mErr := exportSaveJSON(d.game.Hero)
			if mErr == nil {
				mErr = os.WriteFile(path, data, 0o644)
			}
			if mErr != nil {
				d.saveStatus.SetText(fmt.Sprintf("导出失败：%v", mErr))
				return
			}
			d.saveStatus.SetText("存档已导出")
		}
	})
	if err != nil {
		d.saveStatus.SetText(fmt.Sprintf("无法打开保存对话框：%v", err))
	}
}

// onImportSave asks for a JSON save through the native open dialog and,
// after a confirmation modal, replaces the current hero with it.
func (d *gameUI) onImportSave() {
	if d.game == nil {
		return
	}
	_, err := d.app.OpenFile(ui.OpenFileOptions{
		Title:       "导入存档",
		AcceptLabel: "导入",
		Filters:     jsonSaveFilters,
	}, func(paths []string, err error) {
		switch {
		case err != nil:
			d.saveStatus.SetText(fmt.Sprintf("导入失败：%v", err))
		case len(paths) == 0:
			d.saveStatus.SetText("导入已取消")
		default:
			data, rErr := os.ReadFile(paths[0])
			if rErr != nil {
				d.saveStatus.SetText(fmt.Sprintf("导入失败：%v", rErr))
				return
			}
			hero, pErr := importSaveJSON(data)
			if pErr != nil {
				d.saveStatus.SetText(pErr.Error())
				return
			}
			d.confirmImport(hero)
		}
	})
	if err != nil {
		d.saveStatus.SetText(fmt.Sprintf("无法打开文件对话框：%v", err))
	}
}

// confirmImport shows the overwrite-warning modal before applying the
// imported hero.
func (d *gameUI) confirmImport(hero Hero) {
	var m *ui.ModalWidget
	confirm := ui.Button("覆盖导入").ID("importConfirm").OnClick(func() {
		m.Close()
		d.applyImportedHero(hero)
	})
	cancel := ui.Button("取消").OnClick(func() { m.Close() })
	m = ui.Modal(ui.Column(
		ui.Label("导入存档").ID("aboutTitle"),
		ui.Label(fmt.Sprintf("当前进度（%s · Lv.%d）将被存档（%s · Lv.%d）覆盖。",
			d.game.Hero.Name, d.game.Hero.Level, hero.Name, hero.Level)),
		ui.Row(confirm, cancel).Gap(10),
	).Gap(10).Padding(16))
	if err := d.mainWin.ShowModal(m); err != nil {
		d.saveStatus.SetText(fmt.Sprintf("无法显示确认框：%v", err))
	}
}

// applyImportedHero replaces the session hero with the imported one and
// persists it immediately.
func (d *gameUI) applyImportedHero(hero Hero) {
	d.game.Hero = hero
	d.game.Battle = nil
	d.game.Died = false
	d.game.DeathFee = 0
	d.appendLog(fmt.Sprintf("已导入存档：%s · Lv.%d。", hero.Name, hero.Level))
	d.refreshScene()
	d.updateBattleUI()
	d.refreshStats()
	d.onSave()
}
