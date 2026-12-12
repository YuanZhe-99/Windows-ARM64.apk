package gui

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Windows-ARM64.apk/internal/winapk"
	L "github.com/YuanZhe-99/Windows-ARM64.apk/locales"
)

// homeView is Home: the library, or an app's Details over it.
func (a *App) homeView() {
	ui.DynamicOn(func() bool { a.rev.Get(); return a.details.open && a.entry(a.details.id) != nil }, func(details bool) {
		if details {
			a.detailsView()
			return
		}
		a.libraryView()
	})
}

// libraryView is Home's library: Apps with Check this PC and Add APK…,
// search, All or Open, then one row per app; empty, a place to drop an APK
// and what runs on this PC today. A dropped APK opens Add an app.
func (a *App) libraryView() {
	p := pal()
	over := ui.NewSignal(false)
	body := ui.Column().Key("home").Style(style.Width(style.Fill), style.Height(style.Fill)).
		OnFileDragOver(over.Set).
		OnFileDrop(func(files []string) {
			if apk := firstAPK(files); apk != "" {
				a.inspect(apk)
				a.touch()
			}
		})
	body.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(18, 24, 10, 24), style.Gap(8), style.NoShrink(true)).Children(func() {
			ui.Text(L.HomeApps()).Style(style.FontSize(fontTitle), style.FontWeight(600), style.Grow(1)).Level(1)
			button("home-check", L.CheckThisPC(), nil).OnClick(a.act(func() {
				a.showTab(tabDiag, false)
				a.check()
			}))
			primary("home-add", L.AddAPK(), icPlus).OnClick(a.chooseAPK)
		})
		ui.DynamicOn(func() bool { a.rev.Get(); return len(a.library) == 0 }, func(empty bool) {
			if empty {
				a.emptyHome(over)
				return
			}
			ui.Row().Style(style.Width(style.Fill), style.Padding(0, 24, 10, 24), style.Gap(10), style.NoShrink(true)).Children(func() {
				ui.SearchField(a.homeQuery).Placeholder(L.SearchApps()).Key("home-search").Style(style.Width(260))
				ui.Segmented(a.homeFilter, L.FilterAll(), L.FilterOpen()).Key("home-filter").Label(L.FilterLabel())
				ui.Spacer()
				muted(func() string { a.rev.Get(); return L.AppsCount(len(a.library)) }, 13)
			})
			ui.ScrollView().Key("home-list").Style(style.Grow(1), style.Width(style.Fill), style.Padding(0, 24, 16, 24), style.Gap(0),
				style.Background(func() style.Color {
					if over.Get() {
						return p.tint.Alpha(0.5)
					}
					return style.Transparent
				})).Children(func() {
				ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Overflow(style.Clip)).Children(func() {
					ui.Dynamic(func() {
						a.rev.Get()
						q := strings.ToLower(strings.TrimSpace(a.homeQuery.Get()))
						openOnly := a.homeFilter.Get() == 1
						n := 0
						for _, e := range a.library {
							if s := a.open[e.ID]; openOnly && (s == nil || !s.live()) {
								continue
							}
							if q != "" && !strings.Contains(strings.ToLower(e.APK.Label+" "+e.APK.Package), q) {
								continue
							}
							a.appRow(e, n > 0)
							n++
						}
						if n == 0 {
							muted(L.NoAppsFound(), 13).Style(style.Padding(16))
						}
					})
				})
				muted(L.HomeFoot(), 13).Style(style.Margin(12, 0, 0, 0), style.Wrap(true))
			})
		})
	})
}

// fileExt is a path's extension with its dot.
func fileExt(path string) string {
	if i := strings.LastIndexByte(path, '.'); i >= 0 {
		return path[i:]
	}
	return ""
}

// emptyHome is Home with no apps: drop or choose an APK, and what runs on
// this PC today (design/LibraryEmpty.html). over tells while files are
// dragged over Home.
func (a *App) emptyHome(over *ui.Signal[bool]) {
	p := pal()
	ui.ScrollView().Key("home-empty").Style(style.Grow(1), style.Width(style.Fill), style.Padding(8, 24, 24, 24), style.Gap(20)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(36, 24), style.Gap(10), style.Align(style.Center), style.Radius(radiusCard), style.BorderWidth(2), style.BorderStyle(style.Dashed),
			style.BorderColor(func() style.Color {
				if over.Get() {
					return p.accent
				}
				return p.border
			}),
			style.Background(func() style.Color {
				if over.Get() {
					return p.tint
				}
				return style.Transparent
			})).Children(func() {
			tile(icApk, 44, p.tint, p.accentText)
			ui.Text(L.EmptyTitle()).Style(style.FontSize(18), style.FontWeight(600))
			muted(L.EmptyBody(), fontBody).Style(style.Wrap(true), style.MaxWidth(480), style.TextAlign(style.Center))
			primary("empty-choose", L.ChooseAPK(), nil).OnClick(a.chooseAPK)
		})
		sectionTitle(L.RunsToday())
		ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Overflow(style.Clip)).Children(func() {
			ui.Dynamic(func() {
				a.rev.Get()
				for i, f := range a.todayRows() {
					ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Padding(12, 16), style.BorderColor(p.hover), style.BorderWidth(min(float32(i), 1), 0, 0, 0)).Children(func() {
						tile(f.icon, 32, p.hover, p.text)
						ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
							ui.Text(f.title).Style(style.FontWeight(600))
							muted(f.hint, 13).Style(style.Wrap(true))
						})
						chip(f.word, f.tone)
					})
				}
			})
		})
		muted(L.TrustNote(), 13).Style(style.Wrap(true))
		link("empty-diag", L.SeeFullCheck()).OnClick(a.act(func() {
			a.showTab(tabDiag, false)
		}))
	})
}

// todayRow is a line of What runs on this PC today.
type todayRow struct {
	icon              *ui.SVG
	title, hint, word string
	tone              tone
}

// todayRows put doctor's features into the design's four lines.
func (a *App) todayRows() []todayRow {
	lv := func(id string) winapk.Level {
		for _, f := range a.report.Features {
			if f.ID == id {
				return f.Level
			}
		}
		return winapk.Unavailable
	}
	word := func(l winapk.Level) (string, tone) {
		switch l {
		case winapk.Works:
			return L.LevelWorks(), toneGood
		case winapk.Experimental:
			return L.LevelExperimental(), toneWarn
		}
		return L.LevelNotYet(), toneNeutral
	}
	java := winapk.Unavailable
	if a.report.Ready() {
		java = lv("java")
	}
	art := winapk.Unavailable
	if a.report.ArtReady() {
		art = lv("art")
		if art == winapk.Unavailable {
			art = winapk.Experimental
		}
	}
	native := lv("native-n0")
	rows := []todayRow{
		{icJava, L.TodayJava(), L.TodayJavaHint(), "", 0},
		{icCode, L.TodayART(), L.TodayARTHint(), "", 0},
		{icChip, L.TodayNative(), L.TodayNativeHint(), "", 0},
		{icCube, L.TodayGLES(), L.TodayGLESHint(), "", 0},
		{icMonitor, L.TodayVulkan(), L.TodayVulkanHint(), "", 0},
	}
	for i, l := range []winapk.Level{java, art, native, lv("gles"), lv("vulkan")} {
		rows[i].word, rows[i].tone = word(l)
	}
	if a.managedOnly() {
		rows[1].hint = L.X64Managed()
		rows[2].hint = L.X64NativeHint()
	}
	return rows
}

// appRow is an app on Home: its icon and label, what it is and how it
// opens, a chip where something is limited, its state, and Open with ▾ —
// Details where it can't run here. Right-click opens its menu.
// Notes: made in a Dynamic that follows the model.
func (a *App) appRow(e *entry, border bool) {
	p := pal()
	s := a.open[e.ID]
	live := s != nil && s.live()
	bw := float32(0)
	if border {
		bw = 1
	}
	row := ui.Row().Key("row-"+e.ID).Style(style.Width(style.Fill), style.Gap(14), style.Padding(12, 16), style.Align(style.Center),
		style.BorderWidth(bw, 0, 0, 0), style.BorderColor(p.hover), style.Hover(style.Background(p.subtle)))
	row.ContextMenu(func(m *ui.Menu) { a.rowMenu(m, e) })
	row.Children(func() {
		appIcon(e, 36)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(e.APK.Label).Style(style.FontWeight(600), style.Ellipsis("…"), style.MaxLines(1))
			muted(a.appLine(e), 13).Style(style.Ellipsis("…"), style.MaxLines(1))
		})
		if word, t, ok := a.appChip(e); ok {
			chip(word, t)
		}
		state := L.StateStopped()
		if s != nil {
			state = stateWords(s, false, e, a)
		}
		ui.Row().Style(style.Gap(6), style.Align(style.Center), style.MinWidth(100), style.NoShrink(true)).Children(func() {
			if live {
				dot(p.success)
				ui.Text(state).Style(style.FontSize(13), style.TextColor(p.success), style.NoWrap(true))
			} else if s != nil && s.state.Phase == winapk.Failed {
				ui.Text(state).Style(style.FontSize(13), style.TextColor(p.danger), style.NoWrap(true))
			} else {
				muted(state, 13).Style(style.NoWrap(true))
			}
		})
		switch {
		case a.missing[e.APK.Path] && !live:
			button("locate-"+e.ID, L.Locate(), nil).OnClick(func() {
				a.locate(e)
			})
		case !e.runnable():
			button("details-"+e.ID, L.Details(), nil).OnClick(a.act(func() {
				a.openDetails(e.ID)
			}))
		case live:
			a.showButton(e)
		default:
			a.openButton(e)
		}
	})
}

// showButton is the split button for an already-open app: Show and ▾.
func (a *App) showButton(e *entry) {
	p := pal()
	ui.Row().Style(style.NoShrink(true)).Children(func() {
		ui.ButtonBase().Key("show-"+e.ID).Label(L.Show()).
			Style(style.Height(32), style.Padding(0, 12), style.Radius(radiusCtl), style.BorderWidth(1), style.BorderColor(p.border), style.Background(p.pane), style.Hover(style.Background(p.hover))).
			OnClick(a.act(func() { a.reveal(e.ID) })).
			Children(func() {
				ui.Text(L.Show()).Style(style.TextColor(p.text), style.NoWrap(true))
			})
		ui.ButtonBase().Key("show-more-"+e.ID).Label(L.More()).
			Style(style.Width(28), style.Height(32), style.Radius(radiusCtl), style.Margin(0, 0, 0, 1), style.BorderWidth(1), style.BorderColor(p.border), style.Background(p.pane), style.Align(style.Center), style.Justify(style.Center), style.Hover(style.Background(p.hover))).
			Menu(func(m *ui.Menu) { a.rowMenu(m, e) }).
			Children(func() {
				ui.Icon(icChevron).Style(style.FontSize(14), style.TextColor(p.text))
			})
	})
}

// openButton is the split button: Open (the app's default way) and ▾,
// which offers the other ways once. Without a Java runtime both are
// disabled, Open saying why.
func (a *App) openButton(e *entry) {
	p := pal()
	ready := a.report.ReadyFor(e.VM)
	ui.Row().Style(style.NoShrink(true)).Children(func() {
		mode := e.defaultMode()
		label := L.OpenAsPane()
		switch mode {
		case modeWindow:
			label = L.OpenInWindow()
		case modeRuntimeWindow:
			label = L.OpenInRuntimeWindow()
		}
		b := ui.ButtonBase().Key("open-"+e.ID).Label(label).Disabled(!ready).
			Style(style.Height(32), style.Padding(0, 12), style.Radius(radiusCtl), style.Background(p.accent)).
			OnClick(a.act(func() { a.launchAs(e, mode, false) })).
			Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Icon(icPlay).Style(style.FontSize(12), style.TextColor(p.onAccent))
					ui.Text(L.Open()).Style(style.FontWeight(600), style.TextColor(p.onAccent), style.NoWrap(true))
				})
			})
		if !ready {
			if e.VM == winapk.VMART {
				b.Tooltip(L.ARTUnavailableNote())
			} else {
				b.Tooltip(L.OpenNeedsJava())
			}
		}
		ui.ButtonBase().Key("open-more-"+e.ID).Label(L.OpenOtherWays()).Disabled(!ready).
			Style(style.Width(28), style.Height(32), style.Radius(radiusCtl), style.Margin(0, 0, 0, 1), style.Background(p.accent), style.Align(style.Center), style.Justify(style.Center)).
			Menu(func(m *ui.Menu) { a.openItems(m, e) }).
			Children(func() {
				ui.Icon(icChevron).Style(style.FontSize(14), style.TextColor(p.onAccent))
			})
	})
}

// openItems are the ways to open an app just this once, then Change how
// it opens… (design/OpenMenu.html).
func (a *App) openItems(m *ui.Menu, e *entry) {
	def := e.defaultMode()
	pane := m.Item(L.OpenAsPane()).Icon(miPane).Subtitle(L.OpenAsPaneSub()).OnClick(a.act(func() {
		a.launchAs(e, modePane, false)
	}))
	if def == modePane {
		pane.Trailing(L.Default())
	}
	m.Item(L.OpenBeside()).Icon(miSplitR).Subtitle(L.OpenBesideSub()).OnClick(a.act(func() {
		a.launchAs(e, modePane, true)
	}))
	win := m.Item(L.OpenInWindow()).Icon(miWindow).Subtitle(L.OpenInWindowSub()).OnClick(a.act(func() {
		a.launchAs(e, modeWindow, false)
	}))
	if def == modeWindow {
		win.Trailing(L.Default())
	}
	rtWin := m.Item(L.OpenInRuntimeWindow()).Icon(miWindow).Subtitle(L.OpenInRuntimeWindowSub()).OnClick(a.act(func() {
		a.launchAs(e, modeRuntimeWindow, false)
	}))
	if def == modeRuntimeWindow {
		rtWin.Trailing(L.Default())
	}
	m.Separator()
	m.Item(L.ChangeHowOpens(e.APK.Label)).Icon(miGear).OnClick(a.act(func() {
		a.openDetails(e.ID)
	}))
}

// rowMenu is an app's menu on Home (design/ContextMenu.html).
func (a *App) rowMenu(m *ui.Menu, e *entry) {
	s := a.open[e.ID]
	switch {
	case s != nil && s.live() && s.runtimeWin:
		m.Item(L.ShowWindow()).Icon(miWindow).Trailing("Enter").OnClick(a.act(func() {
			a.reveal(e.ID)
		}))
	case s != nil && s.live() && s.win != nil:
		m.Item(L.ShowWindow()).Icon(miWindow).Trailing("Enter").OnClick(a.act(func() {
			a.reveal(e.ID)
		}))
		m.Item(L.BackToMain()).Icon(miDockIn).Trailing(L.AsPane()).OnClick(a.act(func() {
			a.toPane(e.ID)
		}))
		m.Item(L.OpenBeside()).Icon(miSplitR).OnClick(a.act(func() {
			a.toPane(e.ID)
			if a.cur != nil {
				a.splitWith(a.cur.focus, appTab(e.ID), true)
			}
		}))
	case s != nil && s.live():
		m.Item(L.Show()).Icon(miPane).Trailing("Enter").OnClick(a.act(func() {
			a.reveal(e.ID)
		}))
		m.Item(L.OpenInOwnWindow()).Icon(miWindow).OnClick(a.act(func() {
			a.toWindow(e.ID)
		}))
	case e.runnable():
		ready := a.report.ReadyFor(e.VM)
		m.Item(L.OpenAsPane()).Icon(miPane).Disabled(!ready).OnClick(a.act(func() {
			a.launchAs(e, modePane, false)
		}))
		m.Item(L.OpenBeside()).Icon(miSplitR).Disabled(!ready).OnClick(a.act(func() {
			a.launchAs(e, modePane, true)
		}))
		m.Item(L.OpenInWindow()).Icon(miWindow).Disabled(!ready).OnClick(a.act(func() {
			a.launchAs(e, modeWindow, false)
		}))
		m.Item(L.OpenInRuntimeWindow()).Icon(miWindow).Disabled(!ready).OnClick(a.act(func() {
			a.launchAs(e, modeRuntimeWindow, false)
		}))
	}
	if s != nil && s.live() {
		m.Separator()
		m.Item(L.Stop()).Icon(miStop).OnClick(a.act(func() {
			a.stopApp(e.ID, false)
		}))
	}
	m.Separator()
	a.appMenuItems(m, e)
	if !strings.HasPrefix(e.APK.Path, "sample:") && !a.missing[e.APK.Path] {
		m.Item(L.OpenFolder()).Icon(miFolder).OnClick(func() {
			a.async(func() { mygo.Shell.ShowItemInFolder(e.APK.Path) })
		})
	}
	m.Separator()
	m.Item(L.RemoveFromLibrary()).Icon(miTrash).Danger().OnClick(a.act(func() {
		a.openRemoveConfirm(e.ID)
	}))
}

// appLine says what an app is and how it opens.
func (a *App) appLine(e *entry) string {
	switch e.APK.Verdict {
	case winapk.NotYet:
		if a.managedOnly() && len(e.APK.NativeLibs) > 0 {
			return L.X64NativeUnavailable()
		}
		return L.LineNeedsVulkan()
	case winapk.Unsupported:
		return L.LineOnly32()
	}
	what := L.JavaOnly()
	if len(e.APK.NativeLibs) > 0 {
		what = L.JavaAndNative()
	}
	if e.APK.GLES {
		what += " · OpenGL ES"
	}
	if e.VM == winapk.VMART {
		what += " · ART"
	}
	how := L.OpensAsPane()
	switch e.defaultMode() {
	case modeWindow:
		how = L.OpensInWindow()
	case modeRuntimeWindow:
		how = L.OpensInRuntimeWindow()
	}
	return what + " · " + how
}

// appChip is the chip of an app whose running is limited here.
func (a *App) appChip(e *entry) (string, tone, bool) {
	switch {
	case a.missing[e.APK.Path]:
		return L.FileMissing(), toneBad, true
	case e.APK.Verdict == winapk.NotYet:
		return L.CantRunYet(), toneWarn, true
	case e.APK.Verdict == winapk.Unsupported:
		return L.NotSupported(), toneBad, true
	case len(e.APK.NativeLibs) == 0:
		return "", 0, false
	case e.Native == winapk.NativeRestricted:
		return L.NativeCodeProfile(string(a.profile(e))), toneWarn, true
	}
	return L.NativeOffChip(), toneNeutral, true
}

// installState is getting Windows-ARM64.apk's own Java runtime.
type installState struct {
	running, shown bool
	step           winapk.InstallStep
	frac           float64
	failed         bool
	cancel         context.CancelFunc
}

var vcRedistURL = "https://aka.ms/vs/17/release/vc_redist." + winapk.HostArch() + ".exe"

// runtimeCard shows an actionable banner above the panes when the native
// runtime itself could not start (for example missing ARM64 Visual C++
// Redistributable DLLs).
func (a *App) runtimeCard() {
	p := pal()
	ui.DynamicOn(func() int {
		a.rev.Get()
		switch {
		case a.runtimeErr == "":
			return 0
		case a.vcRedistMissing:
			return 2
		case a.hostMismatch:
			return 3
		default:
			return 1
		}
	}, func(mode int) {
		if mode == 0 {
			return
		}
		vc := mode == 2
		title, body := L.RuntimeErrorTitle(), L.RuntimeErrorBody()
		if vc {
			title, body = L.VCRedistTitle(), L.VCRedistBody(arch(true))
		} else if mode == 3 {
			body = L.HostMismatch()
		}
		ui.Column().Key("runtime-card").Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(0, 0, margin, 0)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Padding(14, 18), style.Radius(radiusCard), style.Background(p.dangerBg), style.BorderWidth(1), style.BorderColor(p.dangerBorder), style.Align(style.Center)).Children(func() {
				tile(icWarn, 36, p.pane, p.danger)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Text(title).Style(style.FontWeight(600), style.TextColor(p.danger))
					muted(body, 13).Style(style.Wrap(true))
				})
				button("rt-recheck", L.CheckAgain(), nil).OnClick(a.act(a.check))
				if vc {
					primary("rt-vcredist", L.VCRedistDownload(), icDownload).OnClick(func() {
						a.openURL(vcRedistURL)
					})
				} else {
					primary("rt-open-diag", L.Diagnostics(), nil).OnClick(a.act(func() {
						a.showTab(tabDiag, false)
					}))
				}
			})
		})
	})
}

// javaCard is the card above the panes while no Java runtime is found:
// what Windows-ARM64.apk would get and where, or how far getting it is.
func (a *App) javaCard() {
	p := pal()
	ui.DynamicOn(func() int {
		a.rev.Get()
		switch {
		case a.checked.IsZero() || a.runtimeErr != "" || a.report.Ready():
			return 0
		case a.install.running:
			return 2
		}
		return 1
	}, func(mode int) {
		if mode == 0 {
			return
		}
		running := mode == 2
		ui.Column().Key("java-card").Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(0, 0, margin, 0)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Padding(14, 18), style.Radius(radiusCard), style.Background(p.tint), style.BorderWidth(1), style.BorderColor(p.tintBorder), style.Align(style.Center)).Children(func() {
				tile(icJava, 36, p.pane, p.accentText)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
					ui.Text(L.JavaCardTitle()).Style(style.FontWeight(600), style.TextColor(p.accentText))
					if running {
						muted(func() string { a.rev.Get(); return installWords(a.install.step) }, 13)
						ui.ProgressBar(func() float64 { a.rev.Get(); return a.installFrac() }).Style(style.Width(style.Fill), style.MaxWidth(420))
						return
					}
					muted(L.JavaCardBody(arch(true)), 13).Style(style.Wrap(true))
				})
				if running {
					button("java-show", L.ShowProgress(), nil).OnClick(a.act(func() {
						a.install.shown = true
					}))
					return
				}
				button("java-folder", L.UseFolder(), nil).OnClick(a.chooseJavaFolder)
				primary("java-get", L.GetJava(), icDownload).OnClick(a.act(a.installJava))
			})
		})
	})
}

// installFrac is the whole of getting the runtime as one fraction: the
// download is most of it.
func (a *App) installFrac() float64 {
	switch a.install.step {
	case winapk.StepDownload:
		return 0.7 * a.install.frac
	case winapk.StepCheck:
		return 0.75
	case winapk.StepInstall:
		return 0.85
	case winapk.StepTest:
		return 0.95
	}
	return 1
}

// installWords says the step getting the runtime is at.
func installWords(s winapk.InstallStep) string {
	switch s {
	case winapk.StepCheck:
		return L.StepCheck()
	case winapk.StepInstall:
		return L.StepInstall()
	case winapk.StepTest:
		return L.StepTest()
	case winapk.StepDone:
		return L.StepDone()
	}
	return L.StepDownload(arch(true))
}

// installJava gets Windows-ARM64.apk's own Java runtime, showing the
// steps; doctor checks again after it.
// Notes: progress reaches the view at each step and each whole percent, not
// at every block downloaded.
func (a *App) installJava() {
	if a.install.running {
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.install = installState{running: true, shown: true, cancel: cancel}
	a.async(func() {
		lastStep, lastFrac := winapk.InstallStep(-1), -1.0
		err := a.rt.InstallJava(ctx, javaDir(), func(s winapk.InstallStep, f float64) {
			if s == lastStep && f-lastFrac < 0.01 && f < 1 {
				return
			}
			lastStep, lastFrac = s, f
			a.later(func() { a.install.step, a.install.frac = s, f })
		})
		a.later(func() {
			cancel()
			a.install.running, a.install.shown = false, false
			if err != nil && ctx.Err() == nil {
				a.install.failed = true
				a.setToast(L.JavaFailed())
				return
			}
			pr := a.prefs
			pr.JavaHome = ""
			a.setPrefs(pr)
			a.check()
		})
	})
}

// installDialog shows getting the runtime step by step (design/
// RuntimeInstall.html); Hide leaves the card's progress, Cancel stops it.
func (a *App) installDialog() {
	p := pal()
	ui.DialogBase(bind(a, &a.install.shown), func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(p.scrim))
		panel.Style(style.Width(520), style.Radius(radiusDlg), style.Background(p.pane), style.Overflow(style.Clip)).Label(L.GettingJava()).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(52), style.Padding(0, 12, 0, 20), style.Align(style.Center), style.BorderColor(p.border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text(L.GettingJava()).Style(style.FontSize(16), style.FontWeight(600), style.Grow(1)).Level(1)
				iconButton("install-x", icClose, L.Hide()).OnClick(a.act(func() {
					a.install.shown = false
				}))
			})
			ui.Column().Style(style.Width(style.Fill), style.Padding(20, 24), style.Gap(14)).Children(func() {
				ui.Dynamic(func() {
					a.rev.Get()
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
						ui.Text(installWords(a.install.step)).Style(style.FontWeight(600), style.Grow(1))
						if a.install.step == winapk.StepDownload {
							const estMB = 198
							done := int(a.install.frac * estMB)
							muted(L.DownloadMB(fmt.Sprintf("%d", done), fmt.Sprintf("%d", estMB)), fontSmall)
						}
					})
					ui.ProgressBar(a.installFrac()).Style(style.Width(style.Fill))
					steps := []struct {
						s           winapk.InstallStep
						title, hint string
					}{
						{winapk.StepDownload, L.StepDownloadTitle(), L.StepDownloadHint(arch(true))},
						{winapk.StepCheck, L.StepCheckTitle(), L.StepCheckHint()},
						{winapk.StepInstall, L.StepInstallTitle(), javaDir()},
						{winapk.StepTest, L.StepTestTitle(), ""},
					}
					ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Overflow(style.Clip)).Children(func() {
						for i, st := range steps {
							ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Padding(10, 14), style.BorderColor(p.hover), style.BorderWidth(min(float32(i), 1), 0, 0, 0)).Children(func() {
								ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
									ui.Text(st.title).Style(style.FontWeight(600))
									if st.hint != "" {
										muted(st.hint, fontSmall).Style(style.Wrap(true))
									}
								})
								switch {
								case st.s < a.install.step:
									chip(L.StepDoneChip(), toneGood)
								case st.s == a.install.step:
									chip(L.StepNow(), toneAccent)
								default:
									chip(L.StepNext(), toneNeutral)
								}
							})
						}
					})
				})
				muted(L.JavaPrivate(), 13).Style(style.Wrap(true))
			})
			ui.Row().Style(style.Width(style.Fill), style.Padding(12, 24), style.Gap(8), style.Background(p.subtle), style.BorderColor(p.border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
				ui.Spacer()
				button("install-cancel", L.Cancel(), nil).OnClick(a.act(func() {
					if a.install.cancel != nil {
						a.install.cancel()
						a.install.shown = false
					}
				}))
				primary("install-hide", L.Hide(), nil).OnClick(a.act(func() {
					a.install.shown = false
				}))
			})
		})
	})
}
