package main

import (
	"fmt"

	"github.com/zhoudm1743/meltemi/ui"
)

// buildLoginWidgets creates the form components; buildLoginWindow adds the
// window around them. Tests drive the widgets without an app.
func (d *gameUI) buildLoginWidgets() {
	d.accountInput = ui.Input(&d.account).Placeholder("账号（2-16 个字符）").ID("account")
	d.passwordInput = ui.Password(&d.password).Placeholder("密码（4-64 字节）").ID("password")
	d.loginBtn = ui.Button("登录").ID("login").OnClick(d.onLogin)
	d.registerBtn = ui.Button("注册新账号").ID("register").OnClick(d.onRegister)
	d.loginStatus = ui.Label("登录后继续上次的冒险，注册会创建新角色").ID("loginStatus")
}

// buildLoginWindow composes the account/password form. Registration and
// login both go through the store on a worker goroutine; the buttons are
// disabled while a request is in flight.
func (d *gameUI) buildLoginWindow() {
	d.buildLoginWidgets()
	d.loginWin = d.app.Window(loginTitle).
		Size(380, 260).
		MinSize(340, 240).
		Icon(d.icon).
		Content(
			ui.Column(
				d.accountInput,
				d.passwordInput,
				ui.Row(d.loginBtn, d.registerBtn).Gap(12),
				d.loginStatus,
			).Gap(14).Padding(22),
		)
}

// setLoginBusy toggles the form while a store request is in flight.
func (d *gameUI) setLoginBusy(busy bool, hint string) {
	d.loginBtn.SetEnabled(!busy)
	d.registerBtn.SetEnabled(!busy)
	d.loginStatus.SetText(hint)
}

func (d *gameUI) onLogin() {
	if d.account == "" || d.password == "" {
		d.loginStatus.SetText("请输入账号和密码")
		return
	}
	d.setLoginBusy(true, "登录中…")
	// Snapshot the bindings on the UI thread before the worker reads them.
	account, password := d.account, d.password
	d.goWork(func() {
		user, err := d.store.Login(account, password)
		var hero Hero
		if err == nil {
			var ch *Character
			ch, err = d.store.LoadCharacter(user.ID)
			if err == nil {
				hero = heroFromCharacter(ch)
			}
		}
		d.postUI(func() { d.finishAuth(user, hero, err) })
	})
}

func (d *gameUI) onRegister() {
	if err := validateCredentials(d.account, d.password); err != nil {
		d.loginStatus.SetText(err.Error())
		return
	}
	d.setLoginBusy(true, "注册中…")
	account, password := d.account, d.password
	d.goWork(func() {
		user, err := d.store.Register(account, password)
		var hero Hero
		if err == nil {
			hero = NewHero(account)
		}
		d.postUI(func() { d.finishAuth(user, hero, err) })
	})
}

// finishAuth runs on the UI thread. On success it opens the game windows
// and closes the login window; the visible-window count never reaches zero,
// so the default last-window-quit policy does not fire mid-handoff.
func (d *gameUI) finishAuth(user *User, hero Hero, err error) {
	if err != nil {
		d.setLoginBusy(false, err.Error())
		return
	}
	d.user = user
	d.game = NewGame(hero, d.seed)
	d.openWindows()
	if d.loginWin != nil {
		d.loginWin.Close()
	}
	d.appendLog(
		fmt.Sprintf("欢迎来到 Meltemi 勇者传，%s！", hero.Name),
		"点击「探索」开始冒险；战斗胜利可获得经验和金币。",
	)
}
