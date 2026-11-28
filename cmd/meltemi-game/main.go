// Command meltemi-game is a text RPG demo backed by gorm + SQLite: a login
// window (register/login with bcrypt-hashed passwords), a main window (the
// adventure log and the action buttons) and a stats window (vitals bars and
// stat-point allocation). The game logic in game.go is pure and the store
// runs in worker goroutines; every UI update is posted back to the UI
// thread.
//
// With --smoke a timer-driven script drives the public widget API against a
// throwaway database (or the --db one when given): log in — registering only
// when the account is missing — explore until a battle starts, fight it out,
// save, verify the row landed in SQLite, then close every window and let the
// default last-window-quit policy end Run. Running the smoke twice against
// the same --db file covers both the register and the login path.
package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/zhoudm1743/meltemi/ui"
)

// gameCSS is the built-in theme, embedded so the game finds its styles no
// matter which directory it is started from.
//
//go:embed game.css
var gameCSS []byte

const (
	windowTitle     = "Meltemi 勇者传"
	loginTitle      = "登录 · Meltemi 勇者传"
	statsTitle      = "属性"
	maxLogLines     = 300
	smokeStartDelay = 500 * time.Millisecond
	smokeStepDelay  = 150 * time.Millisecond
	smokeDeadline   = 20 * time.Second
)

// smokeRuntime and smokeTimer are the demo-level seams over App and the
// timer so tests can drive the script without a display.
type smokeRuntime interface {
	Post(func()) error
	Quit()
	Windows() []*ui.Window
	Run() error
}

type smokeTimer interface{ Stop() bool }

// gameUI owns the app, the store, the session and every widget handle. All
// widget and session fields are confined to the UI thread; store calls run
// on worker goroutines via goWork and their results come back through
// postUI. err is the first smoke failure, mutex-protected because timer
// goroutines may record it.
type gameUI struct {
	app      *ui.App
	smokeApp smokeRuntime
	store    *Store

	afterFunc   func(time.Duration, func()) smokeTimer
	goWork      func(func())
	postUI      func(func()) error
	openWindows func()
	seed        int64

	// Login window.
	loginWin      *ui.Window
	account       string
	password      string
	accountInput  *ui.InputWidget
	passwordInput *ui.InputWidget
	loginBtn      *ui.ButtonWidget
	registerBtn   *ui.ButtonWidget
	loginStatus   *ui.LabelWidget

	// Session, set once authentication succeeds.
	user *User
	game *Game

	// Main window.
	mainWin    *ui.Window
	sceneLabel *ui.LabelWidget
	logLabel   *ui.LabelWidget
	logScroll  *ui.ScrollLayout
	logLines   []string
	exploreBtn *ui.ButtonWidget
	attackBtn  *ui.ButtonWidget
	skillBtn   *ui.ButtonWidget
	fleeBtn    *ui.ButtonWidget
	potionBtn  *ui.ButtonWidget
	restBtn    *ui.ButtonWidget
	saveBtn    *ui.ButtonWidget
	statsBtn   *ui.ButtonWidget
	saveStatus *ui.LabelWidget

	// Stats window; handles are rebuilt every time it is reopened.
	statsWin    *ui.Window
	statsName   *ui.LabelWidget
	statsLevel  *ui.LabelWidget
	statsHP     *ui.LabelWidget
	statsMP     *ui.LabelWidget
	statsExp    *ui.LabelWidget
	hpBar       *ui.ProgressBarWidget
	mpBar       *ui.ProgressBarWidget
	expBar      *ui.ProgressBarWidget
	statsAtk    *ui.LabelWidget
	statsDef    *ui.LabelWidget
	statsGold   *ui.LabelWidget
	statsPot    *ui.LabelWidget
	statsPoints *ui.LabelWidget
	addAtkBtn   *ui.ButtonWidget
	addDefBtn   *ui.ButtonWidget
	addHpBtn    *ui.ButtonWidget
	addMpBtn    *ui.ButtonWidget

	smokeStepsComplete bool
	smokeAuthTries     int
	smokeExplores      int
	smokeRounds        int
	smokeSaveTries     int

	mu  sync.Mutex
	err error
}

func newGameUI(app *ui.App, store *Store) *gameUI {
	d := &gameUI{
		app:      app,
		smokeApp: app,
		store:    store,
		seed:     time.Now().UnixNano(),
		goWork:   func(fn func()) { go fn() },
	}
	if app != nil {
		d.postUI = app.Post
	}
	d.openWindows = d.openMainWindows
	d.afterFunc = func(delay time.Duration, fn func()) smokeTimer {
		return time.AfterFunc(delay, fn)
	}
	return d
}

func (d *gameUI) noteErr(err error) {
	if err == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.err == nil {
		d.err = err
	}
}

func (d *gameUI) firstErr() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.err
}

// init builds and shows the login window; it is posted before Run so the
// window exists before any smoke timer fires.
func (d *gameUI) init() {
	d.buildLoginWindow()
	d.loginWin.Show()
}

// after schedules the next smoke step through the goroutine-safe Post.
func (d *gameUI) after(delay time.Duration, step func()) {
	d.afterFunc(delay, func() {
		if err := d.smokeApp.Post(step); err != nil {
			d.noteErr(fmt.Errorf("meltemi-game: smoke: post step: %w", err))
			d.smokeApp.Quit()
		}
	})
}

// abort ends the smoke run early; the first recorded error survives.
func (d *gameUI) abort() {
	d.smokeApp.Quit()
}

// defaultDBPath anchors the save file to the per-user config directory so
// the game finds the same database no matter which directory it is started
// from. The directory is created on first use.
func defaultDBPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("meltemi-game: locate user config directory: %w", err)
	}
	dir := filepath.Join(base, "meltemi-game")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("meltemi-game: create config directory: %w", err)
	}
	return filepath.Join(dir, "meltemi-game.db"), nil
}

// loadStyles applies the --css override when one is given, and the embedded
// theme otherwise. LoadStyles is path-based, so the embedded sheet goes
// through a temp file; it is parsed into memory at load time, so the file is
// removed again immediately.
func loadStyles(app *ui.App, override string) error {
	if override != "" {
		return app.LoadStyles(override)
	}
	tmp, err := os.CreateTemp("", "meltemi-game-*.css")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(gameCSS); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return app.LoadStyles(tmp.Name())
}

func main() {
	smoke := flag.Bool("smoke", false, "drive the public API with a timer-posted script against a throwaway database, then exit")
	font := flag.String("font", "", "path to TTF/OTF data replacing the built-in GoRegular face (e.g. Source Han Sans for Chinese); empty keeps the default")
	dbPath := flag.String("db", "", "path to the SQLite database file (default: meltemi-game.db in the user config directory)")
	cssPath := flag.String("css", "", "path to an external stylesheet replacing the built-in game theme")
	flag.Parse()

	if *smoke && *dbPath == "" {
		tmp, err := os.MkdirTemp("", "meltemi-game-smoke")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer os.RemoveAll(tmp)
		*dbPath = filepath.Join(tmp, "smoke.db")
	}
	if *dbPath == "" {
		var err error
		*dbPath, err = defaultDBPath()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	store, err := OpenStore(*dbPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer store.Close()

	app := ui.New()
	if *font != "" {
		fontData, err := os.ReadFile(*font)
		if err != nil {
			fmt.Fprintf(os.Stderr, "meltemi-game: read font %s: %v\n", *font, err)
			os.Exit(1)
		}
		if err := app.RegisterFont(ui.DefaultFont, fontData); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if err := loadStyles(app, *cssPath); err != nil {
		if *cssPath != "" {
			fmt.Fprintf(os.Stderr, "meltemi-game: load styles %s: %v\n", *cssPath, err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "meltemi-game: load embedded styles: %v (continuing unstyled)\n", err)
	}

	d := newGameUI(app, store)
	if *smoke {
		d.seed = 1 // deterministic event sequence for the script
	}
	if err := app.Post(d.init); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var runErr error
	if *smoke {
		runErr = d.runSmoke()
	} else {
		runErr = app.Run()
	}
	if smokeErr := d.firstErr(); smokeErr != nil {
		fmt.Fprintln(os.Stderr, smokeErr)
		if runErr != nil && !errors.Is(runErr, smokeErr) {
			fmt.Fprintf(os.Stderr, "meltemi-game: additional run error: %v\n", runErr)
		}
		os.Exit(1)
	}
	if runErr != nil {
		fmt.Fprintln(os.Stderr, runErr)
		os.Exit(1)
	}
	if *smoke {
		fmt.Println("meltemi-game: smoke: OK")
	}
}
