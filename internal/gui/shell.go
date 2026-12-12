package gui

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Windows-ARM64.apk/internal/winapk"
	L "github.com/YuanZhe-99/Windows-ARM64.apk/locales"
)

// mainWindow returns the main window, made first when there is none: it
// exists only while shown (closing it ends it while apps in windows of
// their own may go on).
func (a *App) mainWindow() *mygo.Window {
	if a.window != nil {
		return a.window
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: "Windows-ARM64.apk", Width: 1280, Height: 820, MinWidth: 900, MinHeight: 600,
		TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true,
		Vibrancy: mygo.VibrancyMica,
		StateKey: "main", Hidden: true,
		Content: ui.View(a.view),
	})
	w.OnClose(a.handleClose)
	_ = w.SetIcon(logoPNG)
	a.window = w
	return w
}

// Focus shows and raises the main window. Safe from any goroutine.
func (a *App) Focus() {
	mygo.RunOnMain(func() {
		w := a.mainWindow()
		w.Show()
		w.Focus()
	})
}

// paneApps are the open apps shown as panes of the main window.
func (a *App) paneApps() []string {
	var out []string
	for _, g := range a.groups {
		for _, t := range g.tabs() {
			if id := appOf(t); id != "" && a.open[id] != nil && a.open[id].live() {
				out = append(out, id)
			}
		}
	}
	return out
}

// windowApps are the open apps in standalone windows (MyGo or runtime-owned),
// in the library's order.
func (a *App) windowApps() []string {
	var out []string
	for _, e := range a.library {
		if s := a.open[e.ID]; s != nil && (s.win != nil || (s.runtimeWin && s.live())) {
			out = append(out, e.ID)
		}
	}
	return out
}

// handleClose closes the main window: apps open as panes stop with it,
// after the confirmation that lists them while Ask first is on; apps in
// windows of their own keep running unless General says to stop every app.
func (a *App) handleClose(e *mygo.CloseEvent) {
	if a.quitting {
		return
	}
	if len(a.paneApps()) > 0 && a.prefs.AskOnClose && !a.confirm.closing {
		e.PreventDefault()
		a.confirm = confirmState{open: true, kind: confirmClose}
		if w := a.window; w != nil {
			w.Update(a.touch)
		}
		return
	}
	a.closeMain()
}

// closeMain stops what closing the main window stops and lets it go.
func (a *App) closeMain() {
	a.confirm = confirmState{}
	for _, id := range a.paneApps() {
		a.closeApp(id)
	}
	if a.prefs.CloseStopsAll {
		for _, id := range a.windowApps() {
			a.closeApp(id)
		}
	}
	a.window = nil
	home := &group{}
	home.single(tabHome)
	a.groups, a.cur = []*group{home}, home
}

// view is the main window: the sidebar and the current group's panes, the
// card that gets the Java runtime above them; sheets and dialogs over it.
// It runs once; its parts follow the model (rev).
func (a *App) view() {
	c := ui.Current()
	applyTheme()
	p := pal()
	vibrant := c.Vibrancy()
	shell := ui.Row().Key("shell").Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch), style.TextColor(p.text), style.FontSize(fontBody),
		style.Background(func() style.Color {
			if vibrant.Get() {
				return style.Transparent
			}
			return p.base
		}))
	// An APK dropped anywhere on the window opens Add an app.
	shell.OnFileDrop(func(files []string) {
		if apk := firstAPK(files); apk != "" {
			a.inspect(apk)
			a.touch()
		}
	})
	ui.Watch(func() string { a.rev.Get(); return a.title() }, func(t, _ string) {
		if a.window != nil && a.window.Title() != t {
			a.window.SetTitle(t)
		}
	})
	shell.Children(func() {
		ui.DynamicOn(func() int {
			a.rev.Get()
			switch {
			case a.prefs.SidebarHidden:
				return 0
			case a.prefs.SidebarCompact:
				return 1
			}
			return 2
		}, func(mode int) {
			switch mode {
			case 1:
				a.compactSidebar()
			case 2:
				a.sidebar()
			}
		})
		ui.Column().Key("main").Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0),
			style.Padding(func() style.Edges {
				a.rev.Get()
				left := float32(0)
				if a.prefs.SidebarHidden {
					left = margin / 2
				}
				return style.Pad(margin/2, margin/2, margin/2, left)
			})).Children(func() {
			a.runtimeCard()
			a.javaCard()
			a.panesView()
		})
	})
	a.toastView()
	a.settingsSheet()
	a.addSheet()
	a.docViewSheet()
	a.installDialog()
	a.confirmDialog()
	ui.Shortcut(ui.Cmd, ui.KeyComma, a.act(func() { a.openSettings(spGeneral) }))
	ui.Shortcut(ui.Cmd, ui.KeyO, a.chooseAPK)
	ui.Shortcut(ui.Cmd, ui.KeyW, a.act(func() {
		// Closes the pane in focus; Home stays.
		if a.cur == nil {
			return
		}
		if t := a.cur.focus; appOf(t) != "" {
			a.closeApp(appOf(t))
		} else if t == tabDiag {
			a.removeTab(t)
		}
	}))
}

// sidebarToggleButton renders sb-hide: a click toggles between the full
// sidebar and the icon-only compact rail; a second click soon after (a
// double click) hides it cleanly.
func (a *App) sidebarToggleButton(tip string) {
	c := ui.Current()
	iconButton("sb-hide", icSidebar, tip).OnClick(a.act(func() {
		now := c.Now()
		pr := a.prefs
		if !a.sbClickAt.IsZero() && now.Sub(a.sbClickAt) <= 350*time.Millisecond {
			a.sbClickAt = time.Time{}
			pr.SidebarHidden = true
			pr.SidebarCompact = false
			a.setPrefs(pr)
			return
		}
		a.sbClickAt = now
		pr.SidebarHidden = false
		pr.SidebarCompact = !pr.SidebarCompact
		a.setPrefs(pr)
	}))
}

// openList is the sidebar's scrolling list of the open groups and the apps
// in windows of their own; a pane dropped on it leaves its group for one of
// its own. gap spaces its rows; rows makes them, following the model.
func (a *App) openList(gap float32, compact bool, rows func()) {
	p := pal()
	hot := ui.NewSignal(false)
	list := ui.ScrollView().Key("sb-open").Style(style.Grow(1), style.Width(style.Fill), style.Gap(gap), style.Radius(radiusCard),
		style.Background(func() style.Color {
			if hot.Get() {
				return p.accent.Alpha(0.12)
			}
			return style.Transparent
		})).
		OnDragOver(func(_ tabDrag, in bool) { hot.Set(in) }).
		OnDrop(func(d tabDrag, _ ui.Point) {
			a.detach(d.tab)
			a.touch()
		})
	if compact {
		list.Style(style.Align(style.Center))
	}
	list.Children(func() {
		ui.Dynamic(func() {
			a.rev.Get()
			rows()
		})
	})
}

// sidebar is Hide the sidebar and Add APK…, Home, the open groups and the
// apps in windows of their own, Settings and the runtime's state.
func (a *App) sidebar() {
	p := pal()
	ui.Column().Key("sidebar").Style(style.Width(sidebarW), style.NoShrink(true), style.Padding(8, 10, 10, 10), style.Gap(2)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Height(36), style.Gap(6), style.Margin(0, 0, 8, 0)).Children(func() {
			a.sidebarToggleButton(L.HideSidebar())
			ui.Box().Style(style.Grow(1), style.Height(style.Fill)).DragWindow()
			button("sb-add", L.AddAPK(), icPlus).OnClick(a.chooseAPK)
		})
		ui.Dynamic(func() {
			a.rev.Get()
			hg := a.homeGroup()
			sbRow("sb-home", a.cur == hg && !a.details.open, func() {
				mark(22)
				ui.Text(L.NavHome()).Style(style.FontWeight(600), style.Grow(1))
				muted(L.AppsCount(len(a.library)), fontSmall)
			}).OnClick(a.act(func() {
				a.details.open = false
				a.cur = hg
				hg.focus = tabHome
			}))
			ui.Row().Style(style.Width(style.Fill), style.Padding(14, 8, 4, 8)).Children(func() {
				muted(L.SidebarOpen(), fontSmall).Style(style.FontWeight(600), style.Grow(1))
				if n := len(a.paneApps()) + len(a.windowApps()); n > 0 {
					muted(strconv.Itoa(n), fontSmall)
				}
			})
			if len(a.openGroups()) == 0 && len(a.windowApps()) == 0 {
				muted(L.NothingOpen(), fontSmall).Style(style.Padding(4, 8), style.Wrap(true))
			}
		})
		a.openList(2, false, func() {
			for gi, g := range a.openGroups() {
				a.groupEntry(gi, g)
			}
			if ws := a.windowApps(); len(ws) > 0 {
				muted(L.InOwnWindows(), fontSmall).Style(style.FontWeight(600), style.Padding(14, 8, 4, 8))
				for _, id := range ws {
					a.tabRowExt("sb-win-"+id, appTab(id), false, true, func() { a.reveal(id) })
				}
			}
		})
		sbRow("sb-settings", false, func() {
			ui.Icon(icGear).Style(style.FontSize(18))
			ui.Text(L.NavSettings()).Style(style.Grow(1))
		}).OnClick(a.act(func() { a.openSettings(spGeneral) }))
		ui.ButtonBase().Key("sb-status").Label(L.OpenDiagnostics()).
			Style(style.Width(style.Fill), style.Padding(10), style.Margin(6, 0, 0, 0), style.Radius(radiusCtl), style.Justify(style.Start), style.BorderColor(p.border), style.BorderWidth(1, 0, 0, 0),
				style.Hover(style.Background(p.pane.Alpha(0.5)))).
			OnClick(a.act(func() { a.showTab(tabDiag, false) })).
			Children(func() {
				ui.Dynamic(func() {
					a.rev.Get()
					ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
						col, word, sub := p.success, L.StatusReady(), L.StatusJavaFound(arch(true))
						switch {
						case a.checking && a.checked.IsZero():
							col, word, sub = p.muted, L.StatusChecking(), ""
						case a.runtimeErr != "":
							col, word, sub = p.danger, L.StatusRuntimeError(), L.StatusRuntimeErrorSub()
						case !a.report.Ready() && a.report.ArtReady():
							col, word, sub = p.warn, L.StatusNotReady(), L.StatusARTOnly()
						case !a.report.Ready():
							col, word, sub = p.warn, L.StatusNotReady(), L.StatusJavaMissing()
						case a.report.ArtReady():
							sub = L.StatusJavaAndART(arch(true))
						}
						dot(col)
						ui.Column().Children(func() {
							ui.Text(word).Style(style.FontSize(13), style.FontWeight(600))
							if sub != "" {
								muted(sub, fontSmall)
							}
						})
					})
				})
			})
	})
}

// compactSidebar renders the icon-only sidebar rail toggled by a single click on sb-hide.
func (a *App) compactSidebar() {
	p := pal()
	ui.Column().Key("sidebar").Style(style.Width(sidebarCompactW), style.NoShrink(true), style.Padding(8, 6, 10, 6), style.Gap(4), style.Align(style.Center)).Children(func() {
		a.sidebarToggleButton(L.ShowSidebar())
		iconButton("sb-add", icPlus, L.AddAPK()).OnClick(a.chooseAPK)
		ui.Dynamic(func() {
			a.rev.Get()
			hg := a.homeGroup()
			homeTip := L.NavHome() + " · " + L.AppsCount(len(a.library))
			sbCompactRow("sb-home", a.cur == hg && !a.details.open, L.NavHome(), homeTip, func() {
				mark(22)
			}).OnClick(a.act(func() {
				a.details.open = false
				a.cur = hg
				hg.focus = tabHome
			}))
		})
		ui.Box().Style(style.Height(1), style.Width(28), style.Background(p.border), style.Margin(2, 0))
		a.openList(4, true, func() {
			for gi, g := range a.openGroups() {
				ts := g.tabs()
				pick := func(t string) func() { return func() { a.cur, g.focus = g, t } }
				if len(ts) == 1 {
					a.compactTabRow("sb-g"+strconv.Itoa(gi), ts[0], a.cur == g, pick(ts[0]))
					continue
				}
				bg, border := p.pane.Alpha(0.35), float32(0)
				if a.cur == g {
					bg, border = p.pane.Alpha(0.9), 1
				}
				ui.Column().Key("sb-card-"+strconv.Itoa(gi)).Style(style.Width(style.Fill), style.Padding(3), style.Gap(2), style.Align(style.Center), style.Radius(radiusCard), style.Background(bg), style.BorderWidth(border), style.BorderColor(p.border)).Children(func() {
					for _, t := range ts {
						a.compactTabRow("sb-g"+strconv.Itoa(gi)+"-"+t, t, a.cur == g && g.focus == t, pick(t))
					}
				})
			}
			if ws := a.windowApps(); len(ws) > 0 {
				ui.Box().Style(style.Height(1), style.Width(28), style.Background(p.border), style.Margin(2, 0))
				for _, id := range ws {
					a.compactTabRow("sb-win-"+id, appTab(id), false, func() { a.reveal(id) })
				}
			}
		})
		sbCompactRow("sb-settings", false, L.NavSettings(), L.NavSettings(), func() {
			ui.Icon(icGear).Style(style.FontSize(18))
		}).OnClick(a.act(func() { a.openSettings(spGeneral) }))
		ui.Dynamic(func() {
			a.rev.Get()
			col, word := p.success, L.StatusReady()
			switch {
			case a.checking && a.checked.IsZero():
				col, word = p.muted, L.StatusChecking()
			case a.runtimeErr != "":
				col, word = p.danger, L.StatusRuntimeError()
			case !a.report.Ready():
				col, word = p.warn, L.StatusNotReady()
			}
			ui.ButtonBase().Key("sb-status").Label(L.OpenDiagnostics()).Tooltip(word).
				Style(style.Width(40), style.Height(36), style.Align(style.Center), style.Justify(style.Center), style.Radius(radiusCtl), style.BorderColor(p.border), style.BorderWidth(1, 0, 0, 0),
					style.Hover(style.Background(p.pane.Alpha(0.5)))).
				OnClick(a.act(func() { a.showTab(tabDiag, false) })).
				Children(func() { dot(col) })
		})
	})
}

// compactTabRow draws an icon-only tab entry in the compact sidebar rail.
func (a *App) compactTabRow(key, t string, selected bool, onClick func()) {
	name := a.tabName(t)
	tip := name
	if t == tabDiag {
		tip += " · " + L.DiagSub()
	} else if s := a.open[appOf(t)]; s != nil {
		tip += " · " + stateWords(s, false, a.entry(s.id), a)
	}
	row := sbCompactRow(key, selected, name, tip, func() {
		a.tabIcon(t, 22)
	})
	if s := a.open[appOf(t)]; s == nil || !s.runtimeWin {
		a.drags(row, t)
	}
	if e := a.entry(appOf(t)); e != nil {
		row.ContextMenu(func(m *ui.Menu) { a.rowMenu(m, e) })
	}
	row.OnClick(a.act(onClick))
}

// sbCompactRow is an icon-only button for compactSidebar; selected shows an accent bar.
func sbCompactRow(key string, selected bool, label, tip string, body func()) ui.Element {
	p := pal()
	look := style.Hover(style.Background(p.pane.Alpha(0.5)))
	if selected {
		look = style.Background(p.pane.Alpha(0.9))
	}
	return ui.ButtonBase().Key(key).Style(style.Width(style.Fill), style.Height(36), style.Radius(radiusCtl), style.Align(style.Center), style.Justify(style.Center), look).AccessSelected(selected).Label(label).Tooltip(tip).Children(func() {
		if selected {
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(10), style.Width(3), style.Height(16), style.Radius(2), style.Background(p.accent))
		}
		ui.Box().Style(style.Align(style.Center), style.Justify(style.Center), style.TextColor(p.text)).Children(body)
	})
}

// openGroups are the groups listed under Open: each but Home's own while
// it shows Home alone.
func (a *App) openGroups() []*group {
	var out []*group
	for _, g := range a.groups {
		if ts := g.tabs(); len(ts) == 1 && ts[0] == tabHome {
			continue
		}
		out = append(out, g)
	}
	return out
}

// groupEntry is a group in the sidebar: a pane alone as a row, several as
// a card with their names over their rows.
func (a *App) groupEntry(gi int, g *group) {
	p := pal()
	ts := g.tabs()
	pick := func(t string) func() { return func() { a.cur, g.focus = g, t } }
	if len(ts) == 1 {
		a.tabRow("sb-g"+strconv.Itoa(gi), ts[0], a.cur == g, pick(ts[0]))
		return
	}
	names := make([]string, len(ts))
	for i, t := range ts {
		names[i] = a.tabName(t)
	}
	bg, border := p.pane.Alpha(0.35), float32(0)
	if a.cur == g {
		bg, border = p.pane.Alpha(0.9), 1
	}
	ui.Column().Key("sb-card-"+strconv.Itoa(gi)).Style(style.Width(style.Fill), style.Padding(6), style.Gap(2), style.Radius(radiusCard), style.Margin(2, 0), style.Background(bg), style.BorderWidth(border), style.BorderColor(p.border)).Children(func() {
		splitIcon := icSplitR
		if g.root != nil && !g.root.across {
			splitIcon = icSplitD
		}
		ui.Row().Style(style.Gap(6), style.Padding(2, 6), style.Align(style.Center)).Children(func() {
			ui.Icon(splitIcon).Style(style.FontSize(14), style.TextColor(p.muted))
			muted(strings.Join(names, " + "), fontSmall).Style(style.FontWeight(600), style.Ellipsis("…"), style.MaxLines(1))
		})
		for _, t := range ts {
			a.tabRow("sb-g"+strconv.Itoa(gi)+"-"+t, t, a.cur == g && g.focus == t, pick(t))
		}
	})
}

// tabRow is a tab's row in the sidebar: its icon, name and state in words.
func (a *App) tabRow(key, t string, selected bool, onClick func()) {
	a.tabRowExt(key, t, selected, false, onClick)
}

// tabRowExt is tabRow, marked with the window icon for an app in a window of
// its own (ownWin).
func (a *App) tabRowExt(key, t string, selected, ownWin bool, onClick func()) {
	p := pal()
	row := sbRow(key, selected, func() {
		a.tabIcon(t, 22)
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(a.tabName(t)).Style(style.FontWeight(600), style.FontSize(13), style.Ellipsis("…"), style.MaxLines(1))
			if t == tabDiag {
				muted(L.DiagSub(), fontSmall).Style(style.Ellipsis("…"), style.MaxLines(1))
			} else if s := a.open[appOf(t)]; s != nil {
				col := p.muted
				if s.state.Phase == winapk.Failed {
					col = p.danger
				}
				ui.Text(stateWords(s, false, a.entry(s.id), a)).Style(style.FontSize(fontSmall), style.Ellipsis("…"), style.MaxLines(1), style.TextColor(col))
			}
		})
		if ownWin {
			ui.Icon(icWindow).Style(style.FontSize(15), style.TextColor(p.muted))
		}
	})
	if s := a.open[appOf(t)]; s == nil || !s.runtimeWin {
		a.drags(row, t)
	}
	if e := a.entry(appOf(t)); e != nil {
		row.ContextMenu(func(m *ui.Menu) { a.rowMenu(m, e) })
	}
	row.OnClick(a.act(onClick))
}

// sbRow is a row of the sidebar; selected shows the accent's bar.
func sbRow(key string, selected bool, body func()) ui.Element {
	p := pal()
	look := style.Hover(style.Background(p.pane.Alpha(0.5)))
	if selected {
		look = style.Background(p.pane.Alpha(0.9))
	}
	return ui.ButtonBase().Key(key).Style(style.Width(style.Fill), style.MinHeight(36), style.Padding(5, 10), style.Radius(radiusCtl), style.Justify(style.Start), look).AccessSelected(selected).Children(func() {
		if selected {
			ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(10), style.Width(3), style.Height(16), style.Radius(2), style.Background(p.accent))
		}
		ui.Row().Style(style.Gap(10), style.Width(style.Fill), style.TextColor(p.text)).Children(body)
	})
}

// tabName is the name a tab shows.
func (a *App) tabName(t string) string {
	switch t {
	case tabHome:
		return L.NavHome()
	case tabDiag:
		return L.Diagnostics()
	}
	if e := a.entry(appOf(t)); e != nil {
		return e.APK.Label
	}
	return appOf(t)
}

// tabIcon is a tab's icon.
func (a *App) tabIcon(t string, size float32) {
	switch t {
	case tabHome:
		mark(size)
	case tabDiag:
		tile(icPulse, size, pal().hover, pal().text)
	default:
		if e := a.entry(appOf(t)); e != nil {
			appIcon(e, size)
		}
	}
}

// stateWords is an open app's state in words, naming ART when it runs on it;
// full adds how its native code and graphics run, for its pane's header.
func stateWords(s *session, full bool, e *entry, a *App) string {
	switch s.state.Phase {
	case winapk.Starting:
		return L.StateStarting()
	case winapk.NotResponding:
		return L.StateNotResponding()
	case winapk.Stopped:
		return L.StateStopped()
	case winapk.Failed:
		return L.StateFailed()
	}
	if !s.stopAt.IsZero() && time.Since(s.stopAt) > stopWait {
		return L.StateNotResponding()
	}
	w := L.StateRunning()
	if s.vm == winapk.VMART {
		w += " · ART"
	}
	if e != nil && e.Native == winapk.NativeRestricted && len(e.APK.NativeLibs) > 0 {
		if full {
			w += " · " + L.NativeCodeProfile(string(a.profile(e)))
		} else {
			w += " · " + L.NativeCode()
		}
	}
	if full {
		switch s.state.Graphics {
		case "vulkan", "gles-vulkan":
			w += " · Vulkan"
		case "gles-d3d11":
			w += " · Direct3D 11"
		case "gles":
			w += " · OpenGL ES"
		}
	}
	return w
}

// toastView is the short message at the window's foot, while there is one.
func (a *App) toastView() {
	p := pal()
	ui.Show(func() bool { a.rev.Get(); return a.toast != "" }, func() {
		ui.Box().Style(style.Attach(style.AnchorBottom, style.AnchorBottom), style.Bottom(24), style.Padding(10, 16), style.Radius(radiusCard), style.Background(p.text)).Role(ui.RoleStatus).Children(func() {
			ui.Text(func() string { a.rev.Get(); return a.toast }).Style(style.TextColor(p.pane))
		})
	})
}

// windowButtons are minimize, maximize and close for w, drawn by the view
// after a separator: the system's own are hidden. Maximize shows Restore
// while w is maximized.
func windowButtons(key string, w *mygo.Window) {
	p := pal()
	win := ui.Current().Size()
	maximized := func() bool { win.Get(); return w != nil && w.IsMaximized() }
	caption := func(k string, glyph func() *ui.SVG, label func() string, close bool) ui.Element {
		hover := style.Hover(style.Background(p.hover))
		if close {
			hover = style.Hover(style.Background(style.Hex("#C42B1C")), style.TextColor(style.Hex("#FFFFFF")))
		}
		return ui.ButtonBase().Key(key+k).Label(label).Tooltip(label).
			Style(style.Width(36), style.Height(32), style.NoShrink(true), style.Radius(radiusCtl), style.Align(style.Center), style.Justify(style.Center), style.TextColor(p.text), hover).
			Children(func() { ui.Icon(glyph).Style(style.FontSize(10)) })
	}
	ui.Row().Style(style.NoShrink(true), style.Gap(2), style.Align(style.Center)).Children(func() {
		ui.Box().Style(style.Width(1), style.Height(20), style.NoShrink(true), style.Background(p.border), style.Margin(0, 4))
		caption("-min", func() *ui.SVG { return winMin }, L.WindowMinimize, false).OnClick(func() {
			if w != nil {
				w.Minimize()
			}
		})
		caption("-max", func() *ui.SVG {
			if maximized() {
				return winRest
			}
			return winMax
		}, func() string {
			if maximized() {
				return L.WindowRestore()
			}
			return L.WindowMaximize()
		}, false).MaximizeButton().OnClick(func() {
			switch {
			case w == nil:
			case w.IsMaximized():
				w.Unmaximize()
			default:
				w.Maximize()
			}
		})
		caption("-close", func() *ui.SVG { return winClose }, L.WindowClose, true).OnClick(func() {
			if w != nil {
				w.Close()
			}
		})
	})
}

// title is the main window's title: named after the pane in focus, as the
// taskbar shows it.
func (a *App) title() string {
	title := "Windows-ARM64.apk"
	if a.cur != nil && a.cur.focus != tabHome {
		title = a.tabName(a.cur.focus) + " — " + title
	}
	return title
}

// firstAPK is the first .apk among paths, "" for none.
func firstAPK(paths []string) string {
	for _, f := range paths {
		if strings.EqualFold(fileExt(f), ".apk") {
			return f
		}
	}
	return ""
}

// OpenFiles opens Add an app with the first APK among args, as given on
// the command line or to a second launch; relative paths are taken from
// dir. It never makes the app the one that opens .apk files.
func (a *App) OpenFiles(args []string, dir string) {
	var abs []string
	for _, f := range args {
		if !filepath.IsAbs(f) && dir != "" {
			f = filepath.Join(dir, f)
		}
		abs = append(abs, f)
	}
	if apk := firstAPK(abs); apk != "" {
		a.later(func() { a.inspect(apk) })
	}
}

// chooseAPK asks for an APK and opens Add an app with it.
func (a *App) chooseAPK() {
	parent := a.window
	a.async(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: L.AddAPKTitle(), Filters: []mygo.FileFilter{{Name: L.AndroidApps(), Extensions: []string{"apk"}}}})
		if err != nil || len(paths) == 0 {
			return
		}
		a.later(func() { a.inspect(paths[0]) })
	})
}
