package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/zhoudm1743/meltemi/ui"
)

type fakeSmokeRuntime struct {
	posted      []func()
	postErr     error
	liveWindows int
	quitCalls   int
	run         func() error
}

func (f *fakeSmokeRuntime) Post(fn func()) error {
	if f.postErr != nil {
		return f.postErr
	}
	f.posted = append(f.posted, fn)
	return nil
}

func (f *fakeSmokeRuntime) Quit() { f.quitCalls++ }

func (f *fakeSmokeRuntime) Windows() []*ui.Window {
	return make([]*ui.Window, f.liveWindows)
}

func (f *fakeSmokeRuntime) Run() error {
	if f.run != nil {
		return f.run()
	}
	return nil
}

type fakeSmokeTimer struct {
	fired   func()
	stopped bool
}

func (f *fakeSmokeTimer) Stop() bool {
	f.stopped = true
	return true
}

type fakeSmokeScheduler struct {
	timers []*fakeSmokeTimer
}

func (f *fakeSmokeScheduler) after(_ time.Duration, fn func()) smokeTimer {
	timer := &fakeSmokeTimer{fired: fn}
	f.timers = append(f.timers, timer)
	return timer
}

func newFakeSmokeGame() (*gameUI, *fakeSmokeRuntime, *fakeSmokeScheduler) {
	runtime := &fakeSmokeRuntime{}
	scheduler := &fakeSmokeScheduler{}
	d := newGameUI(nil, nil)
	d.smokeApp = runtime
	d.afterFunc = scheduler.after
	return d, runtime, scheduler
}

func TestSmokeWatchdogIgnoresCleanupAfterLastWindowClose(t *testing.T) {
	d, runtime, scheduler := newFakeSmokeGame()
	d.smokeStepsComplete = true
	runtime.run = func() error {
		scheduler.timers[0].fired()
		if len(runtime.posted) != 1 {
			t.Fatalf("watchdog Post count = %d, want 1", len(runtime.posted))
		}
		runtime.posted[0]()
		return nil
	}
	if err := d.runSmoke(); err != nil {
		t.Fatalf("runSmoke: %v", err)
	}
	if d.firstErr() != nil {
		t.Errorf("firstErr = %v, want nil (cleanup interleaving is not a timeout)", d.firstErr())
	}
	if runtime.quitCalls != 0 {
		t.Errorf("Quit calls = %d, want 0", runtime.quitCalls)
	}
}

func TestSmokeWatchdogReportsIncompleteSteps(t *testing.T) {
	d, runtime, scheduler := newFakeSmokeGame()
	runtime.run = func() error {
		scheduler.timers[0].fired()
		runtime.posted[0]()
		return nil
	}
	if err := d.runSmoke(); err != nil {
		t.Fatalf("runSmoke: %v", err)
	}
	if d.firstErr() == nil || !strings.Contains(d.firstErr().Error(), "deadline exceeded") {
		t.Errorf("firstErr = %v, want deadline exceeded", d.firstErr())
	}
	if runtime.quitCalls != 1 {
		t.Errorf("Quit calls = %d, want 1", runtime.quitCalls)
	}
}

func TestRunSmokeFlagsEarlyReturn(t *testing.T) {
	d, _, _ := newFakeSmokeGame()
	if err := d.runSmoke(); err != nil {
		t.Fatalf("runSmoke: %v", err)
	}
	if d.firstErr() == nil || !strings.Contains(d.firstErr().Error(), "before smoke steps completed") {
		t.Errorf("firstErr = %v, want early-return error", d.firstErr())
	}
}

func TestLoginValidationMessages(t *testing.T) {
	d, _, _ := newFakeSmokeGame()
	d.buildLoginWidgets()
	d.onLogin()
	if got := d.loginStatus.Text(); got != "请输入账号和密码" {
		t.Errorf("empty login status = %q, want 请输入账号和密码", got)
	}
	d.account = "x"
	d.onRegister()
	if got := d.loginStatus.Text(); !strings.Contains(got, "账号长度") {
		t.Errorf("short account register status = %q, want 账号长度", got)
	}
	d.account = "正常账号"
	d.password = "ab"
	d.onRegister()
	if got := d.loginStatus.Text(); !strings.Contains(got, "密码长度") {
		t.Errorf("short password register status = %q, want 密码长度", got)
	}
}

func TestAppendLogTrimsToMaxLines(t *testing.T) {
	d, _, _ := newFakeSmokeGame()
	d.buildMainWidgets()
	for i := 1; i <= maxLogLines+50; i++ {
		d.appendLog(strconv.Itoa(i))
	}
	if len(d.logLines) != maxLogLines {
		t.Fatalf("logLines = %d, want %d", len(d.logLines), maxLogLines)
	}
	if d.logLines[0] != "51" {
		t.Errorf("oldest kept line = %q, want %q", d.logLines[0], "51")
	}
	if got := strings.Count(d.logView.Value(), "\n"); got != maxLogLines-1 {
		t.Errorf("log view newlines = %d, want %d", got, maxLogLines-1)
	}
	if got, want := d.logView.Cursor(), utf8.RuneCountInString(d.logText); got != want {
		t.Errorf("log caret = %d, want %d (pinned to the newest entry)", got, want)
	}
}

func TestUpdateBattleUITogglesButtons(t *testing.T) {
	d, _, _ := newFakeSmokeGame()
	d.buildMainWidgets()
	d.game = NewGame(NewHero("测试"), 1)
	d.updateBattleUI()
	if !d.exploreBtn.Enabled() || !d.restBtn.Enabled() {
		t.Error("out of battle: explore/rest should be enabled")
	}
	if d.attackBtn.Enabled() || d.skillBtn.Enabled() || d.fleeBtn.Enabled() {
		t.Error("out of battle: attack/skill/flee should be disabled")
	}
	d.game.Battle = &Battle{Monster: Monster{Name: "史莱姆", HP: 10, MaxHP: 10}}
	d.updateBattleUI()
	if d.exploreBtn.Enabled() || d.restBtn.Enabled() {
		t.Error("in battle: explore/rest should be disabled")
	}
	if !d.attackBtn.Enabled() || !d.skillBtn.Enabled() || !d.fleeBtn.Enabled() {
		t.Error("in battle: attack/skill/flee should be enabled")
	}
}

func TestRefreshStatsWithoutStatsWindowIsSafe(t *testing.T) {
	d, _, _ := newFakeSmokeGame()
	d.buildMainWidgets()
	d.game = NewGame(NewHero("无窗"), 1)
	d.refreshStats() // statsWin is nil: must not panic or touch stale widgets
}

func TestOnAllocateSpendsPointAndLogs(t *testing.T) {
	d, _, _ := newFakeSmokeGame()
	d.buildMainWidgets()
	d.game = NewGame(NewHero("加点"), 1)
	d.game.Hero.StatPoints = 1
	d.onAllocate("attack")
	if d.game.Hero.Attack != 14 || d.game.Hero.StatPoints != 0 {
		t.Errorf("after allocate: attack %d points %d, want 14/0", d.game.Hero.Attack, d.game.Hero.StatPoints)
	}
	if len(d.logLines) == 0 || !strings.Contains(d.logLines[len(d.logLines)-1], "攻击 +2") {
		t.Errorf("log tail = %v, want 攻击 +2", d.logLines)
	}
	if got := d.sceneLabel.Text(); !strings.Contains(got, "加点") {
		t.Errorf("scene label = %q, want hero name", got)
	}
}

// newAuthDemo returns a demo wired for synchronous auth-flow tests: store
// work and UI posts run inline and window opening is stubbed out; the main
// widgets exist so the welcome log append in finishAuth has its labels.
func newAuthDemo(store *Store) *gameUI {
	d, _, _ := newFakeSmokeGame()
	d.store = store
	d.goWork = func(fn func()) { fn() }
	d.postUI = func(fn func()) error { fn(); return nil }
	d.openWindows = func() {}
	d.buildLoginWidgets()
	d.buildMainWidgets()
	return d
}

// TestRegisterThenLoginAcrossRestart reproduces the reported scenario: an
// account registered in one run must log in from a fresh Store opened on the
// same database file.
func TestRegisterThenLoginAcrossRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "save.db")

	store1, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore run1: %v", err)
	}
	d1 := newAuthDemo(store1)
	d1.accountInput.SetValue("1234")
	d1.passwordInput.SetValue("pw-1234")
	d1.onRegister()
	if d1.user == nil {
		t.Fatalf("register did not establish a session, status %q", d1.loginStatus.Text())
	}
	if err := store1.Close(); err != nil {
		t.Fatalf("Close run1: %v", err)
	}

	store2, err := OpenStore(dbPath)
	if err != nil {
		t.Fatalf("OpenStore run2: %v", err)
	}
	defer store2.Close()
	d2 := newAuthDemo(store2)
	d2.accountInput.SetValue("1234")
	d2.passwordInput.SetValue("pw-1234")
	d2.onLogin()
	if d2.user == nil {
		t.Fatalf("login after restart failed, status %q", d2.loginStatus.Text())
	}
	if d2.game == nil || d2.game.Hero.Name != "1234" {
		t.Errorf("session hero = %+v, want name 1234", d2.game)
	}

	// Wrong password must fail with the password message, not establish a session.
	d3 := newAuthDemo(store2)
	d3.accountInput.SetValue("1234")
	d3.passwordInput.SetValue("wrong-pw")
	d3.onLogin()
	if d3.user != nil {
		t.Error("login with wrong password established a session")
	}
	if got := d3.loginStatus.Text(); got != "密码错误" {
		t.Errorf("wrong-password status = %q, want 密码错误", got)
	}

	// Unknown account must say so.
	d4 := newAuthDemo(store2)
	d4.accountInput.SetValue("不存在")
	d4.passwordInput.SetValue("pw-1234")
	d4.onLogin()
	if d4.user != nil {
		t.Error("login with unknown account established a session")
	}
	if got := d4.loginStatus.Text(); got != "账号不存在，请先注册" {
		t.Errorf("unknown-account status = %q, want 账号不存在，请先注册", got)
	}
}

func TestDefaultDBPathIsAbsoluteAndStable(t *testing.T) {
	path, err := defaultDBPath()
	if err != nil {
		t.Fatalf("defaultDBPath: %v", err)
	}
	if !filepath.IsAbs(path) {
		t.Errorf("defaultDBPath = %q, want absolute (cwd-independent)", path)
	}
	if filepath.Base(path) != "meltemi-game.db" || filepath.Base(filepath.Dir(path)) != "meltemi-game" {
		t.Errorf("defaultDBPath = %q, want .../meltemi-game/meltemi-game.db", path)
	}
	again, err := defaultDBPath()
	if err != nil || again != path {
		t.Errorf("second defaultDBPath = %q, %v; want same path %q", again, err, path)
	}
}

func TestExportImportJSONRoundTrip(t *testing.T) {
	hero := NewHero("进出口")
	hero.Level = 7
	hero.Exp = 320
	hero.Gold = 999
	hero.Difficulty = DifficultyHard
	hero.AutoPotion = true
	hero.PotionThreshold = 55
	hero.Theme = ThemeDark

	data, err := exportSaveJSON(hero)
	if err != nil {
		t.Fatalf("exportSaveJSON: %v", err)
	}
	got, err := importSaveJSON(data)
	if err != nil {
		t.Fatalf("importSaveJSON: %v", err)
	}
	if got != hero {
		t.Errorf("round trip = %+v, want %+v", got, hero)
	}
}

func TestImportSaveJSONValidation(t *testing.T) {
	valid := Hero{Name: "完整", Level: 2, HP: 50, MaxHP: 100, MP: 10, MaxMP: 50}
	validJSON, err := exportSaveJSON(valid)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"not json", []byte("{")},
		{"wrong version", []byte(`{"version":2,"hero":{"Name":"x","Level":1,"MaxHP":1,"MaxMP":1}}`)},
		{"empty name", []byte(`{"version":1,"hero":{"Name":"","Level":1,"MaxHP":1,"MaxMP":1}}`)},
		{"bad level", []byte(`{"version":1,"hero":{"Name":"x","Level":0,"MaxHP":1,"MaxMP":1}}`)},
		{"hp out of range", []byte(`{"version":1,"hero":{"Name":"x","Level":1,"HP":999,"MaxHP":100,"MP":1,"MaxMP":50}}`)},
	} {
		if _, err := importSaveJSON(tc.data); err == nil {
			t.Errorf("%s: importSaveJSON succeeded, want error", tc.name)
		}
	}
	if _, err := importSaveJSON(validJSON); err != nil {
		t.Errorf("valid export rejected: %v", err)
	}
}

func TestApplySettingsMapsBindings(t *testing.T) {
	d, _, _ := newFakeSmokeGame()
	d.buildMainWidgets()
	d.game = NewGame(NewHero("设置"), 1)
	for i := 0; i < 250; i++ {
		d.appendLog("凑数日志")
	}

	d.setDifficulty = DifficultyEasy
	d.setAutoPotion = true
	d.setThreshold = 45
	d.setTheme = "浅色" // same as the current theme: no stylesheet reload
	d.setLogLines = "100 行"
	d.applySettings()

	h := d.game.Hero
	if h.Difficulty != DifficultyEasy || !h.AutoPotion || h.PotionThreshold != 45 {
		t.Errorf("hero settings = %q/%v/%d, want 简单/true/45", h.Difficulty, h.AutoPotion, h.PotionThreshold)
	}
	if d.maxLogLines != 100 {
		t.Errorf("maxLogLines = %d, want 100", d.maxLogLines)
	}
	if len(d.logLines) != 100 {
		t.Errorf("logLines after trim = %d, want 100", len(d.logLines))
	}
}

func TestThemeAndLogLinesLabelMapping(t *testing.T) {
	if themeFromLabel(themeLabel(ThemeDark)) != ThemeDark || themeFromLabel(themeLabel(ThemeLight)) != ThemeLight {
		t.Error("theme label mapping does not round-trip")
	}
	if got := parseLogLines("300 行"); got != 300 {
		t.Errorf("parseLogLines(300 行) = %d, want 300", got)
	}
	if got := parseLogLines("胡说八道"); got != defaultMaxLogLines {
		t.Errorf("parseLogLines(invalid) = %d, want default %d", got, defaultMaxLogLines)
	}
}

func TestSaveAsyncWritesRow(t *testing.T) {
	store := openTestStore(t)
	user, err := store.Register("存档测试", "secret-pw")
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	d, _, _ := newFakeSmokeGame()
	d.store = store
	d.user = user
	d.game = NewGame(NewHero("存档测试"), 1)
	d.game.Hero.Gold = 321
	d.goWork = func(fn func()) { fn() }
	d.postUI = func(fn func()) error { fn(); return nil }

	done := false
	d.saveAsync(func(err error) {
		done = true
		if err != nil {
			t.Errorf("saveAsync done err = %v", err)
		}
	})
	if !done {
		t.Fatal("saveAsync completion was not delivered")
	}
	ch, err := store.LoadCharacter(user.ID)
	if err != nil {
		t.Fatalf("LoadCharacter: %v", err)
	}
	if ch.Gold != 321 {
		t.Errorf("saved gold = %d, want 321", ch.Gold)
	}
}
