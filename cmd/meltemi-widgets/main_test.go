package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zhoudm1743/meltemi/ui"
)

type fakeSmokeRuntime struct {
	posted    []func()
	postErr   error
	quitCalls int
	run       func() error
}

func (f *fakeSmokeRuntime) Post(fn func()) error {
	if f.postErr != nil {
		return f.postErr
	}
	f.posted = append(f.posted, fn)
	return nil
}

func (f *fakeSmokeRuntime) Quit() { f.quitCalls++ }

func (f *fakeSmokeRuntime) Run() error {
	if f.run != nil {
		return f.run()
	}
	return nil
}

func (f *fakeSmokeRuntime) drain() {
	for len(f.posted) != 0 {
		fn := f.posted[0]
		f.posted = f.posted[1:]
		fn()
	}
}

type fakeSmokeTimer struct {
	fired   func()
	stopped bool
}

func (f *fakeSmokeTimer) Stop() bool {
	f.stopped = true
	return true
}

type fakeSmokeScheduler struct{ timers []*fakeSmokeTimer }

func (f *fakeSmokeScheduler) after(_ time.Duration, fn func()) smokeTimer {
	timer := &fakeSmokeTimer{fired: fn}
	f.timers = append(f.timers, timer)
	return timer
}

// fakeModalService stands in for the real window overlay: Show records the
// request, Close records it and delivers the dismiss callback the window
// would run when the overlay leaves the stack.
type fakeModalService struct {
	demo       *demo
	showCalls  int
	closeCalls int
	showErr    error
}

func (f *fakeModalService) Show(*ui.ModalWidget) error {
	f.showCalls++
	return f.showErr
}

func (f *fakeModalService) Close(*ui.ModalWidget) {
	f.closeCalls++
	f.demo.noteModalDismissed()
}

func newTestDemo() (*demo, *fakeSmokeRuntime, *fakeSmokeScheduler, *fakeModalService) {
	runtime := &fakeSmokeRuntime{}
	scheduler := &fakeSmokeScheduler{}
	d := newDemo(nil)
	d.smokeApp = runtime
	d.afterFunc = scheduler.after
	d.initModels()
	fake := &fakeModalService{demo: d}
	d.modalService = fake
	return d, runtime, scheduler, fake
}

func TestDemoModelsBindEveryWidget(t *testing.T) {
	d, _, _, _ := newTestDemo()

	if d.priority != defaultPriority || d.priorityGroup.Value() != defaultPriority {
		t.Errorf("priority = %q/%q, want %q", d.priority, d.priorityGroup.Value(), defaultPriority)
	}
	if got := d.priorityGroup.Options(); len(got) != 3 || got[2] != "High" {
		t.Errorf("priority options = %v, want Low/Normal/High", got)
	}
	if d.theme != defaultTheme || d.themeSelect.Value() != defaultTheme {
		t.Errorf("theme = %q/%q, want %q", d.theme, d.themeSelect.Value(), defaultTheme)
	}
	if got := d.themeSelect.Options(); len(got) != 3 || got[2] != "Dark" {
		t.Errorf("theme options = %v, want System/Light/Dark", got)
	}
	if d.volume != defaultVolume || d.volumeSlider.Value() != defaultVolume || d.progress.Value() != defaultVolume {
		t.Errorf("volume = %v/%v, progress = %v, want %v", d.volume, d.volumeSlider.Value(), d.progress.Value(), defaultVolume)
	}
	if d.quality != defaultQuality || d.qualitySlider.Value() != defaultQuality {
		t.Errorf("quality = %v/%v, want %v", d.quality, d.qualitySlider.Value(), defaultQuality)
	}
	if d.activeTab != 0 || d.tabs.Active() != 0 {
		t.Errorf("active tab = %d/%d, want 0", d.activeTab, d.tabs.Active())
	}
	if d.name != defaultName || d.nameInput.Value() != defaultName {
		t.Errorf("name = %q/%q, want %q", d.name, d.nameInput.Value(), defaultName)
	}
	if d.autoSave != defaultAutoSave || d.autoSaveCheckbox.Value() != defaultAutoSave {
		t.Errorf("autoSave = %v/%v, want %v", d.autoSave, d.autoSaveCheckbox.Value(), defaultAutoSave)
	}
	if d.tooltip == nil || d.tooltip.Text() != tooltipHint {
		t.Errorf("tooltip text = %q, want %q", d.tooltip.Text(), tooltipHint)
	}
}

func TestDemoOnChangeUpdatesBindingsAndProgress(t *testing.T) {
	d, _, _, _ := newTestDemo()

	d.priorityGroup.SetValue("High")
	if d.priority != "High" || !strings.Contains(d.status.Text(), "High") {
		t.Errorf("priority binding/status = %q/%q, want High", d.priority, d.status.Text())
	}

	d.themeSelect.SetValue("Light")
	if d.theme != "Light" || !strings.Contains(d.status.Text(), "Light") {
		t.Errorf("theme binding/status = %q/%q, want Light", d.theme, d.status.Text())
	}

	d.volumeSlider.SetValue(72)
	if d.volume != 72 || d.progress.Value() != 72 {
		t.Errorf("volume/progress = %v/%v, want 72", d.volume, d.progress.Value())
	}
	if !strings.Contains(d.status.Text(), "72") {
		t.Errorf("volume status = %q, want the new value", d.status.Text())
	}

	d.qualitySlider.SetValue(35)
	if d.quality != 35 {
		t.Errorf("quality = %v, want 35", d.quality)
	}

	d.autoSaveCheckbox.SetValue(false)
	if d.autoSave {
		t.Error("auto-save checkbox did not update its binding")
	}
}

func TestDemoTabsKeepInactivePageState(t *testing.T) {
	d, _, _, _ := newTestDemo()

	// The advanced page is inactive at startup; changing its controls through
	// the public API must not switch tabs and must keep the values.
	d.qualitySlider.SetValue(35)
	d.autoSaveCheckbox.SetValue(false)
	if d.tabs.Active() != 0 || d.activeTab != 0 {
		t.Fatalf("active tab = %d/%d after inactive page edits, want 0", d.tabs.Active(), d.activeTab)
	}

	d.tabs.SetActive(1)
	if d.activeTab != 1 || d.tabs.Active() != 1 {
		t.Fatalf("active tab = %d/%d, want 1", d.activeTab, d.tabs.Active())
	}
	if d.qualitySlider.Value() != 35 || d.autoSaveCheckbox.Value() {
		t.Errorf("inactive page state = %v/%v, want 35/false", d.qualitySlider.Value(), d.autoSaveCheckbox.Value())
	}

	d.tabs.SetActive(2)
	if d.activeTab != 2 {
		t.Errorf("active tab = %d, want 2", d.activeTab)
	}
	d.tabs.SetActive(1)
	if d.qualitySlider.Value() != 35 {
		t.Errorf("quality after switching back = %v, want 35", d.qualitySlider.Value())
	}
}

func TestDemoModalFlowUsesHostAndBindings(t *testing.T) {
	d, _, _, fake := newTestDemo()

	d.openButton.Click()
	if fake.showCalls != 1 || !d.modalOpen {
		t.Fatalf("open: show calls = %d, modalOpen = %v, want 1/true", fake.showCalls, d.modalOpen)
	}
	if d.modal == nil {
		t.Fatal("demo has no modal widget")
	}

	d.nameInput.SetValue("Grace")
	if d.name != "Grace" || d.nameInput.Value() != "Grace" {
		t.Errorf("modal input binding = %q/%q, want Grace", d.name, d.nameInput.Value())
	}

	d.saveButton.Click()
	if fake.closeCalls != 1 || d.modalOpen {
		t.Errorf("close: close calls = %d, modalOpen = %v, want 1/false", fake.closeCalls, d.modalOpen)
	}
	if d.modalDismissals != 1 {
		t.Errorf("modal dismissals = %d, want exactly one", d.modalDismissals)
	}
	if d.name != "Grace" {
		t.Errorf("name after close = %q, want Grace", d.name)
	}

	d.openModal()
	if fake.showCalls != 2 {
		t.Errorf("show calls after reopen = %d, want 2", fake.showCalls)
	}
}

func TestDemoModalShowFailureIsRecorded(t *testing.T) {
	d, _, _, fake := newTestDemo()
	fake.showErr = errors.New("overlay unavailable")

	d.openModal()
	if d.modalOpen {
		t.Error("failed ShowModal left the modal marked open")
	}
	if err := d.firstErr(); err == nil || !strings.Contains(err.Error(), "show modal") {
		t.Errorf("show failure error = %v, want a show modal failure", err)
	}

	d.closeModal()
	if fake.closeCalls != 0 {
		t.Errorf("close calls after a failed open = %d, want 0", fake.closeCalls)
	}
}

func TestDemoResetRestoresDefaults(t *testing.T) {
	d, _, _, _ := newTestDemo()

	d.priorityGroup.SetValue("High")
	d.themeSelect.SetValue("Light")
	d.volumeSlider.SetValue(70)
	d.qualitySlider.SetValue(20)
	d.autoSaveCheckbox.SetValue(false)
	d.nameInput.SetValue("Grace")
	d.tabs.SetActive(2)

	d.tooltipButton.Click()
	if d.tooltipClicks != 1 {
		t.Fatalf("tooltip target clicks = %d, want 1", d.tooltipClicks)
	}
	if d.priority != defaultPriority || d.theme != defaultTheme || d.volume != defaultVolume ||
		d.quality != defaultQuality || d.autoSave != defaultAutoSave || d.name != defaultName {
		t.Errorf("reset left %q/%q/%v/%v/%v/%q, want defaults", d.priority, d.theme, d.volume, d.quality, d.autoSave, d.name)
	}
	if d.tabs.Active() != 0 {
		t.Errorf("active tab after reset = %d, want 0", d.tabs.Active())
	}
}

func TestDemoTooltipContentAndHide(t *testing.T) {
	d, _, _, _ := newTestDemo()

	d.tooltip.Content("Updated hint")
	if d.tooltip.Text() != "Updated hint" {
		t.Errorf("tooltip text = %q, want Updated hint", d.tooltip.Text())
	}
	d.tooltip.Hide()
	if !d.tooltip.Enabled() {
		t.Error("Hide disabled the tooltip")
	}
}

func fireAllSteps(t *testing.T, runtime *fakeSmokeRuntime, scheduler *fakeSmokeScheduler) func() error {
	t.Helper()
	return func() error {
		if len(scheduler.timers) != 2 {
			t.Fatalf("timers at Run = %d, want watchdog and first step", len(scheduler.timers))
		}
		for i := 1; i < len(scheduler.timers); i++ {
			if i > 8 {
				t.Fatal("smoke steps did not terminate")
			}
			scheduler.timers[i].fired()
			runtime.drain()
		}
		return nil
	}
}

func TestSmokeStepsUsePublicWidgetsAndQuit(t *testing.T) {
	d, runtime, scheduler, fake := newTestDemo()
	runtime.run = fireAllSteps(t, runtime, scheduler)

	if err := d.runSmoke(); err != nil {
		t.Fatalf("runSmoke: %v", err)
	}
	if !d.smokeStepsComplete || d.smokeStepCount != 4 {
		t.Errorf("stepsComplete=%v steps=%d, want true/4", d.smokeStepsComplete, d.smokeStepCount)
	}
	if runtime.quitCalls != 1 {
		t.Errorf("Quit calls = %d, want 1", runtime.quitCalls)
	}
	if !scheduler.timers[0].stopped {
		t.Error("watchdog was not stopped after Run returned")
	}
	if fake.showCalls != 1 || fake.closeCalls != 1 || d.modalDismissals != 1 {
		t.Errorf("modal calls show/close/dismiss = %d/%d/%d, want 1/1/1", fake.showCalls, fake.closeCalls, d.modalDismissals)
	}
	if d.tooltipClicks != 1 {
		t.Errorf("tooltip target clicks = %d, want 1", d.tooltipClicks)
	}
	if d.tooltip.Text() != "Updated hint" {
		t.Errorf("tooltip text after smoke = %q, want Updated hint", d.tooltip.Text())
	}
	if d.priority != defaultPriority || d.theme != defaultTheme || d.volume != defaultVolume ||
		d.quality != defaultQuality || d.name != defaultName || d.tabs.Active() != 0 {
		t.Errorf("reset did not restore defaults: %q/%q/%v/%v/%q/%d",
			d.priority, d.theme, d.volume, d.quality, d.name, d.tabs.Active())
	}
}

func TestSmokeWatchdogBoundsAStalledRun(t *testing.T) {
	d, runtime, scheduler, _ := newTestDemo()
	runtime.run = func() error {
		scheduler.timers[0].fired()
		runtime.drain()
		return nil
	}

	if err := d.runSmoke(); err == nil || !strings.Contains(err.Error(), "deadline exceeded") {
		t.Errorf("runSmoke error = %v, want deadline exceeded", err)
	}
	if runtime.quitCalls != 1 || !scheduler.timers[0].stopped {
		t.Errorf("watchdog cleanup: Quit=%d stopped=%v, want 1/true", runtime.quitCalls, scheduler.timers[0].stopped)
	}
}

func TestSmokeRejectsRunReturningBeforeSteps(t *testing.T) {
	d, runtime, scheduler, _ := newTestDemo()

	if err := d.runSmoke(); err == nil || !strings.Contains(err.Error(), "before smoke steps completed") {
		t.Errorf("runSmoke error = %v, want premature-return failure", err)
	}
	if runtime.quitCalls != 0 {
		t.Errorf("Quit calls = %d after a plain early return, want 0", runtime.quitCalls)
	}
	if !scheduler.timers[0].stopped {
		t.Error("watchdog was not stopped after the early return")
	}
}

func TestSmokePostFailureRecordsAndQuits(t *testing.T) {
	d, runtime, scheduler, _ := newTestDemo()
	runtime.postErr = errors.New("application closed")

	d.after(time.Millisecond, func() { d.smokeStepsComplete = true })
	scheduler.timers[0].fired()

	err := d.firstErr()
	if err == nil || !strings.Contains(err.Error(), "post step") {
		t.Errorf("post failure error = %v, want a post step failure", err)
	}
	if runtime.quitCalls != 1 {
		t.Errorf("Quit calls = %d after a post failure, want 1", runtime.quitCalls)
	}
	if d.smokeStepsComplete {
		t.Error("failed Post still ran the step")
	}
}

func TestSmokeWatchdogSilentAfterRunReturned(t *testing.T) {
	d, runtime, scheduler, _ := newTestDemo()
	runtime.run = fireAllSteps(t, runtime, scheduler)

	if err := d.runSmoke(); err != nil {
		t.Fatalf("runSmoke: %v", err)
	}
	if !scheduler.timers[0].stopped {
		t.Fatal("runSmoke did not stop the watchdog timer after Run returned")
	}

	runtime.postErr = errors.New("application closed")
	scheduler.timers[0].fired()
	if len(runtime.posted) != 0 {
		t.Fatalf("post-Run watchdog queued %d callbacks, want 0", len(runtime.posted))
	}
	if err := d.firstErr(); err != nil {
		t.Fatalf("post-Run watchdog error = %v, want nil", err)
	}
	if runtime.quitCalls != 1 {
		t.Errorf("post-Run watchdog Quit calls = %d, want the single smoke Quit", runtime.quitCalls)
	}
}
