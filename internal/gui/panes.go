package gui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Windows-ARM64.apk/internal/winapk"
	L "github.com/YuanZhe-99/Windows-ARM64.apk/locales"
)

// panesView is the current group: its split, or the pane maximized over
// it. The panes are made anew only as the group or its split changes, so
// that the apps' surfaces keep the keyboard while the model changes.
func (a *App) panesView() {
	// Esc is Back for the app in focus.
	ui.Shortcut(0, ui.KeyEscape, func() {
		if g := a.cur; g != nil {
			if s := a.open[appOf(g.focus)]; s != nil && s.live() {
				a.back(s)
			}
		}
	})
	area := ui.Column().Key("panes").Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0))
	room := area.Size()
	ui.Watch(room.Get, func(r, _ ui.Size) {
		if r.Width > 0 && r.Height > 0 {
			a.panesRoom = size{r.Width, r.Height}
		}
	})
	area.Children(func() {
		ui.DynamicOn(func() string { a.rev.Get(); return a.cur.shape() }, func(string) {
			g := a.cur
			if g == nil {
				return
			}
			if g.zoom != "" {
				a.tabPane(g, g.zoom, true, true)
				return
			}
			a.nodeView(g, g.root, "p", true, true)
		})
	})
}

// shape is the group and its split as text, which panesView remakes the
// panes on: the group, the pane maximized, and each split's tabs and way.
func (g *group) shape() string {
	if g == nil {
		return ""
	}
	var b strings.Builder
	var walk func(n *node)
	walk = func(n *node) {
		switch {
		case n == nil:
		case n.first == nil:
			b.WriteString(n.tab)
		default:
			if n.across {
				b.WriteString("across(")
			} else {
				b.WriteString("down(")
			}
			walk(n.first)
			b.WriteString(",")
			walk(n.second)
			b.WriteString(")")
		}
	}
	walk(g.root)
	return fmt.Sprintf("%p %s %s", g, g.zoom, b.String())
}

// nodeView draws one node of the split: a pane, or its two halves with a
// divider between them. top and right tell whether the node touches the
// window's top and right edges, where the caption buttons go.
// Side effects: dragging the divider keeps its ratio in the node.
func (a *App) nodeView(g *group, n *node, path string, top, right bool) {
	if n == nil {
		return
	}
	if n.first == nil {
		a.tabPane(g, n.tab, top, right)
		return
	}
	ratio := ui.NewSignal(n.ratio)
	ui.Watch(ratio.Get, func(v, _ float32) { n.ratio = v })
	first := func() { a.nodeView(g, n.first, path+"a", top, right && !n.across) }
	second := func() { a.nodeView(g, n.second, path+"b", top && n.across, right) }
	split := ui.SplitVerticalPercent
	if n.across {
		split = ui.SplitPercent
	}
	// The panes float apart on the ground: no divider line between them.
	split(ratio, first, second).Gap(0).Key(path).Style(style.Width(style.Fill), style.Height(style.Fill))
}

// tabPane is a floating pane: rounded, its header and its tab's content;
// in a group of several, an accent edge on the pane in focus.
// Side effects: the pane's size goes to a.sizes as it is laid out; the
// keyboard coming into it brings the group's focus.
func (a *App) tabPane(g *group, t string, top, right bool) {
	p := pal()
	several := len(g.tabs()) > 1 && g.zoom == ""
	edged := func() bool { a.rev.Get(); return several && g.focus == t }
	ui.Column().Key("at-"+t).Style(style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0), style.Padding(margin/2)).Children(func() {
		box := ui.Column().Key("pane-"+t).Style(style.Grow(1), style.Width(style.Fill), style.MinWidth(0), style.MinHeight(0), style.Radius(radiusCard), style.Overflow(style.Clip), style.Background(p.pane),
			style.BorderWidth(func() float32 {
				if edged() {
					return 2
				}
				return 1
			}),
			style.BorderColor(func() style.Color {
				if edged() {
					return p.accent
				}
				return p.border
			}),
			style.Shadow(style.BoxShadow{X: 0, Y: 6, Blur: 18, Spread: 0, Color: style.RGBA(20, 30, 45, 0.08)}))
		sz := box.Size()
		ui.Watch(sz.Get, func(r, _ ui.Size) { a.sizes[t] = size{r.Width, r.Height} })
		ui.Watch(box.FocusWithin, func(in, _ bool) {
			if in && g.focus != t {
				g.focus = t
				a.touch()
			}
		})
		fold := ui.NewMemo(func() bool { w := sz.Get().Width; return w > 0 && w < paneFoldW })
		room := ui.NewMemo(func() [2]bool {
			r := size{sz.Get().Width, sz.Get().Height}
			return [2]bool{canSplit(r, true), canSplit(r, false)}
		})
		box.Children(func() {
			ui.Dynamic(func() {
				a.rev.Get()
				a.paneHeader(g, t, top, right, fold.Get(), room.Get())
			})
			ui.Column().Key("body-"+t).Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
				switch t {
				case tabHome:
					a.homeView()
				case tabDiag:
					a.diagView()
				default:
					a.appBody(appOf(t), false)
				}
			})
			ui.Show(func() bool { d := a.dragTab.Get(); return d != "" && d != t }, func() { a.dropZonesView(g, t) })
		})
	})
}

// tabDrag is what a dragged pane or sidebar row carries: its tab.
type tabDrag struct{ tab string }

// dropZonesView shows, while a pane is dragged, where it may go on t's
// pane: a pane of the same group only trades places; from elsewhere beside
// t on each side with room, or in its place.
func (a *App) dropZonesView(g *group, t string) {
	p := pal()
	from := a.dragTab.Peek()
	var zones []zoneRect
	middle := L.DropHere()
	switch r := a.sizes[t]; {
	case a.groupOf(from) == g:
		zones, middle = dropZones(false, false), L.DropSwap()
	case len(g.tabs()) >= maxPanes:
		zones = dropZones(false, false)
	default:
		zones = dropZones(canSplit(r, true), canSplit(r, false))
	}
	for _, z := range zones {
		hot := ui.NewSignal(false)
		name := middle
		switch z.zone {
		case zoneLeft:
			name = L.DropLeft()
		case zoneRight:
			name = L.DropRight()
		case zoneTop:
			name = L.DropAbove()
		case zoneBottom:
			name = L.DropBelow()
		}
		ui.Box().Key("drop-"+t+"-"+string(rune('0'+z.zone))).
			Style(style.Position(style.Absolute), style.Left(style.Percent(z.x)), style.Top(style.Percent(z.y)), style.Width(style.Percent(z.w)), style.Height(style.Percent(z.h)),
				style.Radius(radiusCard), style.Align(style.Center), style.Justify(style.Center), style.BorderColor(p.accent),
				style.Background(func() style.Color {
					if hot.Get() {
						return p.accent.Alpha(0.25)
					}
					return style.Transparent
				}),
				style.BorderWidth(func() float32 {
					if hot.Get() {
						return 2
					}
					return 0
				})).
			OnDragOver(func(_ tabDrag, in bool) { hot.Set(in) }).
			OnDrop(func(d tabDrag, _ ui.Point) {
				a.dropFrom(d.tab, t, z.zone)
				a.touch()
			}).
			Children(func() {
				ui.Text(name).Style(style.FontSize(fontSmall), style.FontWeight(600), style.NoWrap(true), style.Padding(4, 10), style.Radius(12), style.Background(p.pane), style.BorderWidth(1), style.BorderColor(p.border),
					style.TextColor(func() style.Color {
						if hot.Get() {
							return p.accentText
						}
						return p.muted
					}))
			})
	}
}

// dropFrom drops a dragged tab on target's pane; an app in a window of its
// own comes back into the main window first.
func (a *App) dropFrom(t, target string, z dropZone) {
	if s := a.open[appOf(t)]; s != nil && s.win != nil {
		a.toPane(s.id)
	}
	a.dropTab(t, target, z)
}

// drags makes el drag t, showing the drop zones while it does.
func (a *App) drags(el ui.Element, t string) ui.Element {
	return el.Drag(tabDrag{t}).OnDragging(func(on bool) {
		if on {
			a.dragTab.Set(t)
		} else {
			a.dragTab.Set("")
		}
	})
}

// dragHandle makes el drag t: onto a pane or the sidebar's list in the
// main window, or, for an app, out of it into a window of its own.
func (a *App) dragHandle(el ui.Element, t string) {
	a.drags(el, t)
	id := appOf(t)
	if id == "" {
		return
	}
	c := ui.Current()
	el.OnDragMissed(func(at ui.Point) {
		// Let go outside the main window, the pane gets a window of its
		// own; inside, on no zone, it stays where it was.
		win := c.Size().Peek()
		if at.X >= 0 && at.Y >= 0 && at.X < win.Width && at.Y < win.Height {
			return
		}
		if s := a.open[id]; s != nil && s.win == nil {
			a.toWindow(id)
			a.touch()
		}
	})
}

// paneHeader is a pane's 44-point header: the tab's icon, name and state,
// then its buttons; the window's buttons at the end of the top-right
// pane, Show the sidebar at the start of the top-left one while it is
// hidden. An empty part moves the window. Narrower than paneFoldW (fold)
// the window and split buttons go into ⋯; room tells whether a split right
// and a split down fit.
// Notes: made in a Dynamic that follows the model.
func (a *App) paneHeader(g *group, t string, top, right, fold bool, room [2]bool) {
	p := pal()
	id := appOf(t)
	s := a.open[id]
	e := a.entry(id)
	ui.Row().Key("head-"+t).Style(style.Height(headerH), style.NoShrink(true), style.Width(style.Fill), style.Padding(0, 6, 0, 12), style.Gap(4), style.Align(style.Center), style.BorderColor(p.border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		if top && a.prefs.SidebarHidden && g.root != nil && a.firstLeaf(g) == t {
			iconButton("show-sb-"+t, icSidebar, L.ShowSidebar()).OnClick(a.act(func() {
				pr := a.prefs
				pr.SidebarHidden = false
				pr.SidebarCompact = false
				a.sbClickAt = time.Time{}
				a.setPrefs(pr)
			}))
		}
		title := ui.Row().Key("title-"+t).Style(style.Height(style.Fill), style.Gap(8), style.Align(style.Center), style.MinWidth(0), style.Shrink(1), style.Overflow(style.Clip)).Label(a.tabName(t)).Tooltip(L.DragHint())
		a.dragHandle(title, t)
		title.Children(func() {
			a.tabIcon(t, 22)
			ui.Text(a.tabName(t)).Style(style.FontWeight(600), style.NoWrap(true))
			if s != nil {
				muted(stateWords(s, true, e, a), 13).Style(style.Ellipsis("…"), style.MaxLines(1), style.Shrink(1), style.MinWidth(0))
			}
		})
		ui.Box().Style(style.Grow(1), style.Height(style.Fill)).DragWindow()
		splitR, splitD := room[0], room[1]
		full := len(g.tabs()) >= maxPanes
		if !fold {
			if id != "" {
				iconButton("towin-"+t, icWindow, L.OpenInOwnWindow()).OnClick(a.act(func() { a.toWindow(id) }))
			} else if t == tabDiag {
				iconButton("towin-diag", icWindow, L.OpenInOwnWindow()).OnClick(a.act(a.openDiagWindow))
			}
			a.splitButton(g, t, true, splitR && !full)
			a.splitButton(g, t, false, splitD && !full)
			if len(g.tabs()) > 1 {
				if g.zoom == t {
					iconButton("rest-"+t, icRestore, L.RestorePane()).OnClick(a.act(func() { g.zoom = "" }))
				} else {
					iconButton("max-"+t, icMax, L.MaximizePane()).Tooltip(L.MaximizeHint()).OnClick(a.act(func() { g.zoom, g.focus = t, t }))
				}
			}
		}
		switch {
		case s != nil && s.live():
			iconButton("stop-"+t, icStop, L.Stop()).OnClick(a.act(func() { a.stopApp(id, false) }))
		case s != nil && s.state.Phase == winapk.Failed && e != nil:
			iconButton("hdr-retry-"+t, icRotate, L.TryAgain()).OnClick(a.act(func() {
				mode := modePane
				if s.runtimeWin {
					mode = modeRuntimeWindow
				} else if s.win != nil {
					mode = modeWindow
				}
				delete(a.open, id)
				a.removeTab(t)
				a.launchAs(e, mode, false)
			}))
		}
		if t != tabHome {
			iconButton("more-"+t, icMore, L.More()).Menu(func(m *ui.Menu) {
				if fold {
					if id != "" {
						m.Item(L.OpenInOwnWindow()).Icon(miWindow).OnClick(a.act(func() { a.toWindow(id) }))
					} else if t == tabDiag {
						m.Item(L.OpenInOwnWindow()).Icon(miWindow).OnClick(a.act(a.openDiagWindow))
					}
					a.splitMenu(m, g, t, true, L.SplitRight(), splitR && !full)
					a.splitMenu(m, g, t, false, L.SplitDown(), splitD && !full)
					if len(g.tabs()) > 1 {
						if g.zoom == t {
							m.Item(L.RestorePane()).Icon(miMax).OnClick(a.act(func() { g.zoom = "" }))
						} else {
							m.Item(L.MaximizePane()).Icon(miMax).Trailing(L.MaximizeHint()).OnClick(a.act(func() { g.zoom, g.focus = t, t }))
						}
					}
					if e != nil {
						m.Separator()
					}
				}
				if e != nil {
					a.appMenuItems(m, e)
				}
			})
			iconButton("close-"+t, icClose, L.ClosePane()).OnClick(a.act(func() {
				if id != "" {
					a.closeApp(id)
				} else {
					a.removeTab(t)
				}
			}))
		} else if fold {
			iconButton("more-"+t, icMore, L.More()).Menu(func(m *ui.Menu) {
				a.splitMenu(m, g, t, true, L.SplitRight(), splitR && !full)
				a.splitMenu(m, g, t, false, L.SplitDown(), splitD && !full)
			})
		}
		if top && right {
			windowButtons("win-"+t, a.window)
		}
	})
}

// firstLeaf is the group's top-left pane.
func (a *App) firstLeaf(g *group) string {
	n := g.root
	if g.zoom != "" {
		return g.zoom
	}
	for n != nil && n.first != nil {
		n = n.first
	}
	if n == nil {
		return ""
	}
	return n.tab
}

// splitButton is Split right or Split down: a menu of what may go there.
// Without room it is greyed out and says why.
func (a *App) splitButton(g *group, t string, across, room bool) {
	icon, label, why := icSplitD, L.SplitDown(), L.NoRoomBelow()
	if across {
		icon, label, why = icSplitR, L.SplitRight(), L.NoRoomBeside()
	}
	key := "split-d-" + t
	if across {
		key = "split-r-" + t
	}
	b := iconButton(key, icon, label)
	if !room {
		b.Disabled(true).Tooltip(why)
		return
	}
	b.Menu(func(m *ui.Menu) { a.splitItems(m, g, t, across) })
}

// splitMenu is Split right or Split down as a submenu of ⋯.
func (a *App) splitMenu(m *ui.Menu, g *group, t string, across bool, label string, room bool) {
	icon := miSplitD
	why := L.NoRoomBelow()
	if across {
		icon = miSplitR
		why = L.NoRoomBeside()
	}
	if !room {
		m.Item(label).Icon(icon).Trailing(why).Disabled(true)
		return
	}
	m.Submenu(label, func(m *ui.Menu) { a.splitItems(m, g, t, across) }).Icon(icon)
}

// splitItems are what a split may show beside t: apps in standalone windows,
// panes of other groups and Home, then Open an app… with apps not open yet.
func (a *App) splitItems(m *ui.Menu, g *group, t string, across bool) {
	head := L.BelowHeading(a.tabName(t))
	if across {
		head = L.BesideHeading(a.tabName(t))
	}
	m.Item(head).Disabled(true)
	in := map[string]bool{}
	for _, x := range g.tabs() {
		in[x] = true
	}
	for _, id := range a.windowApps() {
		if s := a.open[id]; s != nil && s.runtimeWin {
			continue
		}
		if e := a.entry(id); e != nil {
			m.Item(e.APK.Label).Trailing(L.FromItsWindow()).OnClick(a.act(func() {
				a.toPane(id)
				a.splitWith(t, appTab(id), across)
			}))
		}
	}
	for _, og := range a.groups {
		for _, x := range og.tabs() {
			if in[x] {
				continue
			}
			it := m.Item(a.tabName(x)).OnClick(a.act(func() { a.splitWith(t, x, across) }))
			if x == tabHome {
				it.Icon(miHome)
			}
		}
	}
	m.Separator()
	m.Submenu(L.OpenAnApp(), func(m *ui.Menu) {
		for _, e := range a.library {
			if s := a.open[e.ID]; (s != nil && s.live()) || !e.runnable() {
				continue
			}
			m.Item(e.APK.Label).Disabled(!a.report.ReadyFor(e.VM)).OnClick(a.act(func() {
				a.launch(e, false, false)
				a.splitWith(t, appTab(e.ID), across)
			}))
		}
	}).Icon(miPlus)
}

// appMenuItems are an app's own items, in its pane's ⋯ and on Home.
func (a *App) appMenuItems(m *ui.Menu, e *entry) {
	s := a.open[e.ID]
	if s != nil && s.live() {
		m.Item(L.Restart()).Icon(miRotate).OnClick(a.act(func() {
			mode := modePane
			if s.runtimeWin {
				mode = modeRuntimeWindow
			} else if s.win != nil {
				mode = modeWindow
			}
			a.closeApp(e.ID)
			a.launchAs(e, mode, false)
		}))
		m.Item(L.ForceStop()).Icon(miKill).Trailing(L.EndsAtOnce()).OnClick(a.act(func() {
			a.stopApp(e.ID, true)
		}))
		m.Separator()
	}
	m.Item(L.DetailsAndSettings()).Icon(miGear).OnClick(a.act(func() {
		a.openDetails(e.ID)
	}))
	m.Item(L.ShowLog()).Icon(miDoc).OnClick(a.act(func() {
		a.diag.page, a.diag.app = 1, e.ID
		a.showTab(tabDiag, false)
	}))
}

// screenSize is the size an app is told its screen is, in DIPs: the
// screen chosen, turned when rotated; fit takes the room given.
func screenSize(e *entry, rotated bool, room size) (w, h float32) {
	switch e.Screen {
	case 1:
		w, h = tabletW, tabletH
	case 2:
		if room.w > 0 && room.h > 0 {
			w, h = room.w, room.h
		} else {
			w, h = fitDefaultW, fitDefaultH
		}
	default:
		w, h = phoneW, phoneH
	}
	if rotated && e.Screen != 2 {
		w, h = h, w
	}
	return w, h
}

// bodyKey is what an app's pane is made anew on: its run, whether it
// failed, and whether its surface fills the room (its own window, or Fit
// the pane) rather than showing in a phone's frame.
type bodyKey struct {
	s      *session
	e      *entry
	failed bool
	fill   bool
}

// appBody is an open app: on a soft ground, a phone-style frame around its
// surface (in a window of its own, the surface alone), and below it Back,
// Rotate and the screen size; or, when it couldn't start, why.
func (a *App) appBody(id string, own bool) {
	ui.DynamicOn(func() bodyKey {
		a.rev.Get()
		s, e := a.open[id], a.entry(id)
		if s == nil || e == nil {
			return bodyKey{}
		}
		return bodyKey{s: s, e: e, failed: s.state.Phase == winapk.Failed, fill: own || e.Screen == 2}
	}, func(k bodyKey) {
		switch {
		case k.s == nil:
		case k.failed:
			ui.Dynamic(func() {
				a.rev.Get()
				a.failedView(k.s, k.e, own)
			})
		default:
			a.stageView(k.s, k.e, own, k.fill)
		}
	})
}

// stageRoom is what an app's stage follows: the room laid out, the size the
// app is to be told, and whether it runs (it is told again once it does).
type stageRoom struct {
	room, want size
	running    bool
}

// frameGeom is the phone frame's screen as shown, and its scale.
type frameGeom struct{ w, h, scale float32 }

// stageView is appBody for an app that runs or starts: its surface, framed
// unless fill, and, in a pane, the bar below it.
// Side effects: the app is told the size of its screen as the room, the
// screen chosen or the rotation change; the main window's room for apps is
// kept in a.lastStage.
func (a *App) stageView(s *session, e *entry, own, fill bool) {
	p := pal()
	id := e.ID
	ui.Column().Key("stage-"+id).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.stage)).Children(func() {
		area := ui.Row().Key("area-"+id).Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Align(style.Center), style.Justify(style.Center), style.Gap(24))
		room := area.Size()
		ui.Watch(func() stageRoom {
			a.rev.Get()
			r := room.Get()
			v := stageRoom{room: size{r.Width, r.Height}, running: s.state.Phase == winapk.Running}
			if fill {
				v.want = v.room
			} else {
				w, h := screenSize(e, s.rotated, size{})
				v.want = size{w, h}
			}
			return v
		}, func(v, _ stageRoom) {
			if !own && v.room.w > 0 && v.room.h > 0 {
				a.lastStage = v.room
			}
			a.tell(s, v.want)
		})
		area.Children(func() {
			if fill {
				ui.Column().Key("surface-"+id).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.Hex("#FFFFFF"))).Children(func() {
					a.surface(s, e)
				})
				return
			}
			notice := ui.NewMemo(func() bool {
				a.rev.Get()
				return !own && room.Get().Width >= 760 && s.live() &&
					e.Native == winapk.NativeRestricted && !a.prefs.HideNativeNotice && !s.hideNotice
			})
			geom := ui.NewMemo(func() frameGeom {
				a.rev.Get()
				r := room.Get()
				w, h := screenSize(e, s.rotated, size{})
				availW := r.Width - 48
				if notice.Get() {
					availW -= 290
				}
				scale := min(1, availW/(w+20), (r.Height-24)/(h+20))
				if scale <= 0 {
					scale = 0.5
				}
				return frameGeom{w * scale, h * scale, scale}
			})
			// The room is known a frame after the area is first laid out;
			// until then the frame stays unseen rather than at a stand-in
			// scale.
			ui.Box().Key("frame-"+id).Style(
				style.Opacity(func() float32 { return float32(choice(room.Get().Width > 0)) }),
				style.Width(func() float32 { f := geom.Get(); return f.w + 20*f.scale }),
				style.Height(func() float32 { f := geom.Get(); return f.h + 20*f.scale }),
				style.Padding(func() float32 { return 10 * geom.Get().scale }),
				style.Radius(func() float32 { return 30 * geom.Get().scale }),
				style.Background(style.Hex("#0E1014")), style.Shadow(style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: style.RGBA(0, 0, 0, 0.25)})).Children(func() {
				ui.Column().Key("surface-"+id).Style(style.Width(style.Fill), style.Height(style.Fill), style.Radius(func() float32 { return 22 * geom.Get().scale }), style.Overflow(style.Clip), style.Background(style.Hex("#FFFFFF"))).Children(func() {
					a.surface(s, e)
				})
			})
			ui.Show(notice, func() { a.nativeNoticeCard(s, e) })
		})
		if own {
			return
		}
		ui.Row().Key("bar-"+id).Style(style.Width(style.Fill), style.Padding(0, 12, 10, 12), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			ui.Row().Style(style.Height(34), style.Padding(0, 8), style.Gap(4), style.Align(style.Center), style.Radius(17), style.Background(p.pane), style.BorderWidth(1), style.BorderColor(p.border)).Children(func() {
				iconButton("back-"+id, icBack, L.Back()).Disabled(func() bool { a.rev.Get(); return !s.live() }).OnClick(func() {
					a.back(s)
				})
				iconButton("rot-"+id, icRotate, L.Rotate()).Disabled(func() bool { a.rev.Get(); return e.Screen == 2 }).OnClick(a.act(func() {
					a.rotate(s, e)
				}))
				ui.Box().Style(style.Width(1), style.Height(18), style.Background(p.border), style.Margin(0, 2))
				opts := []string{L.ScreenPhone(), L.ScreenTablet(), L.ScreenFit()}
				screen := ui.NewSignal(opts[min(max(e.Screen, 0), 2)])
				ui.Watch(func() int { a.rev.Get(); return min(max(e.Screen, 0), 2) }, func(v, _ int) { screen.Set(opts[v]) })
				ui.Select(screen, opts).Key("scr-" + id).Label(L.ScreenSize()).Style(style.MinWidth(180)).OnChange(a.act(func() {
					for i, o := range opts {
						if o == screen.Peek() {
							e.Screen = i
						}
					}
					s.resizeImmediate = true
					a.saveLibrary()
				}))
			})
		})
	})
}

// nativeNoticeCard is the dismissible experimental native-code reminder shown
// beside the phone in a wide pane (design/LibraryDark.html).
func (a *App) nativeNoticeCard(s *session, e *entry) {
	p := pal()
	prof := string(a.profile(e))
	ui.Column().Key("nat-note-"+e.ID).Style(style.Width(260), style.Padding(12, 14), style.Gap(8), style.Radius(radiusCard), style.Background(p.warnBg), style.BorderWidth(1), style.BorderColor(p.warnBorder)).Children(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Icon(icChip).Style(style.FontSize(16), style.TextColor(p.warn))
			ui.Text(L.NativeNoticeTitle(prof)).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.warn), style.Grow(1))
		})
		ui.Text(L.NativeNoticeBody(prof)).Style(style.FontSize(12), style.TextColor(p.text))
		ui.Row().Style(style.Gap(8)).Children(func() {
			button("nat-hide-"+e.ID, L.Hide(), nil).OnClick(a.act(func() {
				s.hideNotice = true
			}))
			link("nat-dont-"+e.ID, L.DontAskAgain()).OnClick(a.act(func() {
				pr := a.prefs
				pr.HideNativeNotice = true
				a.setPrefs(pr)
			}))
		})
	})
}

// back sends the app Back.
func (a *App) back(s *session) {
	if proc := s.proc; proc != nil {
		a.async(func() { _ = proc.Back() })
	}
}

// rotate turns the app's screen; a window of its own turns with it.
func (a *App) rotate(s *session, e *entry) {
	s.rotated = !s.rotated
	s.resizeImmediate = true
	if s.win != nil && e.Screen != 2 {
		w, h := ownSize(e, s.rotated)
		s.win.SetContentSize(w, h)
	}
}

// tell tells a running app its screen's size when it differs from what it
// was told last, confirming s.told once the process reaches Running so resizes
// during startup are never dropped before the embed pipe is accepted.
// Notes: live resizes on an already-rendered app are debounced and show a
// translucent loading overlay until the runtime delivers a frame at the new
// size, preventing drag-induced resize storms under ART and JVM alike.
func (a *App) tell(s *session, sz size) {
	if s.proc == nil || !s.live() || sz.w <= 0 || sz.h <= 0 {
		return
	}
	w, h := int(sz.w), int(sz.h)
	if w <= 0 || h <= 0 {
		return
	}
	q := size{float32(w), float32(h)}
	running := s.state.Phase == winapk.Running
	if !running {
		if q == s.lastSize {
			return
		}
		s.lastSize = q
		proc := s.proc
		a.async(func() { _ = proc.Resize(w, h) })
		return
	}
	if s.told == (size{}) || s.frame == nil {
		if q == s.told && q == s.lastSize {
			return
		}
		s.clearResize()
		s.lastSize = q
		s.told = q
		proc := s.proc
		a.async(func() { _ = proc.Resize(w, h) })
		return
	}
	if q == s.told {
		if s.resizing && !s.resizeSent {
			s.clearResize()
		}
		s.lastSize = q
		return
	}
	if s.resizing && s.resizeWant == q {
		return
	}
	s.lastSize = q
	s.resizeWant = q
	s.resizeSent = false
	if !s.resizing {
		if s.shown != nil {
			s.resizeFrom = s.shown.Rect.Size()
		}
		s.setResizing(true)
	}
	if s.resizeTimer != nil {
		s.resizeTimer.Stop()
		s.resizeTimer = nil
	}
	if s.resizeSafety != nil {
		s.resizeSafety.Stop()
		s.resizeSafety = nil
	}
	delay := a.resizeDebounce
	if s.resizeImmediate {
		delay = 0
		s.resizeImmediate = false
	}
	if delay <= 0 {
		a.flushResize(s, q)
		return
	}
	s.resizeTimer = time.AfterFunc(delay, func() {
		a.later(func() { a.flushResize(s, q) })
	})
}

// flushResize sends one coalesced Resize command for target and arms a safety
// timer so an app that keeps its previous buffer size never strands the overlay.
func (a *App) flushResize(s *session, target size) {
	if a.open[s.id] != s || !s.live() || s.state.Phase != winapk.Running || !s.resizing || s.resizeWant != target {
		return
	}
	s.resizeTimer = nil
	s.told = target
	s.resizeSent = true
	if s.shown != nil {
		s.resizeFrom = s.shown.Rect.Size()
	}
	if s.resizeSafety != nil {
		s.resizeSafety.Stop()
		s.resizeSafety = nil
	}
	if a.resizeSafetyWait > 0 {
		s.resizeSafety = time.AfterFunc(a.resizeSafetyWait, func() {
			a.later(func() {
				if a.open[s.id] == s && s.resizing && s.resizeSent && s.resizeWant == target {
					s.clearResize()
				}
			})
		})
	}
	proc := s.proc
	w, h := int(target.w), int(target.h)
	a.async(func() { _ = proc.Resize(w, h) })
}

// ownSize is the content size of an app's window of its own: its screen
// and the header above it.
func ownSize(e *entry, rotated bool) (w, h int) {
	sw, sh := screenSize(e, rotated, size{fitDefaultW, fitDefaultH})
	return int(sw), int(sh) + headerH
}

// surfaceMode is what an app's surface shows.
type surfaceMode int

const (
	surfaceIdle surfaceMode = iota // the app's icon and name, before its first frame
	surfaceLive                    // its frames, taking input
	surfaceStarting
	surfaceStopped
	surfaceNotResponding
)

// mode is what s's surface shows now.
func (s *session) mode() surfaceMode {
	notResp := !s.stopAt.IsZero() && time.Since(s.stopAt) > stopWait
	switch {
	case s.state.Phase == winapk.Running && !notResp && s.frame != nil:
		return surfaceLive
	case s.state.Phase == winapk.Starting:
		return surfaceStarting
	case s.state.Phase == winapk.Stopped:
		return surfaceStopped
	case notResp:
		return surfaceNotResponding
	}
	return surfaceIdle
}

// surface draws the app's live RGBA8 bitmap (forwarding pointer, wheel, key
// and IME events) or its non-running state. The bitmap's image repaints
// with each frame (ui.Bitmap.Update) without making the surface anew.
func (a *App) surface(s *session, e *entry) {
	dark := style.Hex("#1B1D21")
	grey := style.Hex("#4A5260")
	ui.DynamicOn(func() surfaceMode { a.rev.Get(); return s.mode() }, func(m surfaceMode) {
		if m == surfaceLive {
			ui.Box().Key("live-"+e.ID).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				var img ui.Element
				img = ui.Image(s.frame).Fit(ui.Contain).Key("bmp-"+e.ID).Style(style.Width(style.Fill), style.Height(style.Fill)).Focusable().
					OnPointer(func(ev ui.PointerEvent) { a.forwardPointer(s, img, ev) }).
					OnScroll(func(ev ui.ScrollEvent) bool { return a.forwardScroll(s, img, ev) }).
					OnKey(func(ev ui.KeyEvent) bool { return a.forwardKey(s, ev, true) }).
					OnKeyUp(func(ev ui.KeyEvent) bool { return a.forwardKey(s, ev, false) })
				img.TextClient(&surfaceText{s: s, el: img})
				ui.Show(func() bool {
					if s.resizeSig != nil {
						return s.resizeSig.Get()
					}
					a.rev.Get()
					return s.resizing
				}, func() {
					p := pal()
					ui.Column().Key("resizing-"+e.ID).Style(
						style.Position(style.Absolute), style.Left(0), style.Top(0),
						style.Width(style.Percent(100)), style.Height(style.Percent(100)),
						style.Background(style.RGBA(14, 16, 20, 0.42)),
						style.Align(style.Center), style.Justify(style.Center), style.Padding(20),
					).Children(func() {
						ui.Row().Style(
							style.Padding(12, 18), style.Gap(12), style.Align(style.Center), style.MaxWidth(280),
							style.Radius(radiusCard), style.Background(p.pane),
							style.BorderWidth(1), style.BorderColor(p.border),
							style.Shadow(style.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: style.RGBA(0, 0, 0, 0.22)}),
						).Children(func() {
							ui.Spinner()
							ui.Column().Style(style.Gap(2), style.Shrink(1), style.MinWidth(0)).Children(func() {
								ui.Text(L.ResizingApp()).Style(style.FontWeight(600), style.TextColor(p.text), style.NoWrap(true))
								ui.Text(L.ResizingHint()).Style(style.FontSize(fontSmall), style.TextColor(p.muted))
							})
						})
					})
				})
			})
			return
		}
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(10), style.Padding(24)).Children(func() {
			switch m {
			case surfaceStarting:
				ui.Spinner()
				ui.Text(L.Starting(e.APK.Label)).Style(style.TextColor(dark))
			case surfaceStopped:
				ui.Text(L.AppStopped(e.APK.Label)).Style(style.FontWeight(600), style.TextColor(dark))
				primary("reopen-"+e.ID, L.OpenAgain(), nil).OnClick(a.act(func() {
					inWin := s.win != nil
					delete(a.open, e.ID)
					if inWin {
						w := s.win
						s.win = nil
						a.launch(e, true, false)
						w.Close()
					} else {
						a.launch(e, false, false)
					}
				}))
			case surfaceNotResponding:
				ui.Text(L.NotRespondingBody(e.APK.Label)).Style(style.TextColor(dark), style.MaxWidth(280))
				button("kill-"+e.ID, L.ForceStop(), nil).OnClick(a.act(func() {
					a.stopApp(e.ID, true)
				}))
			default:
				appIcon(e, 56)
				ui.Text(e.APK.Label).Style(style.FontSize(18), style.FontWeight(600), style.TextColor(dark))
				if a.report.Demo {
					ui.Text(L.SampleSurface()).Style(style.FontSize(13), style.TextColor(grey), style.MaxWidth(260), style.TextAlign(style.Center))
				}
			}
		})
	})
}

// toApp maps a point on the surface element el to the app's screen, in
// DIPs: the surface shows the screen the app was told, scaled to el.
func (s *session) toApp(el ui.Element, x, y float32) (float32, float32) {
	tw, th := s.told.w, s.told.h
	if tw <= 0 || th <= 0 {
		tw, th = s.lastSize.w, s.lastSize.h
	}
	d := el.Size().Peek()
	if tw <= 0 || th <= 0 || d.Width <= 0 || d.Height <= 0 {
		return x, y
	}
	return x * tw / d.Width, y * th / d.Height
}

// forwardPointer sends the primary button's presses, moves and releases on
// the surface el to the app, in its DIPs.
func (a *App) forwardPointer(s *session, el ui.Element, ev ui.PointerEvent) {
	proc := s.proc
	if proc == nil || !s.live() {
		return
	}
	x, y := s.toApp(el, ev.X, ev.Y)
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		s.pressing = true
		proc.SendPointer(winapk.PointerDown, x, y)
	case ui.PointerMove:
		if s.pressing {
			proc.SendPointer(winapk.PointerMove, x, y)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if !s.pressing {
			return
		}
		s.pressing = false
		act := winapk.PointerUp
		if ev.Kind == ui.PointerCancel {
			act = winapk.PointerCancel
		}
		proc.SendPointer(act, x, y)
	}
}

// forwardScroll sends the wheel over the surface el to the app, in notches.
// Returns: whether it went to the app.
func (a *App) forwardScroll(s *session, el ui.Element, ev ui.ScrollEvent) bool {
	proc := s.proc
	if proc == nil || !s.live() {
		return false
	}
	x, y := s.toApp(el, ev.X, ev.Y)
	dx, dy := ev.Distance()
	// MyGo's positive DY moves the content down; Android's positive wheel
	// scrolls up.
	proc.SendWheel(x, y, -dx/40, -dy/40)
	return true
}

// forwardKey sends a navigation or editing key, or a key with Ctrl or Alt,
// to the app as a Windows virtual key; printable keys come as text
// (surfaceText) so that input methods work without typing twice.
// Returns: whether it went to the app.
func (a *App) forwardKey(s *session, ev ui.KeyEvent, down bool) bool {
	proc := s.proc
	if proc == nil || !s.live() {
		return false
	}
	vk, navOnly := winVK(ev.Key)
	if vk == 0 || (!navOnly && ev.Mods&(ui.Ctrl|ui.Alt) == 0) {
		return false
	}
	meta := 0
	if ev.Mods&ui.Shift != 0 {
		meta |= 0x1
	}
	if ev.Mods&ui.Ctrl != 0 {
		meta |= 0x1000
	}
	proc.SendKey(down, vk, 0, meta)
	return true
}

// surfaceText takes the text typed, or composed with an input method, on an
// app's surface to the app. The app edits its own fields, so it keeps no
// text: what is committed goes, what is still composed stays with the
// input method.
type surfaceText struct {
	s  *session
	el ui.Element
}

// InsertText sends committed text to the app.
func (t *surfaceText) InsertText(text string, _ bool, _, _ int) {
	if proc := t.s.proc; proc != nil && t.s.live() && text != "" {
		proc.SendText(text)
	}
}

// Compose leaves what an input method composes with it until committed.
func (t *surfaceText) Compose(string, int, bool, int, int) {}

// EndComposition has nothing to drop.
func (t *surfaceText) EndComposition() {}

// TextInputState puts input methods' windows at the surface's top-left
// corner: where the app's field is, the app alone knows.
func (t *surfaceText) TextInputState() ui.TextInputState {
	r := t.el.Bounds()
	return ui.TextInputState{Caret: ui.Rect{X: r.X + 8, Y: r.Y + 8, W: 1, H: 18}}
}

// winVK maps ui.Key to a Win32 virtual-key code and reports whether the key is
// non-printable navigation/editing rather than ordinary text.
func winVK(k ui.Key) (vk int, navOnly bool) {
	switch k {
	case ui.KeyEnter:
		return 0x0D, true
	case ui.KeyBackspace:
		return 0x08, true
	case ui.KeyDelete:
		return 0x2E, true
	case ui.KeyTab:
		return 0x09, true
	case ui.KeyUp:
		return 0x26, true
	case ui.KeyDown:
		return 0x28, true
	case ui.KeyLeft:
		return 0x25, true
	case ui.KeyRight:
		return 0x27, true
	case ui.KeyHome:
		return 0x24, true
	case ui.KeyEnd:
		return 0x23, true
	case ui.KeySpace:
		return 0x20, false
	}
	if k >= ui.KeyA && k <= ui.KeyZ {
		return int('A') + int(k-ui.KeyA), false
	}
	if k >= ui.Key0 && k <= ui.Key9 {
		return int('0') + int(k-ui.Key0), false
	}
	return 0, false
}

// failedView is an app that couldn't start, in plain words; the category
// shows only in Diagnostics (design/StartFailed.html).
// Notes: made in a Dynamic that follows the model.
func (a *App) failedView(s *session, e *entry, own bool) {
	p := pal()
	// reopen starts the app again where it failed: its window is replaced by
	// a new one, its pane by a new pane, or its runtime window is relaunched.
	reopen := func() {
		delete(a.open, e.ID)
		switch {
		case s.runtimeWin:
			a.removeTab(appTab(e.ID))
			a.launchAs(e, modeRuntimeWindow, false)
		case own && s.win != nil:
			w := s.win
			s.win = nil
			a.launchAs(e, modeWindow, false)
			w.Close()
		default:
			a.removeTab(appTab(e.ID))
			a.launchAs(e, modePane, false)
		}
	}
	settings := a.act(func() {
		a.openDetails(e.ID)
		if own {
			a.Focus()
		}
	})
	card := func(icon *ui.SVG, iconColor style.Color, title, hint string, actions func()) {
		ui.Row().Style(style.Width(480), style.MaxWidth(style.Percent(100)), style.Margin(28, 0, 0, 0), style.Padding(14, 16), style.Gap(12), style.Radius(radiusCard), style.Background(p.pane), style.BorderWidth(1), style.BorderColor(p.border)).Children(func() {
			ui.Icon(icon).Style(style.FontSize(18), style.TextColor(iconColor))
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
				ui.Text(title).Style(style.FontWeight(600))
				muted(hint, 13).Style(style.Wrap(true))
				ui.Row().Style(style.Gap(8), style.Wrap(true)).Children(actions)
			})
		})
	}
	words := failedWords(s.state.Category)
	artFix := ""
	if s.vm == winapk.VMART {
		switch {
		case !a.report.ArtReady() || s.state.Category == "DEPENDENCY_MISSING":
			words = L.FailedARTMissing()
			artFix = "missing"
		case s.state.Category == "APK_UNSUPPORTED" && len(e.APK.NativeLibs) > 0 && e.APK.Verdict != winapk.Unsupported && s.native == winapk.NativeOff:
			words = L.FailedARTNeedNative()
			artFix = "native"
		case s.state.Category == "APK_UNSUPPORTED" && s.reqGfx == "vulkan":
			words = L.FailedARTVulkan()
			artFix = "d3d11"
		case s.state.Category == "APK_UNSUPPORTED" && s.native == winapk.NativeRestricted && s.profile == winapk.N0:
			words = L.FailedARTProfileN0()
			artFix = "profile"
		default:
			words = L.FailedART()
		}
	}
	ui.Column().Key("failed-"+e.ID).Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.stage), style.Align(style.Center), style.Padding(64, 24, 20, 24)).Children(func() {
		ui.Column().Style(style.MaxWidth(420), style.Align(style.Center), style.Gap(12)).Children(func() {
			ui.Box().Style(style.Width(56), style.Height(56), style.NoShrink(true), style.Radius(28), style.Background(p.dangerBg), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(icCircleX).Style(style.FontSize(22), style.TextColor(p.danger))
			})
			ui.Text(L.FailedTitle(e.APK.Label)).Style(style.FontSize(20), style.FontWeight(600), style.TextAlign(style.Center))
			muted(words+" "+L.FailedSafe(), fontBody).Style(style.TextAlign(style.Center), style.Wrap(true))
			ui.Row().Style(style.Gap(8), style.Margin(6, 0, 0, 0)).Children(func() {
				primary("retry-"+e.ID, L.TryAgain(), nil).OnClick(a.act(reopen))
				button("faillog-"+e.ID, L.ShowDetails(), nil).OnClick(a.act(func() {
					a.diag.page, a.diag.app = 1, e.ID
					a.showTab(tabDiag, false)
					if own {
						a.Focus()
					}
				}))
			})
		})
		switch {
		case s.vm == winapk.VMART && artFix == "native":
			card(icChip, p.accentText, L.TryARTFixTitle(), L.TryARTNativeHint(), func() {
				primary("failartn2-"+e.ID, L.EnableARTN2Retry(), nil).OnClick(a.act(func() {
					e.Native = winapk.NativeRestricted
					e.Profile = maxProfile(winapk.N2, e.APK.Profile)
					if e.Graphics == "vulkan" {
						e.Graphics = "d3d11"
					}
					a.saveLibrary()
					reopen()
				}))
				button("failjvm-"+e.ID, L.UseJavaRetry(), nil).OnClick(a.act(func() {
					e.VM = ""
					a.saveLibrary()
					reopen()
				}))
			})
		case s.vm == winapk.VMART && artFix == "d3d11":
			card(icCube, p.accentText, L.TryARTFixTitle(), L.TryARTD3D11Hint(), func() {
				primary("failartd3d-"+e.ID, L.UseD3D11ARTRetry(), nil).OnClick(a.act(func() {
					e.Graphics = "d3d11"
					a.saveLibrary()
					reopen()
				}))
				button("failjvm-"+e.ID, L.UseJavaRetry(), nil).OnClick(a.act(func() {
					e.VM = ""
					a.saveLibrary()
					reopen()
				}))
			})
		case s.vm == winapk.VMART && artFix == "profile":
			card(icChip, p.accentText, L.TryARTFixTitle(), L.TryARTProfileHint(), func() {
				primary("failartprof-"+e.ID, L.UseN2ARTRetry(), nil).OnClick(a.act(func() {
					e.Profile = winapk.N2
					if e.Graphics == "vulkan" {
						e.Graphics = "d3d11"
					}
					a.saveLibrary()
					reopen()
				}))
				button("failjvm-"+e.ID, L.UseJavaRetry(), nil).OnClick(a.act(func() {
					e.VM = ""
					a.saveLibrary()
					reopen()
				}))
			})
		case s.vm == winapk.VMART:
			card(icCode, p.muted, L.TryJava(), L.TryJavaHint(), func() {
				primary("failjvm-"+e.ID, L.UseJavaRetry(), nil).OnClick(a.act(func() {
					e.VM = ""
					a.saveLibrary()
					reopen()
				}))
				if artFix == "missing" {
					button("faildiag-"+e.ID, L.Diagnostics(), nil).OnClick(a.act(func() {
						a.diag.page = 0
						a.showTab(tabDiag, false)
						if own {
							a.Focus()
						}
					}))
				} else {
					button("failset-"+e.ID, L.OpenItsSettings(), nil).OnClick(settings)
				}
			})
		case e.Native == winapk.NativeRestricted:
			card(icInfo, p.muted, L.TryNativeOff(), L.TryNativeOffHint(), func() {
				if a.profile(e) != winapk.N2 {
					primary("failn2-"+e.ID, L.SwitchProfileN2Retry(), nil).OnClick(a.act(func() {
						e.Profile = winapk.N2
						a.saveLibrary()
						reopen()
					}))
				}
				button("failset-"+e.ID, L.OpenItsSettings(), nil).OnClick(settings)
			})
		case s.state.Category == "GUEST_NATIVE_DISABLED" && len(e.APK.NativeLibs) > 0 && e.APK.Verdict != winapk.Unsupported:
			card(icChip, p.accentText, L.TryNativeRestricted(), L.TryNativeRestrictedHint(), func() {
				primary("failn2-"+e.ID, L.SwitchProfileN2Retry(), nil).OnClick(a.act(func() {
					e.Native = winapk.NativeRestricted
					e.Profile = maxProfile(winapk.N2, e.APK.Profile)
					a.saveLibrary()
					reopen()
				}))
				button("failset-"+e.ID, L.OpenItsSettings(), nil).OnClick(settings)
			})
		}
		ui.Spacer()
		if !own {
			muted(L.OtherAppsRunning(), fontSmall)
		}
	})
}

// failedWords says what a failure's category means for the person.
func failedWords(category string) string {
	switch category {
	case "GUEST_NATIVE_DISABLED":
		return L.FailedNativeDisabled()
	case "GUEST_SYMBOL_UNRESOLVED", "ELF_RELOCATION_UNSUPPORTED", "GUEST_ABI_UNSUPPORTED":
		return L.FailedNative()
	case "GRAPHICS_CAPABILITY_MISSING":
		return L.FailedGraphics()
	case "APK_UNSUPPORTED", "HOST_ARCH_UNSUPPORTED":
		return L.FailedUnsupported()
	case "DEPENDENCY_MISSING":
		return L.FailedMissing()
	}
	return L.FailedOther()
}

// newAppWindow shows an app in a window of its own: one app, no sidebar,
// never split; closing it stops the app.
func (a *App) newAppWindow(s *session) {
	e := a.entry(s.id)
	if e == nil {
		return
	}
	id := s.id
	cw, ch := ownSize(e, s.rotated)
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: e.APK.Label, Width: cw, Height: ch, UseContentSize: true, MinWidth: paneMinW, MinHeight: paneMinH,
		TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true,
		Content: ui.View(func() { a.appWindowView(id) }),
	})
	w.OnClose(func(*mygo.CloseEvent) {
		if cur := a.open[id]; cur != nil && cur.win == w {
			cur.win = nil
			a.stopApp(id, false)
			delete(a.open, id)
			a.touch()
		}
	})
	if len(e.APK.Icon) == 0 || w.SetIcon(e.APK.Icon) != nil {
		_ = w.SetIcon(logoPNG)
	}
	s.win = w
	a.setView(s)
	w.Show()
	w.Focus()
}

// appWindowView is an app's window of its own: a header with its icon and
// name, Back, Rotate, Back to the main window, ⋯ and the window's buttons;
// its surface fills the rest. Narrower than 460 points, Back to the main
// window goes into ⋯.
func (a *App) appWindowView(id string) {
	applyTheme()
	p := pal()
	ui.Shortcut(0, ui.KeyEscape, func() {
		if s := a.open[id]; s != nil && s.live() {
			a.back(s)
		}
	})
	ui.Column().Key("own").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.pane), style.TextColor(p.text), style.FontSize(fontBody)).Children(func() {
		ui.DynamicOn(func() *session { a.rev.Get(); return a.open[id] }, func(s *session) {
			e := a.entry(id)
			if s == nil || e == nil {
				return
			}
			head := ui.Row().Key("own-head").Style(style.Height(headerH), style.NoShrink(true), style.Width(style.Fill), style.Padding(0, 6, 0, 10), style.Gap(4), style.Align(style.Center), style.BorderColor(p.border), style.BorderWidth(0, 0, 1, 0))
			fold := ui.NewMemo(func() bool {
				w := head.Size().Get().Width
				if w <= 0 {
					cw, _ := ownSize(e, s.rotated)
					w = float32(cw)
				}
				return w < 460
			})
			head.Children(func() {
				ui.Dynamic(func() {
					a.rev.Get()
					fold := fold.Get()
					ui.Row().Style(style.Gap(8), style.Align(style.Center), style.Grow(1), style.Shrink(1), style.MinWidth(48), style.Height(style.Fill), style.Overflow(style.Clip)).DragWindow().Children(func() {
						appIcon(e, 22)
						ui.Text(e.APK.Label).Style(style.FontWeight(600), style.Ellipsis("…"), style.MaxLines(1), style.Shrink(1), style.MinWidth(0))
					})
					iconButton("own-back", icBack, L.Back()).Disabled(!s.live()).OnClick(func() {
						a.back(s)
					})
					iconButton("own-rot", icRotate, L.Rotate()).Disabled(e.Screen == 2).OnClick(a.act(func() {
						a.rotate(s, e)
					}))
					if !fold {
						iconButton("own-pane", icDockIn, L.BackToMain()).Tooltip(L.BackToMainHint()).OnClick(a.act(func() {
							a.toPane(id)
						}))
					}
					iconButton("own-more", icMore, L.More()).Menu(func(m *ui.Menu) {
						if fold {
							m.Item(L.BackToMain()).Icon(miDockIn).Subtitle(L.BackToMainHint()).OnClick(a.act(func() {
								a.toPane(id)
							}))
							m.Separator()
						}
						a.appMenuItems(m, e)
					})
					windowButtons("own-win", s.win)
				})
			})
			a.appBody(id, true)
		})
	})
}
