// Command meltemi-widgets is the public-API showcase for the expanded widget
// set: RadioGroup, Select, List, Table, Tree, Slider, ProgressBar, Tabs, Modal, Message, Alert, Confirm and Tooltip
// composed alongside the existing Label, Button, Input and Checkbox. The
// window keeps every new control live-bound to the demo model: changing a
// radio, select, slider or checkbox updates the bound value, the status line
// and — for the volume slider — the progress bar. The second tab page starts
// inactive and keeps its state across switches, the third opens a modal with
// a bound input, and a tooltip wraps the reset button.
//
// With --smoke a timer-driven script posts to the UI thread and exercises the
// same public API: value changes, inactive-page retention, tab switching, the
// real window overlay for the modal, and tooltip content/hide paths. It closes
// the window and quits under a watchdog. Hover-driven tooltip timing and the
// Select popup need real pointer injection, which the bounded smoke does not
// attempt; their interaction tests live in package ui.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/zhoudm1743/meltemi/ui"
)

const (
	windowTitle = "Meltemi Widgets"

	smokeStartDelay = 500 * time.Millisecond
	smokeStepDelay  = 150 * time.Millisecond
	smokeDeadline   = 15 * time.Second
)

const (
	defaultPriority = "Normal"
	defaultTheme    = "Dark"
	defaultVolume   = 40.0
	defaultQuality  = 60.0
	defaultName     = "Ada"
	defaultAutoSave = true

	tooltipHint = "Reset every bound value"
)

// smokeRuntime and smokeTimer are the demo-level seams over App and the timer
// scheduler, so the deterministic tests can drive the script without a
// display or a real clock.
type smokeRuntime interface {
	Post(func()) error
	Quit()
	Run() error
}

type smokeTimer interface{ Stop() bool }

// modalService is the demo-level seam over Window.ShowModal/Modal.Close. The
// real implementation reaches the window overlay; tests record the calls and
// deliver the dismiss callback when Close runs.
type modalService interface {
	Show(*ui.ModalWidget) error
	Close(*ui.ModalWidget)
}

type windowModalService struct{ window *ui.Window }

func (s windowModalService) Show(m *ui.ModalWidget) error { return s.window.ShowModal(m) }

func (s windowModalService) Close(m *ui.ModalWidget) { m.Close() }

// demo owns the app, the bound model and every widget the script touches.
// The components and the model fields are UI-thread confined: every smoke
// step runs inside a function passed to App.Post, and a timer goroutine only
// calls Post. err is mutex-protected because a timer may record a Post
// failure.
type demo struct {
	app      *ui.App
	smokeApp smokeRuntime
	win      *ui.Window

	// bound model
	priority  string
	theme     string
	volume    float64
	quality   float64
	activeTab int
	name      string
	choice    string
	autoSave  bool

	// widgets
	status           *ui.LabelWidget
	priorityGroup    *ui.RadioGroupWidget
	themeSelect      *ui.SelectWidget
	choiceList       *ui.ListWidget
	table            *ui.TableWidget
	tree             *ui.TreeWidget
	treeRoot         *ui.TreeNode
	volumeSlider     *ui.SliderWidget
	progress         *ui.ProgressBarWidget
	qualitySlider    *ui.SliderWidget
	autoSaveCheckbox *ui.CheckboxWidget
	tabs             *ui.TabsWidget
	nameInput        *ui.InputWidget
	openButton       *ui.ButtonWidget
	saveButton       *ui.ButtonWidget
	cancelButton     *ui.ButtonWidget
	resetButton      *ui.ButtonWidget
	tooltipButton    *ui.ButtonWidget
	tooltip          *ui.TooltipWidget
	modal            *ui.ModalWidget
	messageButton    *ui.ButtonWidget
	confirmButton    *ui.ButtonWidget
	modalService     modalService
	modalOpen        bool
	modalDismissals  int
	tooltipClicks    int

	afterFunc func(time.Duration, func()) smokeTimer

	smokeStepsComplete bool
	smokeStepCount     int
	runReturned        bool
	mu                 sync.Mutex
	err                error
}

func newDemo(app *ui.App) *demo {
	return &demo{
		app:      app,
		smokeApp: app,
		afterFunc: func(delay time.Duration, fn func()) smokeTimer {
			return time.AfterFunc(delay, fn)
		},
	}
}

// initModels seeds the model, builds every component and wires the bindings.
// It is split from init so the deterministic tests can build the widgets
// without an App or a window.
func (d *demo) initModels() {
	d.priority = defaultPriority
	d.theme = defaultTheme
	d.volume = defaultVolume
	d.quality = defaultQuality
	d.name = defaultName
	d.autoSave = defaultAutoSave
	d.activeTab = 0

	d.status = ui.Label("Adjust the form; bindings and handlers update live.")

	d.priorityGroup = ui.RadioGroup(&d.priority, "Low", "Normal", "High").OnChange(func(value string) {
		d.setStatus(fmt.Sprintf("priority = %s", value))
	})

	d.themeSelect = ui.Select(&d.theme, "System", "Light", "Dark").
		Placeholder("Choose a theme").
		OnChange(func(value string) {
			d.setStatus(fmt.Sprintf("theme = %s", value))
		})

	d.choiceList = ui.List(&d.choice, "Alpha", "Beta", "Gamma", "Delta", "Epsilon").OnChange(func(value string) {
		d.setStatus(fmt.Sprintf("choice = %s", value))
	})

	d.table = ui.Table(
		[]string{"Name", "Value", "Note"},
		[][]string{
			{"alpha", "1", "first"},
			{"beta", "2", "second"},
			{"gamma", "3", "third"},
		},
	).OnSelect(func(row int) {
		d.setStatus(fmt.Sprintf("table row = %d", row))
	})

	d.treeRoot = ui.NewTreeNode("root",
		ui.NewTreeNode("src",
			ui.NewTreeNode("main.go"),
			ui.NewTreeNode("list.go"),
		),
		ui.NewTreeNode("README.md"),
	)
	d.tree = ui.Tree(d.treeRoot).OnSelect(func(node *ui.TreeNode) {
		if node != nil {
			d.setStatus("tree = " + node.Text)
		}
	})

	d.progress = ui.ProgressBar(d.volume)
	d.volumeSlider = ui.Slider(&d.volume).Range(0, 100).Step(1).OnChange(func(value float64) {
		d.progress.SetValue(value)
		d.setStatus(fmt.Sprintf("volume = %.0f", value))
	})

	d.qualitySlider = ui.Slider(&d.quality).Range(0, 100).Step(5).OnChange(func(value float64) {
		d.setStatus(fmt.Sprintf("quality = %.0f", value))
	})

	d.autoSaveCheckbox = ui.Checkbox("Auto-save changes", &d.autoSave).OnChange(func(value bool) {
		d.setStatus(fmt.Sprintf("auto-save = %v", value))
	})

	d.nameInput = ui.Input(&d.name).Placeholder("Profile name")

	d.openButton = ui.Button("Open modal").OnClick(d.openModal)
	d.messageButton = ui.Button("Show message").OnClick(func() {
		if d.win != nil {
			d.win.ShowMessage(ui.NewMessage("Saved successfully").Kind(ui.MessageSuccess))
		}
	})

	d.confirmButton = ui.Button("Confirm dialog").OnClick(func() {
		if d.win == nil {
			return
		}
		confirm := ui.Confirm("Delete save?", "This cannot be undone.", func(ok bool) {
			if ok {
				d.setStatus("confirm = deleted")
			} else {
				d.setStatus("confirm = cancelled")
			}
		})
		_ = d.win.ShowModal(confirm)
	})
	d.saveButton = ui.Button("Save").OnClick(func() {
		d.setStatus(fmt.Sprintf("saved name = %q", d.name))
		d.closeModal()
	})
	d.cancelButton = ui.Button("Cancel").OnClick(d.closeModal)
	d.resetButton = ui.Button("Reset values").OnClick(d.resetAll)
	d.tooltipButton = d.resetButton
	d.tooltip = ui.Tooltip(d.tooltipButton, tooltipHint)

	d.modal = ui.Modal(ui.Column(
		ui.Label("Edit profile"),
		ui.Label("The modal input is bound to the demo model."),
		d.nameInput,
		ui.Row(d.saveButton, d.cancelButton).Gap(8),
	).Gap(12).Padding(20)).OnClose(d.noteModalDismissed)

	formPage := ui.Column(
		ui.Label("Priority"),
		d.priorityGroup,
		ui.Label("Theme"),
		d.themeSelect,
		ui.Label("List"),
		d.choiceList,
		ui.Label("Volume"),
		d.volumeSlider,
		d.progress,
	).Gap(10)
	advancedPage := ui.Column(
		ui.Label("Quality"),
		d.qualitySlider,
		d.autoSaveCheckbox,
		ui.Label("Table"),
		d.table,
		ui.Label("Tree"),
		d.tree,
		ui.Label("This page was inactive at startup; its values survive tab switches."),
	).Gap(10)
	overlayPage := ui.Column(
		ui.Label("Message"),
		d.messageButton,
		d.confirmButton,
		ui.Label("Modal and tooltip"),
		d.openButton,
		d.tooltip,
		ui.Label("Hover the reset button for a passive tooltip; the modal input receives focus."),
	).Gap(12)

	d.tabs = ui.Tabs(&d.activeTab,
		ui.Tab("Form", formPage),
		ui.Tab("Advanced", advancedPage),
		ui.Tab("Overlays", overlayPage),
	).OnChange(func(index int) {
		d.setStatus(fmt.Sprintf("tab = %d", index))
	})
}

// init builds the window from the public API and shows it. Posted before Run,
// so the window is arranged before any smoke timer fires.
func (d *demo) init() {
	d.initModels()

	d.win = d.app.Window(windowTitle).Size(720, 620).Content(
		ui.Scroll(ui.Column(
			ui.Label("Meltemi widgets"),
			d.status,
			d.tabs,
		).Gap(16).Padding(24)),
	)
	d.modalService = windowModalService{window: d.win}
	d.win.Show()
}

func (d *demo) setStatus(text string) {
	if d.status != nil {
		d.status.SetText(text)
	}
}

func (d *demo) openModal() {
	if d.modal == nil || d.modalService == nil {
		return
	}
	if err := d.modalService.Show(d.modal); err != nil {
		d.noteErr(fmt.Errorf("meltemi-widgets: show modal: %w", err))
		return
	}
	d.modalOpen = true
	d.setStatus("Modal open; the input is bound to the model.")
}

func (d *demo) closeModal() {
	if d.modal == nil || d.modalService == nil || !d.modalOpen {
		return
	}
	d.modalService.Close(d.modal)
	d.modalOpen = false
	d.setStatus(fmt.Sprintf("Modal closed; name = %q", d.name))
}

// noteModalDismissed runs from Modal.OnClose — once for every accepted show,
// whichever path closed the overlay.
func (d *demo) noteModalDismissed() {
	d.modalOpen = false
	d.modalDismissals++
}

func (d *demo) resetAll() {
	d.tooltipClicks++

	d.priorityGroup.SetValue(defaultPriority)
	d.themeSelect.SetValue(defaultTheme)
	d.volumeSlider.SetValue(defaultVolume)
	d.qualitySlider.SetValue(defaultQuality)
	d.autoSaveCheckbox.SetValue(defaultAutoSave)
	d.nameInput.SetValue(defaultName)
	d.tabs.SetActive(0)
	d.setStatus("Defaults restored")
}

func (d *demo) noteErr(err error) {
	if err == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.err == nil {
		d.err = err
	}
}

func (d *demo) firstErr() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.err
}

func (d *demo) markRunReturned() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.runReturned = true
}

func (d *demo) hasRunReturned() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.runReturned
}

// after schedules the next smoke step. The timer goroutine only calls the
// goroutine-safe App.Post; a Post failure is recorded and Quit keeps an
// unattended run from hanging.
func (d *demo) after(delay time.Duration, step func()) {
	d.afterFunc(delay, func() {
		if err := d.smokeApp.Post(step); err != nil {
			d.noteErr(fmt.Errorf("meltemi-widgets: smoke: post step: %w", err))
			d.smokeApp.Quit()
		}
	})
}

func (d *demo) abort(err error) {
	d.noteErr(err)
	d.smokeApp.Quit()
}

func (d *demo) smokeValuesStep() {
	if d.firstErr() != nil {
		d.abort(d.firstErr())
		return
	}
	d.smokeStepCount++

	d.priorityGroup.SetValue("High")
	d.themeSelect.SetValue("Light")
	d.volumeSlider.SetValue(65)
	d.qualitySlider.SetValue(35)
	d.autoSaveCheckbox.SetValue(false)
	if d.priority != "High" || d.priorityGroup.Value() != "High" ||
		d.theme != "Light" || d.themeSelect.Value() != "Light" ||
		d.volume != 65 || d.volumeSlider.Value() != 65 || d.progress.Value() != 65 ||
		d.quality != 35 || d.qualitySlider.Value() != 35 || d.autoSave || d.autoSaveCheckbox.Value() {
		d.abort(fmt.Errorf("meltemi-widgets: smoke: bindings = %q/%q/%v/%v/%v/%v, want High/Light/65/65/35/false",
			d.priority, d.theme, d.volume, d.progress.Value(), d.quality, d.autoSave))
		return
	}
	if d.tabs.Active() != 0 || d.activeTab != 0 {
		d.abort(fmt.Errorf("meltemi-widgets: smoke: active tab = %d/%d after inactive edits, want 0", d.tabs.Active(), d.activeTab))
		return
	}

	d.tabs.SetActive(1)
	if d.activeTab != 1 || d.tabs.Active() != 1 ||
		d.qualitySlider.Value() != 35 || d.autoSaveCheckbox.Value() {
		d.abort(fmt.Errorf("meltemi-widgets: smoke: advanced page state = %d/%v/%v, want 1/35/false",
			d.tabs.Active(), d.qualitySlider.Value(), d.autoSaveCheckbox.Value()))
		return
	}

	d.after(smokeStepDelay, d.smokeModalStep)
}

func (d *demo) smokeModalStep() {
	if d.firstErr() != nil {
		d.abort(d.firstErr())
		return
	}
	d.smokeStepCount++

	if d.tabs.Active() != 1 {
		d.abort(fmt.Errorf("meltemi-widgets: smoke: active tab = %d before modal step, want 1", d.tabs.Active()))
		return
	}
	d.tabs.SetActive(2)
	d.openButton.Click()
	if !d.modalOpen {
		d.abort(errors.New("meltemi-widgets: smoke: modal did not open"))
		return
	}
	d.nameInput.SetValue("Grace")
	if d.name != "Grace" || d.nameInput.Value() != "Grace" {
		d.abort(fmt.Errorf("meltemi-widgets: smoke: modal input = %q/%q, want Grace", d.name, d.nameInput.Value()))
		return
	}

	d.after(smokeStepDelay, d.smokeCloseModalStep)
}

func (d *demo) smokeCloseModalStep() {
	if d.firstErr() != nil {
		d.abort(d.firstErr())
		return
	}
	d.smokeStepCount++

	if !d.modalOpen {
		d.abort(errors.New("meltemi-widgets: smoke: modal closed before the close step"))
		return
	}
	d.saveButton.Click()
	if d.modalOpen {
		d.abort(errors.New("meltemi-widgets: smoke: Save did not close the modal"))
		return
	}
	if d.name != "Grace" {
		d.abort(fmt.Errorf("meltemi-widgets: smoke: name = %q after close, want Grace", d.name))
		return
	}

	d.after(smokeStepDelay, d.smokeTooltipStep)
}

func (d *demo) smokeTooltipStep() {
	if d.firstErr() != nil {
		d.abort(d.firstErr())
		return
	}
	d.smokeStepCount++

	if d.modalDismissals != 1 {
		d.abort(fmt.Errorf("meltemi-widgets: smoke: modal dismissals = %d, want exactly one", d.modalDismissals))
		return
	}
	if d.tooltip.Text() != tooltipHint {
		d.abort(fmt.Errorf("meltemi-widgets: smoke: tooltip text = %q, want %q", d.tooltip.Text(), tooltipHint))
		return
	}

	d.tooltipButton.Click()
	if d.tooltipClicks != 1 {
		d.abort(fmt.Errorf("meltemi-widgets: smoke: tooltip target clicks = %d, want 1", d.tooltipClicks))
		return
	}
	if d.priority != defaultPriority || d.theme != defaultTheme || d.volume != defaultVolume ||
		d.quality != defaultQuality || d.name != defaultName || d.tabs.Active() != 0 ||
		d.priorityGroup.Value() != defaultPriority || d.themeSelect.Value() != defaultTheme ||
		d.volumeSlider.Value() != defaultVolume || d.qualitySlider.Value() != defaultQuality ||
		d.nameInput.Value() != defaultName {
		d.abort(errors.New("meltemi-widgets: smoke: reset did not restore every default"))
		return
	}

	d.tooltip.Content("Updated hint")
	if d.tooltip.Text() != "Updated hint" {
		d.abort(fmt.Errorf("meltemi-widgets: smoke: tooltip text after Content = %q", d.tooltip.Text()))
		return
	}
	d.tooltip.Hide()

	d.smokeStepsComplete = true
	if d.win != nil {
		d.noteErr(d.win.Close())
	}
	d.smokeApp.Quit()
}

// smokeWatchdog bounds the whole run: if Run has not returned by the
// deadline — a stuck close, a lost step — it records the hang and quits. A
// clean run exits long before; a quit app drops the watchdog's Post.
func (d *demo) smokeWatchdog() {
	if d.hasRunReturned() {
		return
	}
	if err := d.smokeApp.Post(func() {
		if d.hasRunReturned() {
			return
		}
		d.noteErr(errors.New("meltemi-widgets: smoke: deadline exceeded, Run has not returned"))
		d.smokeApp.Quit()
	}); err != nil {
		return
	}
}

func (d *demo) startSmoke() smokeTimer {
	watchdog := d.afterFunc(smokeDeadline, d.smokeWatchdog)
	d.after(smokeStartDelay, d.smokeValuesStep)
	return watchdog
}

func (d *demo) runSmoke() error {
	watchdog := d.startSmoke()
	runErr := d.smokeApp.Run()
	d.markRunReturned()
	watchdog.Stop()
	d.noteErr(runErr)
	if !d.smokeStepsComplete && d.firstErr() == nil {
		d.noteErr(errors.New("meltemi-widgets: smoke: Run returned before smoke steps completed"))
	}
	return d.firstErr()
}

func main() {
	smoke := flag.Bool("smoke", false, "drive the public widget API with a timer-posted script, then exit")
	flag.Parse()

	app := ui.New()
	d := newDemo(app)
	if err := app.Post(d.init); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var err error
	if *smoke {
		err = d.runSmoke()
	} else {
		err = app.Run()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
