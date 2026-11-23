package ui

import (
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/zhoudm1743/meltemi/internal/driver"
	internalstyle "github.com/zhoudm1743/meltemi/internal/style"
)

func TestModalMeasureArrangeAndDraw(t *testing.T) {
	face := testFace(t)
	content := Button("ok")
	setTreeFace(content, face)
	natural := content.measure(Constraints{})

	m := Modal(content)
	if got := m.measure(Constraints{Max: size(300, 200)}); got != size(300, 200) {
		t.Fatalf("modal measure = %v, want the full viewport (300,200)", got)
	}
	m.arrange(rect(0, 0, 300, 200))
	wantContent := rect((300-natural.Width)/2, (200-natural.Height)/2, natural.Width, natural.Height)
	if content.bounds != wantContent {
		t.Errorf("modal content bounds = %+v, want centered %+v", content.bounds, wantContent)
	}

	painter := &stylePainter{}
	m.drawStyled(&drawContext{face: face, painter: painter}, unresolvedStyle())
	if len(painter.ops) < 2 {
		t.Fatalf("modal paint ops = %+v, want a backdrop plus the content", painter.ops)
	}
	backdrop := painter.ops[0]
	if backdrop.kind != "rect" || backdrop.rect != rect(0, 0, 300, 200) || backdrop.color != defaultTheme.modalBackdrop {
		t.Errorf("backdrop op = %+v, want a full-window dim rect %v", backdrop, defaultTheme.modalBackdrop)
	}
	last := painter.ops[len(painter.ops)-1]
	if last.kind != "text" || last.text != "ok" {
		t.Errorf("last op = %+v, want the modal button text", last)
	}

	// Nil content is an empty spacer: measuring, arranging and drawing stay safe.
	empty := Modal(nil)
	if got := empty.measure(Constraints{}); got != (Size{}) {
		t.Errorf("empty modal measure = %v, want zero", got)
	}
	empty.arrange(rect(0, 0, 0, 0))
	emptyPainter := &stylePainter{}
	empty.drawStyled(&drawContext{face: face, painter: emptyPainter}, unresolvedStyle())
	if len(emptyPainter.ops) != 0 {
		t.Errorf("zero-size modal painted %d ops, want 0", len(emptyPainter.ops))
	}

	// Oversized content clamps into the viewport instead of escaping it.
	wide := fake("wide", 1000, 800)
	mWide := Modal(wide)
	mWide.measure(Constraints{Max: size(300, 200)})
	mWide.arrange(rect(0, 0, 300, 200))
	if wide.bounds.Width > 300 || wide.bounds.Height > 200 {
		t.Errorf("clamped content bounds = %+v, want within 300x200", wide.bounds)
	}
}

func TestModalStyleAndMetadata(t *testing.T) {
	m := Modal(Button("ok"))
	if got := m.ID("dialog").Class("destructive"); got != m {
		t.Error("ID/Class did not return the modal itself")
	}
	meta := m.styleMeta()
	if meta.Type != "Modal" || meta.ID != "dialog" || meta.Class != "destructive" {
		t.Errorf("style meta = %+v, want Type Modal with identity", meta)
	}
	if meta.Hover || meta.Focus || meta.Disabled || meta.Pressed || meta.Checked {
		t.Errorf("a fresh modal must have no states: %+v", meta)
	}

	// The wrapper resolves stylesheet rules like every other component and
	// its resolved opacity reaches the composited draw.
	sheet, err := internalstyle.Parse(strings.NewReader(
		"Modal { opacity: 0.5; }\n.danger { opacity: 0.25; }\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	plain := Modal(Button("x"))
	plain.setResolved(sheet.Resolve(plain.styleMeta(), unresolvedStyle()))
	if got := resolvedComponentOpacity(plain); got != 0.5 {
		t.Errorf("resolved opacity = %v, want 0.5", got)
	}
	danger := Modal(Button("x")).Class("danger")
	danger.setResolved(sheet.Resolve(danger.styleMeta(), unresolvedStyle()))
	if got := resolvedComponentOpacity(danger); got != 0.25 {
		t.Errorf("class resolved opacity = %v, want 0.25", got)
	}

	// The wrapper fills the viewport it is laid out with, like every overlay
	// root: measured against a 300x200 bounds it reports exactly that size.
	inner := Button("inner")
	wrapped := Modal(inner)
	if got := wrapped.measure(Constraints{Max: size(300, 200)}); got != size(300, 200) {
		t.Errorf("modal wrapper measure = %v, want the viewport size (300,200)", got)
	}
	if children := wrapped.childComponents(); len(children) != 1 || children[0] != component(inner) {
		t.Errorf("modal children = %v, want the single content component", children)
	}
}

func TestModalShowCloseAndCallback(t *testing.T) {
	clicks := 0
	content := Button("in").OnClick(func() { clicks++ })
	m := Modal(content)
	closes := 0
	m.OnClose(func() { closes++ })
	fixture := newOverlayTestFixture(t, Button("root"), 320, 240)

	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("ShowModal: %v", err)
		}
	})
	if !m.shown() || len(fixture.window.overlays) != 1 {
		t.Fatalf("ShowModal: shown=%v overlays=%d, want true/1", m.shown(), len(fixture.window.overlays))
	}
	layer := fixture.window.overlays[0]
	if layer.root != component(m) {
		t.Errorf("overlay root = %T, want the modal widget", layer.root)
	}
	if layer.bounds != rect(0, 0, 320, 240) {
		t.Errorf("modal bounds = %+v, want the full window rect", layer.bounds)
	}
	if x, y := content.bounds.X+content.bounds.Width/2, content.bounds.Y+content.bounds.Height/2; x != 160 || y != 120 {
		t.Errorf("modal content center = (%v,%v), want the window center (160,120)", x, y)
	}

	// The modal content stays interactive.
	fixture.post(t, func() {
		point := center(content.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if clicks != 1 {
		t.Errorf("modal button clicks = %d, want 1", clicks)
	}

	// Explicit Close runs the callback exactly once; repeat closes are no-ops.
	fixture.post(t, func() { m.Close() })
	if m.shown() || len(fixture.window.overlays) != 0 || closes != 1 {
		t.Fatalf("Close: shown=%v overlays=%d closes=%d, want false/0/1", m.shown(), len(fixture.window.overlays), closes)
	}
	fixture.post(t, func() { m.Close() })
	if closes != 1 {
		t.Errorf("second Close fired OnClose again: closes=%d", closes)
	}

	// A closed modal may be shown again.
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("re-ShowModal: %v", err)
		}
	})
	if !m.shown() || len(fixture.window.overlays) != 1 {
		t.Fatalf("re-ShowModal: shown=%v overlays=%d, want true/1", m.shown(), len(fixture.window.overlays))
	}
	fixture.post(t, func() { m.Close() })
	if closes != 2 {
		t.Errorf("closes after re-show and close = %d, want 2", closes)
	}
}

func TestModalShowValidation(t *testing.T) {
	fixture := newOverlayTestFixture(t, Button("root"), 200, 120)
	if err := fixture.window.ShowModal(nil); err == nil {
		t.Error("ShowModal(nil) returned no error")
	}

	m := Modal(Button("in"))
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("first ShowModal: %v", err)
		}
	})
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err == nil {
			t.Error("second ShowModal of the same modal returned no error")
		}
	})
	fixture.post(t, func() { m.Close() })

	// A window without any usable viewport cannot host a modal.
	blank := fixture.app.Window("blank").Size(0, 0)
	if err := blank.showModal(Modal(Button("x"))); err == nil {
		t.Error("showModal on a zero-viewport window returned no error")
	}

	// A configured but not yet shown window hosts the modal at the configured
	// size and activates it on Show.
	pre := fixture.app.Window("pre").Size(260, 160)
	preContent := Button("pre")
	preModal := Modal(preContent)
	if err := pre.ShowModal(preModal); err != nil {
		t.Fatalf("pre-Show ShowModal: %v", err)
	}
	preTarget, preRenderer := showUI(t, pre, fixture.backend, fixture.factory)
	t.Cleanup(func() { compositionTestStates.Delete(preTarget) })
	drainStyleFrames(preRenderer)
	if !preModal.shown() || len(pre.overlays) != 1 {
		t.Fatalf("pre-Show modal: shown=%v overlays=%d, want true/1", preModal.shown(), len(pre.overlays))
	}
	if pre.router.root != component(preModal) {
		t.Errorf("Show did not activate the pre-existing modal overlay")
	}
	if preContent.bounds.X+preContent.bounds.Width/2 != 130 || preContent.bounds.Y+preContent.bounds.Height/2 != 80 {
		t.Errorf("pre-Show modal content not centered at the configured size: %+v", preContent.bounds)
	}
}

func TestModalEscClosesNestedTopOnly(t *testing.T) {
	fixture := newOverlayTestFixture(t, Button("root"), 400, 300)
	cancels := 0
	fixture.window.OnCancel(func() { cancels++ })
	closes1, closes2 := 0, 0
	m1 := Modal(Column(Button("a1"), Button("a2"))).OnClose(func() { closes1++ })
	m2 := Modal(Button("b")).OnClose(func() { closes2++ })

	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m1); err != nil {
			t.Errorf("ShowModal(m1): %v", err)
		}
		if err := fixture.window.ShowModal(m2); err != nil {
			t.Errorf("ShowModal(m2): %v", err)
		}
	})
	if len(fixture.window.overlays) != 2 {
		t.Fatalf("overlays = %d, want 2 nested modals", len(fixture.window.overlays))
	}

	// Escape closes only the top modal and returns focus into the lower one.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if len(fixture.window.overlays) != 1 || !m1.shown() || m2.shown() || closes2 != 1 || closes1 != 0 {
		t.Fatalf("first Esc: overlays=%d m1.shown()=%v m2.shown()=%v closes=%d/%d, want 1/true/false/0/1",
			len(fixture.window.overlays), m1.shown(), m2.shown(), closes1, closes2)
	}
	a1 := m1.content.(childContainer).childComponents()[0].(*ButtonWidget)
	if fixture.window.router.focus != component(a1) || !a1.focused {
		t.Errorf("focus after closing the top modal = %v, want the lower modal content",
			fixture.window.router.focus)
	}

	// The second Esc closes the remaining modal; only then does Escape reach
	// the window cancel handler.
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if len(fixture.window.overlays) != 0 || m1.shown() || closes1 != 1 {
		t.Errorf("nested Esc state: overlays=%d m1.shown()=%v closes1=%d, want 0/false/1",
			len(fixture.window.overlays), m1.shown(), closes1)
	}
	if cancels != 1 {
		t.Errorf("window cancels = %d, want 1 after every modal closed", cancels)
	}
}

func TestModalBlocksUnderlyingInput(t *testing.T) {
	rootClicks := 0
	root := Button("root").OnClick(func() { rootClicks++ })
	underlying := Input(nil)
	modalClicks := 0
	modalButton := Button("modal").OnClick(func() { modalClicks++ })
	modalInput := Input(nil)
	m := Modal(Column(modalInput, modalButton))
	fixture := newOverlayTestFixture(t, Column(underlying, root), 400, 300)

	// Focus the underlying control, then open the modal on top of it.
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyTab, 0)) })
	if fixture.window.router.focus != component(underlying) {
		t.Fatalf("setup Tab focus = %v, want the underlying input", fixture.window.router.focus)
	}
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("ShowModal: %v", err)
		}
	})

	// The focus moves into the modal content, so keystrokes cannot reach the
	// underlying input.
	if fixture.window.router.focus != component(modalInput) || !modalInput.focused || underlying.focused {
		t.Fatalf("focus after ShowModal = %v (modal focused %v, underlying focused %v), want the modal input",
			fixture.window.router.focus, modalInput.focused, underlying.focused)
	}
	fixture.post(t, func() { fixture.target.handler(driver.Event{Kind: driver.EventRune, Rune: 'x'}) })
	if got := modalInput.Value(); got != "x" {
		t.Errorf("modal input value = %q, want %q", got, "x")
	}
	if got := underlying.Value(); got != "" {
		t.Errorf("underlying input received rune while modal open: %q", got)
	}

	// Pointer input on the underlying content is swallowed by the modal
	// backdrop: no click, no armed press, modal stays open.
	fixture.post(t, func() {
		point := center(root.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if rootClicks != 0 || root.pressed || !m.shown() || len(fixture.window.overlays) != 1 {
		t.Errorf("underlying click penetrated: clicks=%d pressed=%v shown=%v overlays=%d",
			rootClicks, root.pressed, m.shown(), len(fixture.window.overlays))
	}

	// Tab cycles inside the modal content only.
	fixture.post(t, func() { fixture.target.handler(keyEvent(driver.KeyTab, 0)) })
	if fixture.window.router.focus != component(modalButton) || underlying.focused {
		t.Errorf("Tab inside modal moved focus to %v, want the modal button", fixture.window.router.focus)
	}

	// Closing the modal restores the focus to the previously focused control.
	fixture.post(t, func() { m.Close() })
	if m.shown() || len(fixture.window.overlays) != 0 {
		t.Fatalf("modal still open after Close: shown=%v overlays=%d", m.shown(), len(fixture.window.overlays))
	}
	if fixture.window.router.focus != component(underlying) || !underlying.focused {
		t.Errorf("focus after Close = %v, want the restored underlying input", fixture.window.router.focus)
	}
	fixture.post(t, func() {
		point := center(root.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if rootClicks != 1 {
		t.Errorf("underlying clicks after modal close = %d, want 1", rootClicks)
	}
}

func TestModalOnCloseReentrancy(t *testing.T) {
	fixture := newOverlayTestFixture(t, Button("root"), 240, 160)
	closes := 0
	var m *ModalWidget
	m = Modal(Button("in")).OnClose(func() {
		closes++
		m.Close() // reentrant close from the callback must not fire twice
	})
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("ShowModal: %v", err)
		}
	})
	fixture.post(t, func() { m.Close() })
	if closes != 1 {
		t.Errorf("closes = %d, want exactly one despite the reentrant Close", closes)
	}

	// An OnClose handler may open another modal; it becomes the active layer.
	second := Modal(Button("next"))
	chained := Modal(Button("first")).OnClose(func() {
		if err := fixture.window.ShowModal(second); err != nil {
			t.Errorf("ShowModal from OnClose: %v", err)
		}
	})
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(chained); err != nil {
			t.Errorf("ShowModal(chained): %v", err)
		}
	})
	fixture.post(t, func() { m.Close() }) // no-op: a different modal is open
	fixture.post(t, func() {
		fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
	})
	if !second.shown() || len(fixture.window.overlays) != 1 || fixture.window.overlays[0].root != component(second) {
		t.Errorf("chained modal state: second.shown()=%v overlays=%v, want the second modal active",
			second.shown(), fixture.window.overlays)
	}
}

func TestModalCloseBeforeQueuedShow(t *testing.T) {
	fixture := newOverlayTestFixture(t, Button("root"), 240, 160)
	closes := 0
	m := Modal(Button("in")).OnClose(func() { closes++ })

	// Close immediately after the show request, before the queued show runs:
	// the show is cancelled, nothing opens, and the exactly-once OnClose
	// contract still fires once for the cancelled show.
	if err := fixture.window.ShowModal(m); err != nil {
		t.Fatalf("ShowModal: %v", err)
	}
	m.Close()
	fixture.post(t, func() {})
	if m.shown() || len(fixture.window.overlays) != 0 {
		t.Errorf("modal opened despite the immediate Close: shown=%v overlays=%d", m.shown(), len(fixture.window.overlays))
	}
	if closes != 1 {
		t.Errorf("OnClose fired %d times for the cancelled show, want exactly 1", closes)
	}

	// The modal is fully reusable after a cancelled show.
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("re-ShowModal after cancel: %v", err)
		}
	})
	if !m.shown() || len(fixture.window.overlays) != 1 {
		t.Fatalf("re-ShowModal after cancel: shown=%v overlays=%d, want true/1", m.shown(), len(fixture.window.overlays))
	}
	fixture.post(t, func() { m.Close() })
	if m.shown() || closes != 2 {
		t.Errorf("after re-show: shown=%v closes=%d, want false/2", m.shown(), closes)
	}
}

func TestModalConcurrentShowClose(t *testing.T) {
	fixture := newOverlayTestFixture(t, Button("root"), 240, 160)
	closes := 0
	accepted := int32(0)
	m := Modal(Button("in")).OnClose(func() { closes++ })

	// Hammer ShowModal/Close from several goroutines: every accepted show
	// fires OnClose exactly once at quiescence, and the modal never reports
	// an inconsistent overlay state. Run with -race to validate the
	// cross-thread state transitions.
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				if err := fixture.window.ShowModal(m); err == nil {
					atomic.AddInt32(&accepted, 1)
				}
				m.Close()
			}
		}()
	}
	wg.Wait()
	fixture.post(t, func() {})
	fixture.post(t, func() { m.Close() })
	fixture.post(t, func() {})
	if got := int(atomic.LoadInt32(&accepted)); got != closes {
		t.Errorf("accepted %d shows but OnClose fired %d times, want equal", got, closes)
	}
	if m.shown() || len(fixture.window.overlays) != 0 {
		t.Errorf("modal left open after concurrent show/close: shown=%v overlays=%d", m.shown(), len(fixture.window.overlays))
	}
}

// setModalShowHook installs the deterministic showModal interleave seam and
// returns a cleanup that restores the previous hook.
func setModalShowHook(t *testing.T, hook func(*ModalWidget, int32)) {
	t.Helper()
	previous := modalShowTestHook
	modalShowTestHook = hook
	t.Cleanup(func() { modalShowTestHook = previous })
}

func TestModalCloseDuringShowPublication(t *testing.T) {
	fixture := newOverlayTestFixture(t, Button("root"), 240, 160)
	closes := 0
	m := Modal(Button("in")).OnClose(func() { closes++ })

	// A Close that lands exactly in the publication window — after the
	// overlay push, before the state store — must undo the push and still
	// deliver OnClose exactly once.
	fired := false
	setModalShowHook(t, func(modal *ModalWidget, stage int32) {
		if fired || stage != modalHookAfterPush {
			return
		}
		fired = true
		modal.Close()
	})
	if err := fixture.window.ShowModal(m); err != nil {
		t.Fatalf("ShowModal: %v", err)
	}
	fixture.post(t, func() {})
	if m.shown() || len(fixture.window.overlays) != 0 {
		t.Errorf("publication race left the modal open: shown=%v overlays=%d", m.shown(), len(fixture.window.overlays))
	}
	if closes != 1 {
		t.Errorf("OnClose fired %d times after the publication race, want exactly 1", closes)
	}

	// The modal stays reusable without any cleanup Close.
	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Errorf("re-ShowModal: %v", err)
		}
	})
	if !m.shown() || len(fixture.window.overlays) != 1 {
		t.Fatalf("re-ShowModal: shown=%v overlays=%d, want true/1", m.shown(), len(fixture.window.overlays))
	}
	fixture.post(t, func() { m.Close() })
	if closes != 2 {
		t.Errorf("closes after re-show = %d, want 2", closes)
	}
}

func TestModalCloseBeforeShowFailure(t *testing.T) {
	fixture := newOverlayTestFixture(t, Button("root"), 240, 160)
	closes := 0
	m := Modal(Button("in")).OnClose(func() { closes++ })

	// A Close that lands before the viewport check, on a window that cannot
	// host the modal, must still settle the accepted show with exactly one
	// OnClose instead of losing the Close on the failure path.
	setModalShowHook(t, func(modal *ModalWidget, stage int32) {
		if stage == modalHookBeforeViewport {
			modal.Close()
		}
	})
	zero := fixture.app.Window("zero").Size(0, 0)
	if !m.state.CompareAndSwap(modalIdle, modalPending) {
		t.Fatal("setup: could not arm the pending state")
	}
	var showErr error
	fixture.post(t, func() { showErr = zero.showModal(m) })
	if showErr == nil {
		t.Error("showModal on a zero-viewport window returned no error")
	}
	if closes != 1 {
		t.Errorf("OnClose fired %d times on the failure path, want exactly 1", closes)
	}
	if m.shown() || m.state.Load() != modalIdle {
		t.Errorf("failure path state: shown=%v state=%d, want false/%d", m.shown(), m.state.Load(), modalIdle)
	}
	if len(zero.overlays) != 0 {
		t.Errorf("failure path left %d overlays on the zero window", len(zero.overlays))
	}
}

func TestModalPendingShowOnDestroyedWindow(t *testing.T) {
	fixture := newOverlayTestFixture(t, Button("root"), 240, 160)
	closes := 0
	m := Modal(Button("in")).OnClose(func() { closes++ })
	fixture.post(t, func() {
		if err := fixture.window.destroy(false); err != nil {
			t.Errorf("destroy: %v", err)
		}
	})

	// A pending show that reaches a destroyed window settles instead of
	// pushing an overlay onto a dead window or sticking in modalPending.
	if !m.state.CompareAndSwap(modalIdle, modalPending) {
		t.Fatal("setup: could not arm the pending state")
	}
	var showErr error
	fixture.post(t, func() { showErr = fixture.window.showModal(m) })
	if showErr != nil {
		t.Errorf("settled pending show returned an error: %v", showErr)
	}
	if m.shown() || m.state.Load() != modalIdle {
		t.Errorf("destroyed-window state: shown=%v state=%d, want false/%d", m.shown(), m.state.Load(), modalIdle)
	}
	if len(fixture.window.overlays) != 0 {
		t.Errorf("destroyed window retained %d overlays", len(fixture.window.overlays))
	}
	if closes != 0 {
		t.Errorf("OnClose fired %d times for a dropped show, want 0", closes)
	}
}

func TestModalWindowLifecycleCleanup(t *testing.T) {
	tests := []struct {
		name       string
		operate    func(*overlayTestFixture) error
		wantRouter bool
		wantError  bool
	}{
		{name: "Content", operate: func(f *overlayTestFixture) error {
			f.window.Content(Label("replacement"))
			return nil
		}, wantRouter: true},
		{name: "Hide", operate: func(f *overlayTestFixture) error {
			f.window.Hide()
			return nil
		}, wantRouter: true},
		{name: "CloseHide", operate: func(f *overlayTestFixture) error {
			f.window.CloseAction(CloseHide)
			return f.window.Close()
		}, wantRouter: true},
		{name: "CloseDestroy", operate: func(f *overlayTestFixture) error {
			return f.window.Close()
		}},
		{name: "destroy", operate: func(f *overlayTestFixture) error {
			return f.window.destroy(false)
		}},
		{name: "destroy MakeCurrent failure", operate: func(f *overlayTestFixture) error {
			f.target.makeErr = errOverlayTestMakeCurrent
			defer func() { f.target.makeErr = nil }()
			return f.window.destroy(false)
		}, wantRouter: true, wantError: true},
		{name: "finalize", operate: func(f *overlayTestFixture) error {
			return f.window.finalize()
		}},
		{name: "finalize MakeCurrent failure", operate: func(f *overlayTestFixture) error {
			f.target.makeErr = errOverlayTestMakeCurrent
			return f.window.finalize()
		}, wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			fixture := newOverlayTestFixture(t, Button("root"), 220, 120)
			closes := 0
			m := Modal(Button("in")).OnClose(func() { closes++ })
			fixture.post(t, func() {
				if err := fixture.window.ShowModal(m); err != nil {
					t.Errorf("ShowModal: %v", err)
				}
			})
			if !m.shown() || len(fixture.window.overlays) != 1 {
				t.Fatalf("setup did not open the modal: shown=%v overlays=%d", m.shown(), len(fixture.window.overlays))
			}

			var operationErr error
			if test.wantError {
				fixture.core(t, func() { operationErr = test.operate(fixture) })
			} else {
				fixture.post(t, func() { operationErr = test.operate(fixture) })
			}
			if (operationErr != nil) != test.wantError {
				t.Errorf("lifecycle operation error = %v, wantError=%v", operationErr, test.wantError)
			}
			if len(fixture.window.overlays) != 0 {
				t.Errorf("%s left %d overlays", test.name, len(fixture.window.overlays))
			}
			if m.shown() || m.layer != nil {
				t.Errorf("%s left modal state: shown=%v layer=%v", test.name, m.shown(), m.layer)
			}
			if closes != 1 {
				t.Errorf("%s fired OnClose %d times, want exactly 1", test.name, closes)
			}
			if (fixture.window.router != nil) != test.wantRouter {
				t.Errorf("%s router presence = %v, want %v", test.name, fixture.window.router != nil, test.wantRouter)
			}
			if router := fixture.window.router; router != nil {
				if router.focus != nil || router.press != nil || router.hover != nil {
					t.Errorf("%s left router interaction: focus=%v press=%v hover=%v",
						test.name, router.focus, router.press, router.hover)
				}
			}

			// A late Escape or click must not resurrect the modal.
			fixture.post(t, func() {
				fixture.target.handler(driver.Event{Kind: driver.EventKey, Key: driver.KeyEscape, Action: driver.ActionPress})
				fixture.target.handler(leftPress(driver.Point{X: 10, Y: 10}))
				fixture.target.handler(leftRelease(driver.Point{X: 10, Y: 10}))
			})
			if len(fixture.window.overlays) != 0 || m.shown() {
				t.Errorf("late input resurrected the modal: overlays=%d shown=%v", len(fixture.window.overlays), m.shown())
			}
		})
	}
}

func TestModalLogicalResizeReanchorsToNewViewport(t *testing.T) {
	value := ""
	sel := Select(&value, "Red", "Green")
	underClicks := 0
	under := Button("under").OnClick(func() { underClicks++ })
	m := Modal(Column(sel))
	fixture := newOverlayTestFixture(t, Column(under), 320, 240)

	fixture.post(t, func() {
		if err := fixture.window.ShowModal(m); err != nil {
			t.Fatalf("ShowModal: %v", err)
		}
	})
	if len(fixture.window.overlays) != 1 {
		t.Fatalf("overlays = %d, want 1 modal", len(fixture.window.overlays))
	}
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen || len(fixture.window.overlays) != 2 {
		t.Fatalf("select popup: open=%v overlays=%d, want true/2", sel.popupOpen, len(fixture.window.overlays))
	}

	// A logical resize must dismiss the anchored popup and grow the modal to
	// the new viewport instead of leaving both at their old geometry.
	size := driver.Size{Width: 480, Height: 360}
	fixture.post(t, func() {
		fixture.target.setLogicalSize(size)
		fixture.target.handler(driver.Event{Kind: driver.EventResize, Window: fixture.target, Size: size})
	})
	if sel.popupOpen || sel.popupComponent != nil || len(fixture.window.overlays) != 1 {
		t.Fatalf("resize left the popup: open=%v component=%v overlays=%d",
			sel.popupOpen, sel.popupComponent, len(fixture.window.overlays))
	}
	layer := fixture.window.overlays[0]
	if layer.root != component(m) || layer.bounds != rect(0, 0, 480, 360) {
		t.Fatalf("modal layer after resize = root %T bounds %+v, want the modal at 0,0,480,360", layer.root, layer.bounds)
	}
	if m.bounds != rect(0, 0, 480, 360) {
		t.Errorf("modal widget bounds = %+v, want the new viewport", m.bounds)
	}
	if got := center(m.contentRect); got != (driver.Point{X: 240, Y: 180}) {
		t.Errorf("modal content center = %+v, want the new viewport center (240,180)", got)
	}

	// The backdrop and its clip cover the enlarged viewport.
	recorder := &overlayRecordingRenderer{renderer: fixture.renderer}
	fixture.core(t, func() {
		fixture.window.renderer = recorder
		if err := fixture.window.redraw(); err != nil {
			t.Errorf("redraw: %v", err)
		}
		fixture.window.renderer = fixture.renderer
	})
	clipFound, backdropFound := false, false
	for _, op := range recorder.ops {
		switch {
		case op.kind == "clip" && op.rect == rect(0, 0, 480, 360):
			clipFound = true
		case op.kind == "rect" && op.rect == rect(0, 0, 480, 360) && op.color == defaultTheme.modalBackdrop:
			backdropFound = true
		}
	}
	if !clipFound || !backdropFound {
		t.Errorf("backdrop not redrawn at the new viewport: clip=%v backdrop=%v ops=%v", clipFound, backdropFound, recorder.ops)
	}

	// A press in the margin the old bounds did not cover must hit the modal,
	// not fall outside every overlay and dismiss it.
	margin := driver.Point{X: 470, Y: 350}
	fixture.post(t, func() {
		fixture.target.handler(leftPress(margin))
		fixture.target.handler(leftRelease(margin))
	})
	if !m.shown() || len(fixture.window.overlays) != 1 || underClicks != 0 || under.pressed {
		t.Errorf("margin press: shown=%v overlays=%d underClicks=%d pressed=%v",
			m.shown(), len(fixture.window.overlays), underClicks, under.pressed)
	}

	// The select still opens and anchors inside the new viewport.
	fixture.post(t, func() {
		point := center(sel.bounds)
		fixture.target.handler(leftPress(point))
		fixture.target.handler(leftRelease(point))
	})
	if !sel.popupOpen || len(fixture.window.overlays) != 2 {
		t.Fatalf("reopen after resize: open=%v overlays=%d", sel.popupOpen, len(fixture.window.overlays))
	}
	bounds := fixture.window.overlays[1].bounds
	if bounds.X < 0 || bounds.Y < 0 || bounds.X+bounds.Width > 480 || bounds.Y+bounds.Height > 360 {
		t.Errorf("popup bounds %+v escape the resized viewport", bounds)
	}
}
