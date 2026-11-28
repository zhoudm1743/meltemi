package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// The smoke script drives the public widget API against a throwaway
// database: register, wait for the hand-off to the game windows, explore
// until a battle starts, fight it out, save and verify the row in SQLite,
// then close every window so the default last-window-quit policy ends Run.
// Every step runs on the UI thread via App.Post; attempt counters bound each
// polling loop so a broken build fails instead of hanging.

const (
	smokeAccount  = "smoke勇者"
	smokePassword = "smoke-pw-1"

	smokeMaxAuthTries = 30
	smokeMaxExplores  = 30
	smokeMaxRounds    = 80
	smokeMaxSaveTries = 20
	smokePollInterval = 150 * time.Millisecond
	smokeBattlePace   = 80 * time.Millisecond
)

func (d *gameUI) startSmoke() smokeTimer {
	watchdog := d.afterFunc(smokeDeadline, d.smokeWatchdog)
	d.afterFunc(smokeStartDelay, func() {
		if err := d.smokeApp.Post(d.smokeRegisterStep); err != nil {
			d.noteErr(fmt.Errorf("meltemi-game: smoke: post first step: %w", err))
			d.smokeApp.Quit()
		}
	})
	return watchdog
}

func (d *gameUI) runSmoke() error {
	watchdog := d.startSmoke()
	runErr := d.smokeApp.Run()
	watchdog.Stop()
	if runErr == nil && d.firstErr() == nil && !d.smokeStepsComplete {
		d.noteErr(errors.New("meltemi-game: smoke: Run returned before smoke steps completed"))
	}
	return runErr
}

// smokeWatchdog bounds the whole run; once every step completed and the last
// window was removed, the final drain accepting this Post is not a timeout.
func (d *gameUI) smokeWatchdog() {
	_ = d.smokeApp.Post(func() {
		if d.smokeStepsComplete && len(d.smokeApp.Windows()) == 0 {
			return
		}
		d.noteErr(errors.New("meltemi-game: smoke: deadline exceeded, steps incomplete or windows still alive"))
		d.smokeApp.Quit()
	})
}

// smokeRegisterStep fills the form through the public SetValue and clicks
// 登录; the next step falls back to 注册 when the account does not exist,
// so the same script covers a fresh database (register) and a reused one
// (real login) — run the smoke twice against --db to exercise both.
func (d *gameUI) smokeRegisterStep() {
	if d.firstErr() != nil {
		d.abort()
		return
	}
	d.accountInput.SetValue(smokeAccount)
	d.passwordInput.SetValue(smokePassword)
	if d.account != smokeAccount || d.password != smokePassword {
		d.noteErr(fmt.Errorf("meltemi-game: smoke: bindings = %q/%q after SetValue", d.account, d.password))
		d.abort()
		return
	}
	d.loginBtn.Click()
	d.after(smokePollInterval, d.smokeMaybeRegisterStep)
}

// smokeMaybeRegisterStep clicks 注册 only when the login attempt reported an
// unknown account; a successful or still-running login is left alone.
func (d *gameUI) smokeMaybeRegisterStep() {
	if d.firstErr() != nil {
		d.abort()
		return
	}
	if d.user == nil && strings.Contains(d.loginStatus.Text(), "账号不存在") {
		d.registerBtn.Click()
	}
	d.after(smokePollInterval, d.smokeAwaitAuthStep)
}

// smokeAwaitAuthStep waits for the worker goroutine to finish registration
// and the UI thread to open the game windows.
func (d *gameUI) smokeAwaitAuthStep() {
	if d.firstErr() != nil {
		d.abort()
		return
	}
	if d.user == nil {
		if d.smokeAuthTries++; d.smokeAuthTries > smokeMaxAuthTries {
			d.noteErr(fmt.Errorf("meltemi-game: smoke: registration did not complete, status %q", d.loginStatus.Text()))
			d.abort()
			return
		}
		d.after(smokePollInterval, d.smokeAwaitAuthStep)
		return
	}
	if d.mainWin == nil || d.statsWin == nil {
		d.noteErr(errors.New("meltemi-game: smoke: game windows not open after registration"))
		d.abort()
		return
	}
	if got := d.sceneLabel.Text(); !strings.Contains(got, smokeAccount) {
		d.noteErr(fmt.Errorf("meltemi-game: smoke: scene label = %q, want hero name %q", got, smokeAccount))
		d.abort()
		return
	}
	d.after(smokePollInterval, d.smokeExploreStep)
}

// smokeExploreStep clicks 探索 until an encounter starts.
func (d *gameUI) smokeExploreStep() {
	if d.firstErr() != nil {
		d.abort()
		return
	}
	if d.game.InBattle() {
		d.after(smokeBattlePace, d.smokeBattleStep)
		return
	}
	if d.smokeExplores++; d.smokeExplores > smokeMaxExplores {
		d.noteErr(fmt.Errorf("meltemi-game: smoke: no battle after %d explores", smokeMaxExplores))
		d.abort()
		return
	}
	d.exploreBtn.Click()
	d.after(smokePollInterval, d.smokeExploreStep)
}

// smokeBattleStep attacks until the battle resolves one way or the other.
func (d *gameUI) smokeBattleStep() {
	if d.firstErr() != nil {
		d.abort()
		return
	}
	if !d.game.InBattle() {
		d.after(smokePollInterval, d.smokeSaveStep)
		return
	}
	if d.smokeRounds++; d.smokeRounds > smokeMaxRounds {
		d.noteErr(fmt.Errorf("meltemi-game: smoke: battle not resolved after %d rounds", smokeMaxRounds))
		d.abort()
		return
	}
	d.attackBtn.Click()
	d.after(smokeBattlePace, d.smokeBattleStep)
}

// smokeSaveStep asserts the battle paid out, then clicks 存档.
func (d *gameUI) smokeSaveStep() {
	if d.firstErr() != nil {
		d.abort()
		return
	}
	if d.game.Hero.Exp <= 0 && d.game.Hero.Gold == 50 && d.game.Hero.Level == 1 {
		d.noteErr(fmt.Errorf("meltemi-game: smoke: hero made no progress after battle: %+v", d.game.Hero))
		d.abort()
		return
	}
	d.saveBtn.Click()
	d.after(smokePollInterval, d.smokeVerifyStep)
}

// smokeVerifyStep waits for the save to land, then reads the row back
// through the store (smoke-only direct check) and compares it with the
// in-memory hero before closing every window.
func (d *gameUI) smokeVerifyStep() {
	if d.firstErr() != nil {
		d.abort()
		return
	}
	status := d.saveStatus.Text()
	if strings.HasPrefix(status, "存档失败") {
		d.noteErr(fmt.Errorf("meltemi-game: smoke: save failed: %s", status))
		d.abort()
		return
	}
	if !strings.HasPrefix(status, "已存档") {
		if d.smokeSaveTries++; d.smokeSaveTries > smokeMaxSaveTries {
			d.noteErr(fmt.Errorf("meltemi-game: smoke: save did not finish, status %q", status))
			d.abort()
			return
		}
		d.after(smokePollInterval, d.smokeVerifyStep)
		return
	}

	ch, err := d.store.LoadCharacter(d.user.ID)
	if err != nil {
		d.noteErr(fmt.Errorf("meltemi-game: smoke: load saved character: %w", err))
		d.abort()
		return
	}
	hero := d.game.Hero
	if ch.Exp != hero.Exp || ch.Gold != hero.Gold || ch.Level != hero.Level || ch.Name != hero.Name {
		d.noteErr(fmt.Errorf("meltemi-game: smoke: saved row %+v does not match hero %+v", ch, hero))
		d.abort()
		return
	}
	if len(d.logLines) == 0 {
		d.noteErr(errors.New("meltemi-game: smoke: adventure log is empty"))
		d.abort()
		return
	}

	d.smokeStepsComplete = true
	if d.statsWin != nil {
		d.noteErr(d.statsWin.Close())
	}
	d.noteErr(d.mainWin.Close())
}
