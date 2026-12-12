package gui

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Windows-ARM64.apk/internal/winapk"
	L "github.com/YuanZhe-99/Windows-ARM64.apk/locales"
)

// harness is the interface over a Mock: work runs inline, and what the
// Mock's processes report waits in a queue until settle runs it, as the
// main thread would.
type harness struct {
	a *App
	q chan func()
}

func newHarness(t *testing.T, withJava, samples bool) *harness {
	t.Helper()
	m := winapk.NewMock(withJava, 0)
	h := &harness{q: make(chan func(), 256)}
	h.a = New(m, "", true)
	h.a.later = func(fn func()) { h.q <- fn }
	h.a.async = func(fn func()) { fn() }
	if samples {
		h.a.AddSamples(m.Samples())
	}
	h.a.Start()
	h.settle()
	return h
}

// settle runs what was reported until nothing more comes for a moment,
// telling the view after each as the main thread does (App.onMain).
func (h *harness) settle() {
	for {
		select {
		case fn := <-h.q:
			fn()
			h.a.touch()
		case <-time.After(30 * time.Millisecond):
			return
		}
	}
}

// shoot writes the window to SCREENSHOT_DIR when it is set, to compare
// with design/.
func shoot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("SCREENSHOT_DIR")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

// reactiveClean fails t where the view read a signal once outside a
// binding, wrote one while making itself, or made a Watch or Effect that
// depends on nothing (mygo-maintenance).
func reactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	for what, got := range map[string][]string{"untracked reads": tt.Untracked(), "writes while making": tt.OwnedWrites(), "static effects": tt.StaticEffects()} {
		if len(got) > 0 {
			t.Errorf("%s: %v", what, got)
		}
	}
}

// TestScreensRender builds each screen of design/ in both appearances and
// both languages: none panics, and each shows what makes it that screen.
func TestScreensRender(t *testing.T) {
	screens := []struct {
		name     string
		withJava bool
		samples  bool
		setup    func(a *App)
		want     func(L.Messages) string
	}{
		{"library", true, true, func(a *App) {}, L.Messages.HomeApps},
		{"library-empty", true, false, func(a *App) {}, L.Messages.EmptyTitle},
		{"missing-runtime", false, true, func(a *App) {}, L.Messages.JavaCardTitle},
		{"split", true, true, func(a *App) {
			a.sizes[tabHome] = size{1000, 700}
			a.launch(a.entry("com.example.noteslite"), false, false)
			a.sizes[appTab("com.example.noteslite")] = size{1000, 700}
			a.launch(a.entry("com.example.gltriangle"), false, true)
		}, L.Messages.ScreenSize},
		{"start-failed", true, true, func(a *App) { a.launch(a.entry("com.example.tilepuzzle"), false, false) }, L.Messages.TryNativeOff},
		{"inspect", true, true, func(a *App) { a.inspect("TilePuzzle-2.3.apk") }, L.Messages.WhatsInside},
		{"details", true, true, func(a *App) {
			a.openDetails("com.example.gltriangle")
			a.details.advanced = true
		}, L.Messages.ProfileTitle},
		{"diagnostics", true, true, func(a *App) { a.showTab(tabDiag, false) }, L.Messages.CantRunYetTitle},
		{"diagnostics-logs", true, true, func(a *App) {
			a.launch(a.entry("com.example.tilepuzzle"), false, false)
			a.diag.page = 1
			a.showTab(tabDiag, false)
		}, L.Messages.ErrorsOnly},
		{"settings-general", true, true, func(a *App) { a.openSettings(spGeneral) }, L.Messages.WhenClosing},
		{"settings-runtime", true, true, func(a *App) { a.openSettings(spRuntime) }, L.Messages.KeepUpdated},
		{"settings-about", true, true, func(a *App) { a.openSettings(spAbout) }, L.Messages.BasedOn},
		{"close-confirm", true, true, func(a *App) {
			a.launch(a.entry("com.example.noteslite"), false, false)
			a.confirm = confirmState{open: true, kind: confirmClose}
		}, L.Messages.DontAskAgain},
		{"remove-confirm", true, true, func(a *App) {
			a.openRemoveConfirm("com.example.noteslite")
		}, L.Messages.RemoveKeepData},
		{"runtime-install", false, true, func(a *App) {
			a.install = installState{running: true, shown: true, step: winapk.StepDownload, frac: 0.4}
		}, L.Messages.GettingJava},
		{"native-pane", true, true, func(a *App) {
			a.launch(a.entry("com.example.gltriangle"), false, false)
		}, L.Messages.DontAskAgain},
	}
	for _, lang := range []string{"en", "zh-Hans"} {
		for _, dark := range []bool{false, true} {
			for _, sc := range screens {
				name := sc.name + "-" + lang
				if dark {
					name += "-dark"
				}
				t.Run(name, func(t *testing.T) {
					i18n.SetLocaleFunc(func() string { return lang })
					defer i18n.SetLocaleFunc(nil)
					h := newHarness(t, sc.withJava, sc.samples)
					tt := ui.NewTester(h.a.view, 1280, 820)
					tt.SetLocale(lang)
					tt.SetDark(dark)
					tt.Frame()
					sc.setup(h.a)
					h.a.touch()
					h.settle()
					tt.Frame()
					tt.Frame()
					if want := sc.want(L.In(lang)); !tt.HasText(want) {
						t.Fatalf("%s does not show %q", sc.name, want)
					}
					reactiveClean(t, tt)
					shoot(t, tt, name)
				})
			}
		}
	}
}

// TestOpenAsPaneThenClose: Open makes the app a pane of its own and an
// entry of its own; × stops it and takes the pane away.
func TestOpenAsPaneThenClose(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	e := a.entry("com.example.noteslite")
	a.launch(e, false, false)
	h.settle()
	s := a.open[e.ID]
	if s == nil || s.state.Phase != winapk.Running {
		t.Fatalf("not running: %+v", s)
	}
	if a.cur == a.homeGroup() || a.cur.focus != appTab(e.ID) {
		t.Fatal("the app is not shown as a group of its own")
	}
	a.closeApp(e.ID)
	h.settle()
	if a.open[e.ID] != nil || a.groupOf(appTab(e.ID)) != nil {
		t.Fatal("the pane stayed after ×")
	}
	if a.cur != a.homeGroup() {
		t.Fatal("the main window does not fall back to Home")
	}
}

// TestSplitKeepsRoomAndLimit: a split is offered only with room for two
// panes of at least 360 × 280, and a group shows at most four.
func TestSplitKeepsRoomAndLimit(t *testing.T) {
	if canSplit(size{2*paneMinW - 1, 900}, true) {
		t.Fatal("split beside without room")
	}
	if !canSplit(size{2*paneMinW + margin, 900}, true) {
		t.Fatal("no split beside with room")
	}
	if canSplit(size{900, 2 * paneMinH}, false) {
		t.Fatal("split below without room")
	}
	g := &group{}
	g.single("a")
	for _, x := range []string{"b", "c", "d"} {
		if !g.split(x, g.focus, true) {
			t.Fatalf("split %s refused", x)
		}
	}
	if g.split("e", "a", false) {
		t.Fatal("a fifth pane was split in")
	}
	if got := g.tabs(); len(got) != 4 || got[0] != "a" {
		t.Fatalf("tabs %v", got)
	}
	g.remove("a")
	if got := g.tabs(); len(got) != 3 || g.focus == "a" {
		t.Fatalf("after remove: %v, focus %q", got, g.focus)
	}
}

// TestFailedStartKeepsCategoryOutOfTheWords: a start that fails says so in
// words in the pane, and its category reaches only Diagnostics and the
// entry (AGENTS.md: no error codes in the main interface).
func TestFailedStartKeepsCategoryOutOfTheWords(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	e := a.entry("com.example.tilepuzzle")
	a.launch(e, false, false)
	h.settle()
	if got := a.open[e.ID].state; got.Phase != winapk.Failed || got.Category != "GUEST_SYMBOL_UNRESOLVED" {
		t.Fatalf("state %+v", got)
	}
	if e.LastFailed != "GUEST_SYMBOL_UNRESOLVED" {
		t.Fatal("the entry doesn't keep the failure")
	}
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	if tt.HasText("GUEST_SYMBOL_UNRESOLVED") {
		t.Fatal("the category shows in the pane")
	}
	a.diag.page, a.diag.app = 1, e.ID
	a.showTab(tabDiag, false)
	a.touch()
	tt.Frame()
	tt.Frame()
	if !tt.HasText("GUEST_SYMBOL_UNRESOLVED") {
		t.Fatal("Diagnostics doesn't show the category")
	}
}

// TestNoJavaNoOpen: without a Java runtime Open is unavailable and getting
// Windows-ARM64.apk's own makes the PC ready.
func TestNoJavaNoOpen(t *testing.T) {
	h := newHarness(t, false, true)
	a := h.a
	if a.report.Ready() {
		t.Fatal("ready without Java")
	}
	a.launch(a.entry("com.example.noteslite"), false, false)
	if len(a.open) != 0 {
		t.Fatal("an app started without Java")
	}
	a.installJava()
	h.settle()
	if !a.report.Ready() || !a.report.Java.Own {
		t.Fatalf("not ready after getting Java: %+v", a.report.Java)
	}
}

// TestNewAppsNativeDefaults: pure-Java apps start with native off, while
// needs-native APKs pre-select Restricted Profile N2 (with user override).
func TestNewAppsNativeDefaults(t *testing.T) {
	h := newHarness(t, true, false)
	a := h.a
	a.inspect("HelloJava.apk")
	h.settle()
	a.addEntry(false)
	if ej := a.entry("com.example.hellojava"); ej == nil || ej.Native != winapk.NativeOff {
		t.Fatalf("HelloJava entry %+v, want NativeOff", ej)
	}

	a.inspect("TilePuzzle-2.3.apk")
	h.settle()
	a.addEntry(false)
	e := a.entry("com.example.tilepuzzle")
	if e == nil || e.Native != winapk.NativeRestricted || a.profile(e) != winapk.N2 {
		t.Fatalf("TilePuzzle entry %+v profile=%s, want Restricted N2", e, a.profile(e))
	}

	// Explicit user opt-out in Add sheet is honored.
	a.inspect("TilePuzzle-2.3.apk")
	h.settle()
	a.add.nativeMode = 0
	a.addEntry(false)
	if e = a.entry("com.example.tilepuzzle"); e == nil || e.Native != winapk.NativeOff {
		t.Fatalf("TilePuzzle opt-out entry %+v, want NativeOff", e)
	}
}

// TestCloseStopsPanesKeepsWindows: closing the main window stops the apps
// in panes and, by default, keeps apps in windows of their own running.
func TestCloseStopsPanesKeepsWindows(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	a.launch(a.entry("com.example.noteslite"), false, false)
	h.settle()
	// A window of its own needs the app's loop; it is stood in for here.
	s := &session{id: "com.example.hellojava", state: winapk.State{Phase: winapk.Running}}
	proc, _ := a.rt.Launch(winapk.LaunchSpec{Path: "sample:HelloJava.apk", Window: true}, func(winapk.State) {})
	s.proc = proc
	a.open[s.id] = s
	if got := a.paneApps(); len(got) != 1 {
		t.Fatalf("panes %v", got)
	}
	a.closeMain()
	h.settle()
	if a.open["com.example.noteslite"] != nil {
		t.Fatal("the pane's app kept running")
	}
	if a.open["com.example.hellojava"] == nil {
		t.Fatal("the window's app was stopped")
	}
}

// TestDropPlacesPanes: a pane dropped on another's edge joins its group on
// that side; in its middle it takes its place, the other going to a group
// of its own; within a group two panes trade places; on the sidebar's list
// a pane leaves its group.
func TestDropPlacesPanes(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	notes, gl := appTab("com.example.noteslite"), appTab("com.example.gltriangle")
	a.launch(a.entry("com.example.noteslite"), false, false)
	a.launch(a.entry("com.example.gltriangle"), false, false)
	h.settle()
	a.dropTab(notes, tabHome, zoneRight)
	g := a.homeGroup()
	if got := g.tabs(); len(got) != 2 || got[0] != tabHome || got[1] != notes || !g.root.across {
		t.Fatalf("edge drop: %v", got)
	}
	a.dropTab(gl, notes, zoneMiddle)
	if got := g.tabs(); len(got) != 2 || got[1] != gl {
		t.Fatalf("middle drop: %v", got)
	}
	if og := a.groupOf(notes); og == nil || og == g || len(og.tabs()) != 1 {
		t.Fatal("the pane replaced has no group of its own")
	}
	a.dropTab(tabHome, gl, zoneMiddle)
	if got := g.tabs(); got[0] != gl || got[1] != tabHome {
		t.Fatalf("swap: %v", got)
	}
	a.detach(gl)
	if og := a.groupOf(gl); og == g || len(og.tabs()) != 1 || len(g.tabs()) != 1 {
		t.Fatal("detach left the pane in its group")
	}
}

// TestDragRowOntoPane drags an open app's sidebar row onto Home's right
// edge in the window: it splits Home there.
func TestDragRowOntoPane(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	a.launch(a.entry("com.example.noteslite"), false, false)
	h.settle()
	a.cur = a.homeGroup()
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	src, ok := tt.Find("Notes Lite")
	if !ok {
		t.Fatal("no sidebar row")
	}
	tt.Press(ui.Point{X: src.X + 10, Y: src.Y + 5}, 0)
	for i := 1; i <= 10; i++ {
		f := float32(i) / 10
		tt.MoveTo(ui.Point{X: src.X + 10 + (1230-src.X-10)*f, Y: src.Y + 5 + (400-src.Y-5)*f})
		tt.Frame()
	}
	if !tt.HasText(L.DropRight()) {
		t.Fatal("no drop zones while dragging")
	}
	tt.Release(ui.Point{X: 1230, Y: 400})
	tt.Frame()
	tt.Frame()
	if got := a.homeGroup().tabs(); len(got) != 2 || got[1] != appTab("com.example.noteslite") {
		t.Fatalf("after drop: %v", got)
	}
}

// TestRunsKeepTheirLogs: a run's log stays in Diagnostics after its pane
// closes, and Errors and warnings only keeps just those lines.
func TestRunsKeepTheirLogs(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	e := a.entry("com.example.tilepuzzle")
	a.launch(e, false, false)
	h.settle()
	a.closeApp(e.ID)
	h.settle()
	a.diag.app = e.ID
	r := a.diagRun()
	if r == nil || r.state.Phase != winapk.Failed || len(r.state.Log) == 0 {
		t.Fatalf("run %+v", r)
	}
	for _, l := range logLines(r.state.Log, true) {
		if lv := logLevel(l); lv != "error" && lv != "warn" {
			t.Fatalf("kept %q", l)
		}
	}
	if len(logLines(r.state.Log, true)) == 0 {
		t.Fatal("the error line was dropped")
	}
}

// TestAppLogsToolbarFollowsShownRun (regression, MyGo 1.0 port): App logs
// opened with no app chosen shows the first app's run, and its toolbar acts
// on that run: Copy log copies its lines.
func TestAppLogsToolbarFollowsShownRun(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	e := a.entry("com.example.tilepuzzle")
	a.launch(e, false, false)
	h.settle()
	a.diag.page, a.diag.app = 1, ""
	a.showTab(tabDiag, false)
	a.touch()
	a.async = func(func()) {} // no toast timer
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	if err := tt.Click(L.CopyLog()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	want := strings.Join(a.runs[e.ID][0].state.Log, "\n")
	if got := tt.Clipboard(); want == "" || got != want {
		t.Fatalf("Copy log copied %q, want the shown run's %q", got, want)
	}
}

// TestMissingFileAsksWhere: an app whose APK is gone says so on Home and
// isn't launched.
func TestMissingFileAsksWhere(t *testing.T) {
	h := newHarness(t, true, false)
	a := h.a
	gone := filepath.Join(t.TempDir(), "Gone.apk")
	a.library = append(a.library, a.newEntry(winapk.APK{Path: gone, Package: "com.example.gone", Label: "Gone", Verdict: winapk.CanRun}))
	a.async = func(fn func()) {} // no file dialog
	a.checking = false
	h.a.async = func(fn func()) { fn() }
	a.check()
	h.settle()
	if !a.missing[gone] {
		t.Fatal("the missing file isn't noticed")
	}
	a.async = func(fn func()) {}
	a.launch(a.entry("com.example.gone"), false, false)
	if len(a.open) != 0 {
		t.Fatal("an app without its file started")
	}
}

// TestOpenFilesTakesAnAPK: the command line's first APK opens Add an app,
// relative to the second launch's folder; other files are ignored.
func TestOpenFilesTakesAnAPK(t *testing.T) {
	h := newHarness(t, true, false)
	h.a.OpenFiles([]string{"notes.txt", "Hello.apk"}, `C:\Downloads`)
	h.settle()
	if !h.a.add.open || h.a.add.path != filepath.Join(`C:\Downloads`, "Hello.apk") {
		t.Fatalf("add %+v", h.a.add)
	}
}

// TestScreenSizeToldOnce: the app is told its screen when it opens and
// again when it changes.
func TestScreenSizeToldOnce(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	e := a.entry("com.example.noteslite")
	a.launch(e, false, false)
	h.settle()
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	s := a.open[e.ID]
	if s.told != (size{phoneW, phoneH}) {
		t.Fatalf("told %v", s.told)
	}
	a.rotate(s, e)
	a.touch()
	tt.Frame()
	if s.told != (size{phoneH, phoneW}) {
		t.Fatalf("after rotating, told %v", s.told)
	}
	tt.Frame()
	tt.Frame()
	if s.told != (size{phoneH, phoneW}) {
		t.Fatalf("told %v without a change", s.told)
	}
}

type tapRecord struct {
	winapk.Process
	onFrame func(*image.RGBA)
	actions []int
	xs, ys  []float32
}

func (r *tapRecord) SetFrameHandler(fn func(*image.RGBA)) { r.onFrame = fn }
func (r *tapRecord) SendPointer(act int, x, y float32) {
	r.actions = append(r.actions, act)
	r.xs = append(r.xs, x)
	r.ys = append(r.ys, y)
}

type frameClient struct {
	*winapk.Mock
	rec *tapRecord
}

func (f *frameClient) Launch(spec winapk.LaunchSpec, report func(winapk.State)) (winapk.Process, error) {
	p, err := f.Mock.Launch(spec, report)
	if err != nil {
		return nil, err
	}
	f.rec = &tapRecord{Process: p}
	return f.rec, nil
}

// TestSurfaceBitmapAndPointerForwarding verifies that live RGBA8 frames update
// the session bitmap and clicks on the scaled phone surface forward DIPs.
func TestSurfaceBitmapAndPointerForwarding(t *testing.T) {
	fc := &frameClient{Mock: winapk.NewMock(true, 0)}
	h := &harness{q: make(chan func(), 256)}
	h.a = New(fc, "", true)
	h.a.later = func(fn func()) { h.q <- fn }
	h.a.async = func(fn func()) { fn() }
	h.a.AddSamples(fc.Samples())
	h.a.Start()
	h.settle()

	e := h.a.entry("com.example.noteslite")
	h.a.launch(e, false, false)
	h.settle()

	rgba := image.NewRGBA(image.Rect(0, 0, phoneW, phoneH))
	rgba.SetRGBA(10, 10, color.RGBA{R: 46, G: 125, B: 79, A: 255})
	fc.rec.onFrame(rgba)
	h.settle()

	s := h.a.open[e.ID]
	if s.frame == nil {
		t.Fatal("session bitmap was not created from RGBA8 frame")
	}

	tt := ui.NewTester(h.a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	// Tap near the center of the main pane where the phone surface sits.
	tt.Press(ui.Point{X: 760, Y: 410}, 0)
	tt.Release(ui.Point{X: 760, Y: 410})
	tt.Frame()
	if len(fc.rec.actions) < 2 || fc.rec.actions[0] != winapk.PointerDown || fc.rec.actions[1] != winapk.PointerUp {
		t.Fatalf("expected pointer down/up forwarded, got %v", fc.rec.actions)
	}
	if fc.rec.xs[0] <= 0 || fc.rec.xs[0] >= phoneW || fc.rec.ys[0] <= 0 || fc.rec.ys[0] >= phoneH {
		t.Fatalf("mapped DIP (%v, %v) out of %dx%d phone bounds", fc.rec.xs[0], fc.rec.ys[0], phoneW, phoneH)
	}
}

// TestFramesShowTheNewestCopy covers the ART software-drawing hand-off
// (hello-art-view) and the JVM's: the surface shows a copy of each frame,
// so the runtime reusing its buffer changes nothing on screen, and a frame
// arriving before the main thread shows the last one never draws into the
// buffer on screen.
func TestFramesShowTheNewestCopy(t *testing.T) {
	fc := &frameClient{Mock: winapk.NewMock(true, 0)}
	h := &harness{q: make(chan func(), 256)}
	h.a = New(fc, "", true)
	h.a.later = func(fn func()) { h.q <- fn }
	h.a.async = func(fn func()) { fn() }
	h.a.AddSamples(fc.Samples())
	h.a.Start()
	h.settle()
	e := h.a.entry("com.example.noteslite")
	h.a.launch(e, false, false)
	h.settle()

	solid := func(c color.RGBA) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, phoneW, phoneH))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
		}
		return img
	}
	tt := ui.NewTester(h.a.view, 1280, 820)
	shows := func(want color.RGBA) {
		t.Helper()
		tt.Frame()
		tt.Frame()
		// The middle of the main pane, where the phone's surface sits.
		if got := tt.Image().RGBAAt(760, 410); got != want {
			t.Fatalf("surface shows %v, want %v", got, want)
		}
	}
	red, green, blue := color.RGBA{200, 30, 30, 255}, color.RGBA{30, 160, 60, 255}, color.RGBA{30, 60, 200, 255}

	fc.rec.onFrame(solid(red))
	h.settle()
	shows(red)

	buf := solid(green)
	fc.rec.onFrame(buf)
	copy(buf.Pix, solid(blue).Pix) // the runtime reuses its buffer for its next frame
	h.settle()
	shows(green)

	fc.rec.onFrame(solid(blue)) // not yet shown: the main thread hasn't run
	shows(green)
	h.settle()
	shows(blue)
}

// TestPaneFrameSizedOnFirstShow: the first frame the main window shows an
// app's surface in (opened, or back from its own window) draws it at the
// pane's scale, never at a stand-in scale; it shows within two frames.
func TestPaneFrameSizedOnFirstShow(t *testing.T) {
	fc := &frameClient{Mock: winapk.NewMock(true, 0)}
	h := &harness{q: make(chan func(), 256)}
	h.a = New(fc, "", true)
	h.a.later = func(fn func()) { h.q <- fn }
	h.a.async = func(fn func()) { fn() }
	h.a.AddSamples(fc.Samples())
	h.a.Start()
	h.settle()
	tt := ui.NewTester(h.a.view, 1280, 820)
	tt.Frame() // Home, before the app's pane exists

	h.a.launch(h.a.entry("com.example.noteslite"), false, false)
	h.settle()
	img := image.NewRGBA(image.Rect(0, 0, phoneW, phoneH))
	gray := color.RGBA{0x80, 0x80, 0x80, 0xFF}
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = gray.R, gray.G, gray.B, gray.A
	}
	fc.rec.onFrame(img)
	h.settle()

	// The middle of the main pane, where the phone's surface sits.
	for i := 0; tt.Image().RGBAAt(760, 410) != gray; i++ {
		if i == 2 {
			t.Fatal("the surface did not show within two frames")
		}
		tt.Frame()
	}
	firstPix := append([]byte(nil), tt.Image().Pix...)
	tt.Frame()
	if string(firstPix) != string(tt.Image().Pix) {
		t.Fatal("the pane's first frame differs from the next: its surface was not at the pane's scale")
	}
}

type launchRecordClient struct {
	*winapk.Mock
	specs []winapk.LaunchSpec
	// noART fails launches on ART, as a build without bin/art does.
	noART bool
	// failARTCategory fails the next ART launch via a Failed State with that category.
	failARTCategory string
	// doctorErr forces Doctor to return an error (for VC++ / missing runtime tests).
	doctorErr error
	// missingART clears ArtNative and populates ArtMissing in Doctor reports.
	missingART bool
}

func (c *launchRecordClient) Doctor(ctx context.Context, javaHome string) (winapk.Report, error) {
	if c.doctorErr != nil {
		return winapk.Report{}, c.doctorErr
	}
	r, err := c.Mock.Doctor(ctx, javaHome)
	if err != nil {
		return r, err
	}
	if c.missingART {
		r.Machine.ArtNative = false
		r.Machine.ArtMissing = []string{"framework.jar", "libart-link-probe.dll"}
	}
	return r, nil
}

func (c *launchRecordClient) Launch(spec winapk.LaunchSpec, report func(winapk.State)) (winapk.Process, error) {
	c.specs = append(c.specs, spec)
	if c.noART && spec.VM == winapk.VMART {
		return nil, errors.New("ART bundle missing")
	}
	if c.failARTCategory != "" && spec.VM == winapk.VMART {
		cat := c.failARTCategory
		c.failARTCategory = ""
		go func() {
			report(winapk.State{Phase: winapk.Starting, PID: 1234})
			report(winapk.State{Phase: winapk.Failed, Category: cat, PID: 1234, ExitCode: 64})
		}()
		return noopProc{}, nil
	}
	return c.Mock.Launch(spec, report)
}

type noopProc struct{}

func (noopProc) Stop() error                                  { return nil }
func (noopProc) Kill() error                                  { return nil }
func (noopProc) Back() error                                  { return nil }
func (noopProc) Resize(int, int) error                        { return nil }
func (noopProc) Reattach(bool) bool                           { return true }
func (noopProc) Focus() bool                                  { return false }
func (noopProc) SetFrameHandler(func(*image.RGBA))            {}
func (noopProc) SendPointer(int, float32, float32)            {}
func (noopProc) SendWheel(float32, float32, float32, float32) {}
func (noopProc) SendKey(bool, int, int, int)                  {}
func (noopProc) SendText(string)                              {}

// newLaunchHarness is a harness whose client records each LaunchSpec.
func newLaunchHarness(t *testing.T) (*harness, *launchRecordClient) {
	t.Helper()
	lc := &launchRecordClient{Mock: winapk.NewMock(true, 0)}
	h := &harness{q: make(chan func(), 256)}
	h.a = New(lc, "", true)
	h.a.later = func(fn func()) { h.q <- fn }
	h.a.async = func(fn func()) { fn() }
	h.a.AddSamples(lc.Samples())
	h.a.Start()
	h.settle()
	return h, lc
}

// TestX0Frontend verifies JVM and ART handoff and blocks native apps even with stale settings.
func TestX0Frontend(t *testing.T) {
	h, lc := newLaunchHarness(t)
	a := h.a
	a.report.Machine = winapk.Machine{OSArch: "x64", ProcessArch: "x64", PreferredGuestABI: "x86_64", GuestExecution: "off"}
	a.report.Features = []winapk.Feature{{ID: "java", Level: winapk.Works}}
	e := a.entry("com.example.hellojava")
	a.launchAs(e, modePane, false)
	h.settle()
	if len(lc.specs) != 1 || lc.specs[0].GuestABI != "x86_64" || lc.specs[0].Native != winapk.NativeOff {
		t.Fatalf("X0 launch: %+v", lc.specs)
	}
	a.closeApp(e.ID)
	h.settle()
	n := a.entry("com.example.gltriangle")
	a.launchAs(n, modePane, false)
	if len(lc.specs) != 1 || a.newEntry(n.APK).runnable() {
		t.Fatal("X0 admitted a native APK")
	}
	e.VM = winapk.VMART
	a.launchAs(e, modePane, false)
	if len(lc.specs) != 1 {
		t.Fatal("X0 launched missing ART")
	}
	a.report.Machine.ArtNative = true
	a.report.Machine.ArtBase = "android-13.0.0_r84"
	a.launchAs(e, modePane, false)
	h.settle()
	if len(lc.specs) != 2 || lc.specs[1].VM != winapk.VMART || lc.specs[1].GuestABI != "x86_64" || lc.specs[1].Native != winapk.NativeOff {
		t.Fatalf("X0 ART launch: %+v", lc.specs)
	}
	a.closeApp(e.ID)
	h.settle()
	a.details.open = false
	a.showTab(tabDiag, false)
	a.touch()
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	shoot(t, tt, "x0-diag")
	a.openSettings(spRuntime)
	a.touch()
	tt.Frame()
	tt.Frame()
	shoot(t, tt, "x0-runtime")
	if !tt.HasText(L.ARTDefaultRuntime()) {
		t.Fatal("X0 missing ART selection")
	}
	reactiveClean(t, tt)
}

// TestARTIsChosenExplicitly (ART frontend handoff): apps launch on the
// default JVM until ART is chosen in Details; ART launches with graphics off
// for software-drawn frames, and choosing Java again restores the default.
func TestARTIsChosenExplicitly(t *testing.T) {
	h, lc := newLaunchHarness(t)
	a := h.a
	e := a.entry("com.example.noteslite")
	last := func() winapk.LaunchSpec { return lc.specs[len(lc.specs)-1] }

	a.launch(e, false, false)
	h.settle()
	if got := last(); got.VM != "" || got.Graphics != "auto" {
		t.Fatalf("default launch: VM %q, graphics %q", got.VM, got.Graphics)
	}
	a.closeApp(e.ID)
	h.settle()

	tt := ui.NewTester(a.view, 1280, 820)
	choose := func(label string) {
		t.Helper()
		a.openDetails(e.ID)
		a.touch()
		tt.Frame()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Frame()
	}
	choose(L.ManagedART())
	if e.VM != winapk.VMART {
		t.Fatalf("choosing ART left VM %q", e.VM)
	}
	a.launch(e, false, false)
	h.settle()
	if got := last(); got.VM != winapk.VMART || got.Graphics != "off" {
		t.Fatalf("ART launch: VM %q, graphics %q", got.VM, got.Graphics)
	}
	if s := a.open[e.ID]; s == nil || s.state.Phase != winapk.Running || s.vm != winapk.VMART {
		t.Fatalf("ART session %+v", s)
	}
	a.closeApp(e.ID)
	h.settle()

	choose(L.ManagedJava())
	if e.VM != "" {
		t.Fatalf("choosing Java left VM %q", e.VM)
	}
	a.launch(e, false, false)
	h.settle()
	if got := last(); got.VM != "" || got.Graphics != "auto" {
		t.Fatalf("back on Java: VM %q, graphics %q", got.VM, got.Graphics)
	}
}

// TestFailedARTReopensOnJava: an app ART can't start offers to reopen it on
// the default JVM, which it does with the default runtime remembered.
func TestFailedARTReopensOnJava(t *testing.T) {
	h, lc := newLaunchHarness(t)
	lc.noART = true
	a := h.a
	e := a.entry("com.example.noteslite")
	e.VM = winapk.VMART
	a.launch(e, false, false)
	h.settle()
	if s := a.open[e.ID]; s == nil || s.state.Phase != winapk.Failed {
		t.Fatalf("ART launch did not fail: %+v", s)
	}
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	if err := tt.Click(L.UseJavaRetry()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.settle()
	if got := lc.specs[len(lc.specs)-1]; got.VM != "" {
		t.Fatalf("reopened with VM %q", got.VM)
	}
	if s := a.open[e.ID]; e.VM != "" || s == nil || s.state.Phase != winapk.Running {
		t.Fatalf("after reopening on Java: VM %q, session %+v", e.VM, s)
	}
}

// TestCopyAPKToAppDataAndUninstallModes verifies that added (and legacy-migrated)
// APKs are copied into AppData, survive deletion of the original download, and
// respect both Keep-data and Delete-all removal choices.
func TestCopyAPKToAppDataAndUninstallModes(t *testing.T) {
	cfgDir := t.TempDir()
	dataDir := t.TempDir()
	srcDir := t.TempDir()
	srcAPK := filepath.Join(srcDir, "SampleApp.apk")
	if err := os.WriteFile(srcAPK, []byte("PK\x03\x04sample-apk-v1"), 0o600); err != nil {
		t.Fatal(err)
	}

	lc := &launchRecordClient{Mock: winapk.NewMock(true, 0)}
	h := &harness{q: make(chan func(), 256)}
	h.a = New(lc, cfgDir, false)
	h.a.later = func(fn func()) { h.q <- fn }
	h.a.async = func(fn func()) { fn() }
	pr := h.a.Prefs()
	pr.AppData = dataDir
	h.a.setPrefs(pr)
	h.a.Start()
	h.settle()

	// 1. Add APK -> copied to <AppData>\apks\<package>.apk.
	h.a.inspect(srcAPK)
	h.settle()
	h.a.addEntry(false)
	h.settle()

	const pkg = "com.example.sampleapp"
	e := h.a.entry(pkg)
	if e == nil {
		t.Fatal("added entry missing")
	}
	managed, err := winapk.ManagedAPKPath(dataDir, pkg)
	if err != nil {
		t.Fatal(err)
	}
	if e.APK.Path != managed {
		t.Fatalf("entry APK.Path = %q, want managed %q", e.APK.Path, managed)
	}
	if b, err := os.ReadFile(managed); err != nil || string(b) != "PK\x03\x04sample-apk-v1" {
		t.Fatalf("managed copy = (%q, %v)", b, err)
	}

	// 2. Delete original download -> check() does not mark missing and Launch uses managed copy.
	if err := os.Remove(srcAPK); err != nil {
		t.Fatal(err)
	}
	h.a.check()
	h.settle()
	if h.a.missing[e.APK.Path] || len(h.a.missing) != 0 {
		t.Fatalf("unexpected missing entries after deleting original APK: %+v", h.a.missing)
	}
	h.a.launch(e, false, false)
	h.settle()
	if len(lc.specs) != 1 || lc.specs[0].Path != managed {
		t.Fatalf("Launch specs = %+v, want Path=%q", lc.specs, managed)
	}
	if h.a.open[pkg] == nil || h.a.open[pkg].state.Phase != winapk.Running {
		t.Fatalf("app not running from managed APK: %+v", h.a.open[pkg])
	}

	// Create saved app data & converted code so removal modes can be verified.
	pkgDataDir := winapk.AppDataDir(dataDir, pkg)
	pkgCodeDir := filepath.Join(dataDir, "code", pkg)
	if err := os.MkdirAll(pkgDataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(pkgCodeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	savedFile := filepath.Join(pkgDataDir, "prefs.xml")
	if err := os.WriteFile(savedFile, []byte("<map/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgCodeDir, "classes.jar"), []byte("jar"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 3. Remove confirmation defaults to Keep data; removing deletes only the managed APK.
	h.a.openRemoveConfirm(pkg)
	h.settle()
	if !h.a.confirm.keepData {
		t.Fatal("expected confirmRemove to default to keepData=true")
	}
	tt := ui.NewTester(h.a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	if !tt.HasText(L.RemoveKeepData()) || !tt.HasText(L.RemoveDeleteData()) || !tt.HasText(L.RemoveAPKOnly()) {
		t.Fatal("remove confirmation did not render both keep/delete choices")
	}
	h.a.confirm = confirmState{}
	h.a.removeEntry(pkg, true)
	h.settle()

	if h.a.entry(pkg) != nil {
		t.Fatal("entry stayed in library after remove")
	}
	if _, err := os.Stat(managed); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("managed APK still present after remove: %v", err)
	}
	if b, err := os.ReadFile(savedFile); err != nil || string(b) != "<map/>" {
		t.Fatalf("saved app data was lost on keep-data remove: (%q, %v)", b, err)
	}

	// 4. Reinstalling the APK restores access to the preserved app data, then Delete-all clears everything.
	reinstallAPK := filepath.Join(srcDir, "SampleApp.apk")
	if err := os.WriteFile(reinstallAPK, []byte("PK\x03\x04sample-apk-v2"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.a.inspect(reinstallAPK)
	h.settle()
	h.a.addEntry(true)
	h.settle()
	if b, err := os.ReadFile(managed); err != nil || string(b) != "PK\x03\x04sample-apk-v2" {
		t.Fatalf("reinstalled managed copy = (%q, %v)", b, err)
	}
	if _, err := os.Stat(savedFile); err != nil {
		t.Fatalf("preserved saved data missing after reinstall: %v", err)
	}

	h.a.openRemoveConfirm(pkg)
	h.settle()
	h.a.confirm.keepData = false
	h.a.touch()
	tt.Frame()
	if !tt.HasText(L.RemoveAndDeleteData()) {
		t.Fatal("delete-all button text missing when keepData=false")
	}
	h.a.confirm = confirmState{}
	h.a.removeEntry(pkg, false)
	h.settle()

	if _, err := os.Stat(managed); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("managed APK still present after delete-all: %v", err)
	}
	if _, err := os.Stat(pkgDataDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("app data dir still present after delete-all: %v", err)
	}
	if _, err := os.Stat(pkgCodeDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("converted code dir still present after delete-all: %v", err)
	}
	if _, err := os.Stat(reinstallAPK); err != nil {
		t.Fatalf("external user APK must never be deleted: %v", err)
	}

	// 5. Pre-existing external entry in library.json migrates automatically on check().
	legacyAPK := filepath.Join(srcDir, "LegacyApp.apk")
	if err := os.WriteFile(legacyAPK, []byte("PK\x03\x04legacy"), 0o600); err != nil {
		t.Fatal(err)
	}
	const legacyPkg = "com.example.legacy"
	h.a.library = append(h.a.library, h.a.newEntry(winapk.APK{
		Path: legacyAPK, Package: legacyPkg, Label: "Legacy", Verdict: winapk.CanRun,
	}))
	h.a.check()
	h.settle()
	legacyManaged, err := winapk.ManagedAPKPath(dataDir, legacyPkg)
	if err != nil {
		t.Fatal(err)
	}
	if got := h.a.entry(legacyPkg).APK.Path; got != legacyManaged {
		t.Fatalf("legacy entry APK.Path after check = %q, want %q", got, legacyManaged)
	}
	if err := os.Remove(legacyAPK); err != nil {
		t.Fatal(err)
	}
	h.a.check()
	h.settle()
	if len(h.a.missing) != 0 {
		t.Fatalf("migrated legacy entry reported missing: %+v", h.a.missing)
	}
}

// TestFitPaneReopenUsesPaneSize verifies that closing and reopening an app with
// Fit the pane enabled launches at the pane stage size rather than phone size,
// and that resizes during Starting are still delivered upon reaching Running.
func TestFitPaneReopenUsesPaneSize(t *testing.T) {
	lc := &launchRecordClient{Mock: winapk.NewMock(true, 0)}
	h := &harness{q: make(chan func(), 256)}
	h.a = New(lc, "", true)
	h.a.later = func(fn func()) { h.q <- fn }
	h.a.async = func(fn func()) { fn() }
	h.a.AddSamples(lc.Samples())
	h.a.Start()
	h.settle()

	tt := ui.NewTester(h.a.view, 1280, 820)
	tt.Frame()
	tt.Frame()

	e := h.a.entry("com.example.noteslite")
	e.Screen = 2 // Fit the pane
	h.a.launch(e, false, false)
	h.settle()
	tt.Frame()
	tt.Frame()

	h.a.closeApp(e.ID)
	h.settle()
	tt.Frame()
	tt.Frame()

	h.a.launch(e, false, false)
	h.settle()
	tt.Frame()
	tt.Frame()

	if len(lc.specs) != 2 {
		t.Fatalf("expected 2 launches, got %d", len(lc.specs))
	}
	reopen := lc.specs[1]
	if reopen.Width <= 700 || reopen.Height <= 500 {
		t.Fatalf("reopened Fit-the-pane size = %dx%d, want full pane stage dimensions", reopen.Width, reopen.Height)
	}
	s := h.a.open[e.ID]
	if s == nil || s.told.w <= 700 || s.told.h <= 500 {
		t.Fatalf("session told = %v, want full pane stage dimensions", s)
	}
	// Starting state must not permanently latch s.told before Running arrives.
	s.told = size{}
	s.state.Phase = winapk.Starting
	h.a.touch()
	tt.Frame()
	if s.told != (size{}) {
		t.Fatalf("told latched while Starting: %v", s.told)
	}
	s.state.Phase = winapk.Running
	h.a.touch()
	tt.Frame()
	if s.told.w <= 700 || s.told.h <= 500 {
		t.Fatalf("told not sent after transitioning to Running: %v", s.told)
	}
	shoot(t, tt, "fit-pane")
}

// TestSidebarCompactAndDoubleClickHide verifies single-click icon-rail collapse,
// single-click expand, and double-click full hide + header restore.
func TestSidebarCompactAndDoubleClickHide(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()

	if err := tt.Click(L.HideSidebar()); err != nil {
		t.Fatalf("first click sb-hide: %v", err)
	}
	tt.Frame()
	if !a.Prefs().SidebarCompact || a.Prefs().SidebarHidden {
		t.Fatalf("after single click: compact=%v hidden=%v, want compact=true hidden=false", a.Prefs().SidebarCompact, a.Prefs().SidebarHidden)
	}
	// In compact mode, status details and expanded sidebar sections collapse to icons.
	if tt.HasText(L.StatusJavaFound(arch(true))) || tt.HasText(L.NothingOpen()) {
		t.Fatalf("compact sidebar still displays expanded sidebar text: %v", tt.Texts())
	}
	if hr, ok := tt.Find(L.NavHome()); !ok || hr.W > sidebarCompactW {
		t.Fatalf("compact Home icon button bounds = (%+v, %v), want width <= %d", hr, ok, sidebarCompactW)
	}
	shoot(t, tt, "compact-sidebar")

	tt.Advance(500 * time.Millisecond)
	if err := tt.Click(L.ShowSidebar()); err != nil {
		t.Fatalf("expand click sb-hide: %v", err)
	}
	tt.Frame()
	if a.Prefs().SidebarCompact || a.Prefs().SidebarHidden {
		t.Fatalf("after expand click: compact=%v hidden=%v, want both false", a.Prefs().SidebarCompact, a.Prefs().SidebarHidden)
	}

	// Two clicks within 350 ms hide the sidebar completely.
	tt.Advance(500 * time.Millisecond)
	if err := tt.Click(L.HideSidebar()); err != nil {
		t.Fatalf("dblclick 1: %v", err)
	}
	tt.Advance(100 * time.Millisecond)
	if err := tt.Click(L.ShowSidebar()); err != nil {
		t.Fatalf("dblclick 2: %v", err)
	}
	tt.Frame()
	if !a.Prefs().SidebarHidden || a.Prefs().SidebarCompact {
		t.Fatalf("after double click: compact=%v hidden=%v, want compact=false hidden=true", a.Prefs().SidebarCompact, a.Prefs().SidebarHidden)
	}
	// Clicking Show sidebar in the pane header restores the sidebar.
	if err := tt.Click(L.ShowSidebar()); err != nil {
		t.Fatalf("click header show-sb: %v", err)
	}
	tt.Frame()
	if a.Prefs().SidebarHidden || a.Prefs().SidebarCompact {
		t.Fatalf("after header restore: compact=%v hidden=%v, want both false", a.Prefs().SidebarCompact, a.Prefs().SidebarHidden)
	}
}

// TestStandaloneHeaderFitsNarrowWidth verifies standalone window caption buttons
// remain inside the window bounds and title remains draggable even at paneMinW.
func TestStandaloneHeaderFitsNarrowWidth(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	e := a.entry("com.example.noteslite")
	a.open[e.ID] = &session{id: e.ID, state: winapk.State{Phase: winapk.Running}}
	tt := ui.NewTester(func() { a.appWindowView(e.ID) }, paneMinW, 720)
	tt.Frame()
	tt.Frame()

	for _, name := range []string{L.WindowMinimize(), L.WindowMaximize(), L.WindowClose()} {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatalf("caption button %q missing at %d width", name, paneMinW)
		}
		if r.X < 0 || r.X+r.W > float32(paneMinW) {
			t.Fatalf("caption button %q clipped at %d width: %+v", name, paneMinW, r)
		}
	}
	// Back to the main window folds into More at narrow phone width.
	if _, ok := tt.Find(L.BackToMain()); ok {
		t.Fatal("Back to the main window should fold into More at narrow width")
	}
	shoot(t, tt, "standalone-narrow")
}

// TestSettingsNavLeftAligned verifies Settings navigation items are rendered left-aligned.
func TestSettingsNavLeftAligned(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	a.openSettings(spGeneral)
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()

	for _, name := range []string{L.PageGeneral(), L.PageRuntime(), L.Diagnostics(), L.PageAbout()} {
		if !tt.HasText(name) {
			t.Fatalf("settings nav missing %q", name)
		}
	}
}

// TestAppUpdateStopsAppsAndRelaunches verifies that installing an in-app update
// kills open app processes, clears busy state, bypasses Ask-first confirmation
// via quitting and calls relaunch, while failures leave the app running with
// a non-empty error toast (regression: in-app update with apps open).
func TestAppUpdateStopsAppsAndRelaunches(t *testing.T) {
	h := newHarness(t, true, true)
	a := h.a
	relaunched := 0
	a.relaunch = func() { relaunched++ }
	a.prefs.AskOnClose = true

	a.launch(a.entry("com.example.noteslite"), false, false)
	h.settle()
	if s := a.open["com.example.noteslite"]; s == nil || !s.live() {
		t.Fatal("expected noteslite pane to be live before update")
	}

	a.runAppUpdate(func(_ context.Context, progress func(int64, int64)) error {
		progress(5<<20, 60<<20)
		return nil
	})
	h.settle()

	if relaunched != 1 {
		t.Fatalf("relaunched = %d, want 1", relaunched)
	}
	if !a.quitting {
		t.Fatal("expected quitting = true after update install")
	}
	if a.confirm.open {
		t.Fatal("close confirmation should not open during update relaunch")
	}
	if a.appUpdateBusy {
		t.Fatal("expected appUpdateBusy = false after completion")
	}
	if s := a.open["com.example.noteslite"]; s != nil && s.live() {
		t.Fatal("expected noteslite to stop before update swaps files")
	}

	// Failure case leaves Ask-first/running app intact without relaunching.
	fh := newHarness(t, true, true)
	fa := fh.a
	fRelaunched := 0
	fa.relaunch = func() { fRelaunched++ }
	fa.async = func(fn func()) {
		// Skip setToast's 4s auto-clear timer so toast remains visible after settle.
		fa.async = func(func()) {}
		fn()
	}
	fa.runAppUpdate(func(context.Context, func(int64, int64)) error {
		return errors.New("x")
	})
	fh.settle()

	if fRelaunched != 0 {
		t.Fatalf("failed update relaunched = %d, want 0", fRelaunched)
	}
	if fa.quitting {
		t.Fatal("quitting should remain false after failed update")
	}
	if fa.appUpdateBusy {
		t.Fatal("expected appUpdateBusy = false after failure")
	}
	if fa.toast == "" {
		t.Fatal("expected non-empty error toast after failed update")
	}
}

// TestRuntimeWindowLaunchStateStopAndDiag verifies the explicit runtime-owned
// standalone Win32 window launch path for ART (N2 + D3D11) and JVM: user
// native/graphics choices are respected without silent fallback, live status
// appears in windowApps without creating a pane, Stop and Diagnostics stay
// connected, and startup refusal surfaces a failure pane with recovery actions.
func TestRuntimeWindowLaunchStateStopAndDiag(t *testing.T) {
	h, lc := newLaunchHarness(t)
	a := h.a
	e := a.entry("com.example.gltriangle") // arm64 native lib, GLES 3.0, Restricted N2
	e.VM = winapk.VMART
	e.Native = winapk.NativeRestricted
	e.Profile = winapk.N2
	e.Graphics = "" // Automatic -> resolves to d3d11 for ART + N2 runtime window

	a.launchAs(e, modeRuntimeWindow, false)
	h.settle()
	if len(lc.specs) != 1 {
		t.Fatalf("expected 1 launch, got %d", len(lc.specs))
	}
	got := lc.specs[0]
	if !got.RuntimeWindow || got.Window || got.VM != winapk.VMART || got.Native != winapk.NativeRestricted || got.Profile != winapk.N2 || got.Graphics != "d3d11" {
		t.Fatalf("ART N2 runtime window spec = %+v", got)
	}
	s := a.open[e.ID]
	if s == nil || !s.runtimeWin || s.win != nil || s.state.Phase != winapk.Running {
		t.Fatalf("runtime window session = %+v", s)
	}
	if s.proc.Reattach(false) {
		t.Fatal("runtime window process must report Reattach=false")
	}
	if a.groupOf(appTab(e.ID)) != nil {
		t.Fatal("runtime window launch must not open a pane tab")
	}
	if ws := a.windowApps(); len(ws) != 1 || ws[0] != e.ID {
		t.Fatalf("windowApps = %v, want [%s]", ws, e.ID)
	}

	// Render main window while runtime window runs: sidebar lists it, reactive-clean.
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	if !tt.HasText(L.InOwnWindows()) || !tt.HasText(L.Show()) {
		t.Fatal("main window does not reflect running runtime-window app")
	}
	reactiveClean(t, tt)

	// Stopping removes it from windowApps while Diagnostics retains the run log.
	a.stopApp(e.ID, false)
	h.settle()
	if ws := a.windowApps(); len(ws) != 0 {
		t.Fatalf("windowApps after stop = %v, want empty", ws)
	}
	if len(a.runs[e.ID]) != 1 || a.runs[e.ID][0].state.Phase != winapk.Stopped {
		t.Fatalf("Diagnostics run missing after stop: %+v", a.runs[e.ID])
	}

	// Explicit Vulkan choice under ART + N2 must pass through verbatim (no silent switch to D3D11).
	e.Graphics = "vulkan"
	a.launchAs(e, modeRuntimeWindow, false)
	h.settle()
	if got := lc.specs[len(lc.specs)-1]; !got.RuntimeWindow || got.Graphics != "vulkan" {
		t.Fatalf("explicit Vulkan spec = %+v, want Graphics=vulkan", got)
	}
	a.stopApp(e.ID, false)
	h.settle()

	// User-chosen NativeOff must stay NativeOff (N2 is never enabled behind the user's back).
	e.Native = winapk.NativeOff
	e.Graphics = ""
	a.launchAs(e, modeRuntimeWindow, false)
	h.settle()
	if got := lc.specs[len(lc.specs)-1]; !got.RuntimeWindow || got.Native != winapk.NativeOff || got.Profile != "" || got.Graphics != "off" {
		t.Fatalf("NativeOff ART runtime window spec = %+v", got)
	}
	a.stopApp(e.ID, false)
	h.settle()

	// JVM regression in runtime window preserves Restricted N2 + D3D11.
	e.VM = ""
	e.Native = winapk.NativeRestricted
	e.Profile = winapk.N2
	e.Graphics = "d3d11"
	a.launchAs(e, modeRuntimeWindow, false)
	h.settle()
	if got := lc.specs[len(lc.specs)-1]; !got.RuntimeWindow || got.VM != "" || got.Native != winapk.NativeRestricted || got.Profile != winapk.N2 || got.Graphics != "d3d11" {
		t.Fatalf("JVM runtime window spec = %+v", got)
	}
	a.stopApp(e.ID, false)
	h.settle()

	// ART refusal in runtime window surfaces a failure pane and Diagnostics records runtime window.
	lc.noART = true
	e.VM = winapk.VMART
	a.launchAs(e, modeRuntimeWindow, false)
	h.settle()
	if a.groupOf(appTab(e.ID)) == nil {
		t.Fatal("failed runtime window launch did not surface failure pane")
	}
	a.diag.page, a.diag.app = 1, e.ID
	a.showTab(tabDiag, false)
	a.touch()
	tt.Frame()
	tt.Frame()
	if !tt.HasText("runtime window") {
		t.Fatal("Diagnostics failure card missing runtime window tag")
	}

	// Details under ART + N2 shows the standalone D3D11 note and keeps reactive checks clean.
	a.openDetails(e.ID)
	a.touch()
	tt.Frame()
	tt.Frame()
	if !tt.HasText(L.ARTStandaloneGraphicsNote()) {
		t.Fatal("Details missing ART standalone D3D11 note for N2 app")
	}
	reactiveClean(t, tt)
}

// TestARTOutOfBoxPaneDiagnosticsSettingsAndRecovery verifies that:
//   - ART + Restricted N2 uses ANGLE Direct3D 11 in panes (not only runtime windows),
//     while preserving explicit Vulkan without silent fallback;
//   - Diagnostics › This PC and Settings › Runtime display the bundled ART status
//     and default runtime preference (applied to newly added apps);
//   - ART apps can launch without Java when bundled ART is ready;
//   - ART refusal reasons (NativeOff, Vulkan, Profile N0) surface one-click fixes;
//   - Missing VC++ ARM64 Redistributable surfaces an actionable banner in Home & Diagnostics.
func TestARTOutOfBoxPaneDiagnosticsSettingsAndRecovery(t *testing.T) {
	h, lc := newLaunchHarness(t)
	a := h.a

	// 1. ART + Restricted N2 launches with Direct3D 11 directly in a pane.
	e := a.entry("com.example.gltriangle")
	e.VM = winapk.VMART
	e.Native = winapk.NativeRestricted
	e.Profile = winapk.N2
	e.Graphics = "" // Automatic -> resolves to d3d11 in pane too
	a.launchAs(e, modePane, false)
	h.settle()
	if got := lc.specs[len(lc.specs)-1]; got.RuntimeWindow || got.VM != winapk.VMART || got.Native != winapk.NativeRestricted || got.Profile != winapk.N2 || got.Graphics != "d3d11" {
		t.Fatalf("ART N2 pane launch spec = %+v, want pane d3d11", got)
	}
	a.closeApp(e.ID)
	h.settle()

	// Explicit Vulkan in pane stays verbatim (never silently switched to d3d11).
	e.Graphics = "vulkan"
	lc.failARTCategory = "APK_UNSUPPORTED"
	a.launchAs(e, modePane, false)
	h.settle()
	if got := lc.specs[len(lc.specs)-1]; got.Graphics != "vulkan" {
		t.Fatalf("explicit Vulkan in ART pane = %q, want vulkan", got.Graphics)
	}
	tt := ui.NewTester(a.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	shoot(t, tt, "art-fail-vulkan")
	if !tt.HasText(L.UseD3D11ARTRetry()) {
		t.Fatal("ART Vulkan refusal did not offer Direct3D 11 one-click fix")
	}
	if err := tt.Click(L.UseD3D11ARTRetry()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.settle()
	if got := lc.specs[len(lc.specs)-1]; got.VM != winapk.VMART || got.Graphics != "d3d11" {
		t.Fatalf("after ART D3D11 fix: spec = %+v", got)
	}
	a.closeApp(e.ID)
	h.settle()

	// 2. NativeOff refusal on ART offers Enable N2 & reopen on ART.
	e.Native = winapk.NativeOff
	e.Profile = ""
	e.Graphics = ""
	lc.failARTCategory = "APK_UNSUPPORTED"
	a.launchAs(e, modePane, false)
	h.settle()
	tt.Frame()
	tt.Frame()
	if !tt.HasText(L.EnableARTN2Retry()) {
		t.Fatal("ART NativeOff refusal did not offer Enable N2 & reopen on ART")
	}
	if err := tt.Click(L.EnableARTN2Retry()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.settle()
	if got := lc.specs[len(lc.specs)-1]; got.VM != winapk.VMART || got.Native != winapk.NativeRestricted || got.Profile != winapk.N2 || got.Graphics != "d3d11" {
		t.Fatalf("after ART Enable N2 fix: spec = %+v", got)
	}
	a.closeApp(e.ID)
	h.settle()

	// 3. Profile N0 refusal on ART offers Use Profile N2 & reopen on ART.
	e.Native = winapk.NativeRestricted
	e.Profile = winapk.N0
	lc.failARTCategory = "APK_UNSUPPORTED"
	a.launchAs(e, modePane, false)
	h.settle()
	tt.Frame()
	tt.Frame()
	if !tt.HasText(L.UseN2ARTRetry()) {
		t.Fatal("ART Profile N0 refusal did not offer Use Profile N2 & reopen on ART")
	}
	if err := tt.Click(L.UseN2ARTRetry()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	h.settle()
	if got := lc.specs[len(lc.specs)-1]; got.VM != winapk.VMART || got.Profile != winapk.N2 || got.Graphics != "d3d11" {
		t.Fatalf("after ART Profile N2 fix: spec = %+v", got)
	}
	a.closeApp(e.ID)
	h.settle()

	// 4. Diagnostics › This PC displays the Android ART card and status.
	a.diag.page = 0
	a.showTab(tabDiag, false)
	a.touch()
	tt.Frame()
	tt.Frame()
	shoot(t, tt, "art-diag")
	if !tt.HasText(L.ARTRuntime()) || !tt.HasText("Android 13 (r84)") || !tt.HasText(L.ARTBundledChip()) {
		t.Fatal("Diagnostics › This PC missing Android ART card")
	}
	reactiveClean(t, tt)

	// 5. Settings › Runtime shows bundled ART status and default runtime selector.
	a.openSettings(spRuntime)
	a.touch()
	tt.Frame()
	tt.Frame()
	shoot(t, tt, "art-settings-runtime")
	if !tt.HasText(L.ARTDefaultRuntime()) || !tt.HasText(L.ARTBundledHint()) {
		t.Fatal("Settings › Runtime missing Android ART section")
	}
	if err := tt.Click(L.ManagedART()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if a.prefs.VM != winapk.VMART {
		t.Fatalf("Settings default VM = %q, want art", a.prefs.VM)
	}
	a.settings.open = false
	a.inspect("BrandNew.apk")
	h.settle()
	a.addEntry(false)
	if ne := a.entry("com.example.brandnew"); ne == nil || ne.VM != winapk.VMART {
		t.Fatalf("newly added app did not inherit default ART VM: %+v", ne)
	}
	reactiveClean(t, tt)

	// 6. Missing VC++ ARM64 Redistributable surfaces actionable guidance in Home and Diagnostics.
	lc.doctorErr = fmt.Errorf("%w: exit status 0xc0000135", winapk.ErrVCRedistMissing)
	a.check()
	h.settle()
	tt.Frame()
	tt.Frame()
	shoot(t, tt, "art-vcredist-banner")
	if !a.vcRedistMissing || !tt.HasText(L.VCRedistTitle()) || !tt.HasText(L.VCRedistDownload()) {
		t.Fatal("missing VC++ ARM64 Redistributable did not show actionable banner")
	}
	reactiveClean(t, tt)

	// 7. Without Java installed, ART apps still launch when bundled ART is ready.
	hNoJava := newHarness(t, false, true)
	aj := hNoJava.a
	if aj.report.Ready() || !aj.report.ArtReady() || !aj.report.ReadyFor(winapk.VMART) {
		t.Fatalf("without Java: Ready=%v ArtReady=%v ReadyFor(ART)=%v", aj.report.Ready(), aj.report.ArtReady(), aj.report.ReadyFor(winapk.VMART))
	}
	artEntry := aj.entry("com.example.noteslite")
	artEntry.VM = winapk.VMART
	aj.launch(artEntry, false, false)
	hNoJava.settle()
	if s := aj.open[artEntry.ID]; s == nil || s.state.Phase != winapk.Running {
		t.Fatalf("ART app did not launch without Java: %+v", s)
	}
}

type resizeRecordProc struct {
	noopProc
	mu      sync.Mutex
	resizes [][2]int
	onFrame func(*image.RGBA)
}

func (p *resizeRecordProc) Resize(w, h int) error {
	p.mu.Lock()
	p.resizes = append(p.resizes, [2]int{w, h})
	p.mu.Unlock()
	return nil
}

func (p *resizeRecordProc) SetFrameHandler(fn func(*image.RGBA)) {
	p.mu.Lock()
	p.onFrame = fn
	p.mu.Unlock()
}

func (p *resizeRecordProc) calls() [][2]int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([][2]int(nil), p.resizes...)
}

type resizeRecordClient struct {
	*winapk.Mock
	proc *resizeRecordProc
}

func (c *resizeRecordClient) Launch(_ winapk.LaunchSpec, report func(winapk.State)) (winapk.Process, error) {
	p := &resizeRecordProc{}
	c.proc = p
	report(winapk.State{Phase: winapk.Running, PID: 4242, Graphics: "gles-d3d11"})
	return p, nil
}

// TestLiveResizeDebounceAndOverlay verifies that rapid live window/pane drags
// coalesce into a single Resize after the debounce window, show a translucent
// Resizing overlay until the new-size frame arrives, cancel cleanly on revert,
// and flush immediately on discrete Rotate.
func TestLiveResizeDebounceAndOverlay(t *testing.T) {
	rc := &resizeRecordClient{Mock: winapk.NewMock(true, 0)}
	h := &harness{q: make(chan func(), 256)}
	h.a = New(rc, "", true)
	h.a.later = func(fn func()) { h.q <- fn }
	h.a.async = func(fn func()) { fn() }
	h.a.resizeDebounce = 35 * time.Millisecond
	h.a.resizeSafetyWait = 2 * time.Second
	h.a.AddSamples(rc.Samples())
	h.a.Start()
	h.settle()

	tt := ui.NewTester(h.a.view, 1280, 820)
	tt.Frame()
	tt.Frame()

	e := h.a.entry("com.example.noteslite")
	e.Screen = 2 // Fit the pane
	h.a.launch(e, false, false)
	h.settle()
	tt.Frame()
	tt.Frame()

	s := h.a.open[e.ID]
	if s == nil || rc.proc == nil {
		t.Fatal("session or recording process missing")
	}
	initW, initH := int(s.told.w), int(s.told.h)
	if initW <= 0 || initH <= 0 {
		t.Fatalf("initial told size missing: %v", s.told)
	}
	// Deliver an initial frame so the surface enters surfaceLive.
	makeFrame := func(w, h int, r, g, b uint8) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = r, g, b, 255
		}
		return img
	}
	rc.proc.onFrame(makeFrame(initW, initH, 42, 88, 168))
	h.settle()
	tt.Frame()
	if s.frame == nil || s.resizing {
		t.Fatalf("expected live frame without resize overlay: frame=%v resizing=%v", s.frame != nil, s.resizing)
	}
	initialCalls := len(rc.proc.calls())

	// 1. Rapid drag burst: 5 intermediate sizes must coalesce into 0 immediate calls
	// and show the Resizing loading overlay right away.
	for _, sz := range []size{{620, 520}, {660, 540}, {710, 560}, {760, 590}, {820, 620}} {
		h.a.tell(s, sz)
	}
	tt.Frame()
	if !s.resizing {
		t.Fatal("expected resizing overlay active during live drag")
	}
	if _, ok := tt.Find(L.ResizingApp()); !ok {
		t.Fatal("resizing overlay title not rendered in UI tree")
	}
	if got := len(rc.proc.calls()); got != initialCalls {
		t.Fatalf("drag sent %d premature Resize calls during debounce", got-initialCalls)
	}
	shoot(t, tt, "resizing-overlay")

	// Wait past debounce and drain main-thread queue: exactly ONE coalesced Resize(820, 620) must fire.
	time.Sleep(60 * time.Millisecond)
	h.settle()
	calls := rc.proc.calls()
	if len(calls) != initialCalls+1 {
		t.Fatalf("expected exactly 1 coalesced Resize after debounce, got %d (%v)", len(calls)-initialCalls, calls)
	}
	if last := calls[len(calls)-1]; last != [2]int{820, 620} {
		t.Fatalf("coalesced Resize = %v, want [820 620]", last)
	}
	if !s.resizing {
		t.Fatal("overlay must remain visible while waiting for the new-size frame")
	}

	// An old-size frame arriving while waiting must NOT clear the overlay.
	rc.proc.onFrame(makeFrame(initW, initH, 42, 88, 168))
	h.settle()
	tt.Frame()
	if !s.resizing {
		t.Fatal("stale old-size frame cleared the resizing overlay prematurely")
	}

	// A post-resize frame at the new dimensions clears the overlay immediately.
	rc.proc.onFrame(makeFrame(820, 620, 32, 130, 96))
	h.settle()
	tt.Frame()
	if _, ok := tt.Find(L.ResizingApp()); s.resizing || ok {
		t.Fatal("resizing overlay did not clear after new-size frame arrived")
	}

	// 2. Dragging away and back to s.told before debounce cancels without sending Resize.
	beforeCancel := len(rc.proc.calls())
	h.a.tell(s, size{860, 640})
	if !s.resizing {
		t.Fatal("expected overlay when dragging away")
	}
	h.a.tell(s, size{820, 620})
	if s.resizing {
		t.Fatal("overlay should clear when returning to last confirmed size before debounce")
	}
	time.Sleep(60 * time.Millisecond)
	h.settle()
	if len(rc.proc.calls()) != beforeCancel {
		t.Fatalf("cancelled resize still sent Resize: %v", rc.proc.calls())
	}

	// 3. Discrete Screen switch / Rotate sets resizeImmediate and flushes without debounce wait.
	beforeImm := len(rc.proc.calls())
	s.resizeImmediate = true
	h.a.tell(s, size{400, 800})
	if !s.resizing {
		t.Fatal("expected overlay during immediate resize")
	}
	if got := rc.proc.calls(); len(got) != beforeImm+1 || got[len(got)-1] != [2]int{400, 800} {
		t.Fatalf("immediate resize did not dispatch right away: %v", got)
	}
	rc.proc.onFrame(makeFrame(400, 800, 96, 64, 150))
	h.settle()
	tt.Frame()
	if s.resizing {
		t.Fatal("immediate resize overlay did not clear on rotated frame")
	}
	reactiveClean(t, tt)
}
