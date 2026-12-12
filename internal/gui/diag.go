package gui

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Windows-ARM64.apk/internal/winapk"
	L "github.com/YuanZhe-99/Windows-ARM64.apk/locales"
)

// diagState is the Diagnostics pane's page and the app whose log shows.
type diagState struct {
	page       int // 0 this PC, 1 app logs
	app        string
	run        int // the app's run shown, 0 the newest
	errorsOnly bool
}

// openDiagWindow moves Diagnostics out of its pane into a standalone window.
func (a *App) openDiagWindow() {
	a.removeTab(tabDiag)
	if a.diagWin != nil {
		a.diagWin.Show()
		a.diagWin.Focus()
		return
	}
	var w *mygo.Window
	w = mygo.NewWindow(mygo.WindowOptions{
		Title: L.Diagnostics() + " — Windows-ARM64.apk", Width: 980, Height: 720, MinWidth: 640, MinHeight: 480,
		TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true,
		Content: ui.View(func() {
			applyTheme()
			p := pal()
			ui.Column().Key("diag-own").Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.pane), style.TextColor(p.text), style.FontSize(fontBody)).Children(func() {
				ui.Row().Key("diag-own-head").Style(style.Height(headerH), style.NoShrink(true), style.Width(style.Fill), style.Padding(0, 6, 0, 12), style.Gap(8), style.Align(style.Center), style.BorderColor(p.border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
					tile(icPulse, 24, p.hover, p.text)
					ui.Text(L.Diagnostics()).Style(style.FontWeight(600), style.NoWrap(true))
					ui.Box().Style(style.Grow(1), style.Height(style.Fill)).DragWindow()
					iconButton("diag-dock", icDockIn, L.BackToMain()).OnClick(a.act(func() {
						dw := a.diagWin
						a.diagWin = nil
						a.showTab(tabDiag, false)
						if dw != nil {
							dw.Close()
						}
					}))
					windowButtons("diag-win", w)
				})
				a.diagView()
			})
		}),
	})
	w.OnClose(func(*mygo.CloseEvent) {
		if a.diagWin == w {
			a.diagWin = nil
		}
	})
	_ = w.SetIcon(logoPNG)
	a.diagWin = w
	w.Show()
	w.Focus()
}

// diagView is Diagnostics as a pane (design/Diagnostics.html,
// DiagnosticsLogs.html): this PC as doctor reports it, or an app's log with
// its error category. Only here may codes, paths and categories show.
func (a *App) diagView() {
	c := ui.Current()
	ui.Column().Key("diag").Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(14, 20, 10, 20), style.Gap(8), style.NoShrink(true), style.Align(style.Center)).Children(func() {
			ui.Segmented(bind(a, &a.diag.page), L.ThisPC(), L.AppLogs()).Key("diag-tabs").Label(L.Diagnostics())
			ui.Spacer()
			ui.Dynamic(func() {
				a.rev.Get()
				if a.diag.page == 0 {
					button("diag-check", L.CheckAgain(), icRotate).Disabled(a.checking).OnClick(a.act(a.check))
					button("diag-copy", L.CopyReport(), icDoc).OnClick(a.act(func() {
						c.WriteClipboard(string(a.reportJSON()))
						a.setToast(L.Copied())
					}))
					button("diag-save", L.SaveJSON(), nil).OnClick(a.saveReport)
					return
				}
				r := a.diagRun()
				button("diag-copylog", L.CopyLog(), icDoc).Disabled(r == nil).OnClick(a.act(func() {
					if r != nil {
						c.WriteClipboard(strings.Join(logLines(r.state.Log, a.diag.errorsOnly), "\n"))
						a.setToast(L.Copied())
					}
				}))
				button("diag-logdir", L.OpenLogFolder(), icFolder).OnClick(func() {
					dir := winapk.LogsDir(a.appDataDir())
					a.async(func() {
						_ = os.MkdirAll(dir, 0o700)
						_ = mygo.Shell.OpenPath(dir)
					})
				})
				button("diag-savelog", L.SaveLog(), nil).Disabled(r == nil).OnClick(func() {
					if r != nil {
						a.saveLog(r)
					}
				})
			})
		})
		ui.ScrollView().Key("diag-body").Style(style.Grow(1), style.Width(style.Fill), style.Padding(4, 20, 20, 20), style.Gap(14)).Children(func() {
			ui.Dynamic(func() {
				a.rev.Get()
				if a.diag.page == 0 {
					a.thisPC()
				} else {
					a.appLogs()
				}
			})
		})
	})
}

// reportJSON is the doctor report as the runtime wrote it, or as JSON of
// what the front end holds when there is no raw copy.
func (a *App) reportJSON() []byte {
	if len(a.report.RawJSON) > 0 {
		return a.report.RawJSON
	}
	b, _ := json.MarshalIndent(a.report, "", "  ")
	return b
}

// kv is a field of a report: its name and its value in the mono face.
func kv(name, value string) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Padding(2, 0), style.Align(style.Start)).Children(func() {
		muted(name, fontSmall).Style(style.Width(118), style.NoShrink(true))
		ui.Text(value).Style(style.Font(fontMono), style.FontSize(fontSmall), style.Grow(1)).Selectable()
	})
}

// diagCard is a titled card of fields with one or two chips.
func diagCard(title string, chips []struct {
	word string
	t    tone
}, body func()) ui.Element {
	p := pal()
	return ui.Column().Style(style.Width(style.Fill), style.Gap(6), style.Padding(14, 16), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Background(p.pane)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
			ui.Text(title).Style(style.FontWeight(600), style.Grow(1))
			for _, ch := range chips {
				if ch.word != "" {
					chip(ch.word, ch.t)
				}
			}
		})
		body()
	})
}

// thisPC renders the 3-column Diagnostics › This PC report (design/Diagnostics.html);
// narrower than 780 points, one column.
// Notes: made in a Dynamic that follows the model.
func (a *App) thisPC() {
	p := pal()
	r := a.report
	if a.checked.IsZero() {
		ui.Row().Style(style.Gap(10)).Children(func() {
			ui.Spinner()
			muted(L.StatusChecking(), fontBody)
		})
		return
	}
	if r.Demo {
		ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Padding(8, 12), style.Radius(radiusCtl), style.Background(p.subtle)).Children(func() {
			ui.Icon(icInfo).Style(style.FontSize(14), style.TextColor(p.muted))
			muted(L.DemoBanner(), fontSmall).Style(style.Wrap(true))
		})
	}
	if a.runtimeErr != "" {
		title, body := L.RuntimeErrorTitle(), L.RuntimeErrorBody()
		if a.vcRedistMissing {
			title, body = L.VCRedistTitle(), L.VCRedistBody(arch(true))
		} else if a.hostMismatch {
			body = L.HostMismatch()
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.Padding(14, 16), style.Radius(radiusCard), style.Background(p.dangerBg), style.BorderWidth(1), style.BorderColor(p.dangerBorder)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Icon(icWarn).Style(style.FontSize(18), style.TextColor(p.danger), style.NoShrink(true))
				ui.Text(title).Style(style.FontWeight(600), style.TextColor(p.danger), style.Grow(1))
				button("diag-recheck", L.CheckAgain(), nil).OnClick(a.act(a.check))
				if a.vcRedistMissing {
					primary("diag-vcredist", L.VCRedistDownload(), icDownload).OnClick(func() {
						a.openURL(vcRedistURL)
					})
				}
			})
			muted(body, 13).Style(style.Wrap(true))
			ui.Text(a.runtimeErr).Style(style.Font(fontMono), style.FontSize(fontSmall), style.TextColor(p.danger), style.Wrap(true)).Selectable()
		})
		return
	}

	// Summary banner.
	ready := r.Ready()
	head, bt := L.HeadNotReady(), toneWarn
	if ready {
		head, bt = L.HeadReady(), toneGood
	}
	bfg, bbg := bt.colors(p)
	ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Padding(12, 16), style.Radius(radiusCard), style.Background(bbg), style.Align(style.Start)).Children(func() {
		icon := icWarn
		if ready {
			icon = icCheck
		}
		ui.Icon(icon).Style(style.FontSize(18), style.TextColor(bfg), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text(head).Style(style.FontWeight(600), style.TextColor(bfg))
			hint := L.DiagHeadSub()
			if a.managedOnly() {
				hint = L.X64Managed()
			}
			muted(L.CheckedAt(a.checked.Format("15:04"))+" "+hint, 13).Style(style.Wrap(true))
		})
	})

	lv := func(id string) winapk.Level {
		for _, f := range r.Features {
			if f.ID == id {
				return f.Level
			}
		}
		return winapk.Unavailable
	}

	grid := ui.Box().Key("diag-grid")
	size := grid.Size()
	narrow := func() bool { w := size.Get().Width; return w > 0 && w < 780 }
	grid.Style(style.Width(style.Fill), style.Gap(14), style.Columns(func() style.TrackList {
		if narrow() {
			return style.Repeat(1, style.Fr(1))
		}
		return style.Repeat(3, style.Fr(1))
	})).Children(func() {
		// 1. Windows
		osBuild := r.Machine.OSBuild
		if osBuild == "" {
			osBuild = r.Machine.Windows
		}
		osArch := r.Machine.OSArch
		if osArch == "" {
			osArch = winapk.HostArch()
		}
		procText := L.NotEmulated(osArch)
		if r.Machine.ProcessArch != "" && r.Machine.ProcessArch != osArch {
			procText = r.Machine.ProcessArch + " · " + L.Emulated()
		}
		diagCard("Windows", []struct {
			word string
			t    tone
		}{{osArch, toneGood}}, func() {
			kv(L.OSBuild(), osBuild)
			kv(L.OSArch(), osArch)
			kv(L.ThisProcess(), procText)
			kv(L.RuntimeProcess(), L.OnePerApp(osArch))
		})

		// 2. Java runtime
		jw, jt := L.JavaMissingChip(), toneBad
		if r.Java.Found {
			jw, jt = L.Found(), toneGood
		}
		diagCard(L.JavaRuntime(), []struct {
			word string
			t    tone
		}{{jw, jt}}, func() {
			if !r.Java.Found {
				muted(L.JavaNotFound(), 13)
				return
			}
			kv(L.Vendor(), r.Java.Vendor)
			kv(L.Version(), r.Java.Version)
			kv(L.Architecture(), arch(r.Java.Native))
			kv(L.Location(), r.Java.Path)
		})

		// 3. Android ART (bundled experimental runtime)
		artChips := []struct {
			word string
			t    tone
		}{{L.JavaMissingChip(), toneBad}}
		if r.ArtReady() {
			artChips = []struct {
				word string
				t    tone
			}{{L.ARTBundledChip(), toneGood}, {L.LevelExperimental(), toneWarn}}
		}
		diagCard(L.ARTRuntime(), artChips, func() {
			if !r.ArtReady() {
				muted(L.ARTMissingHint(), 13).Style(style.Wrap(true))
				if len(r.Machine.ArtMissing) > 0 {
					kv(L.ARTMissingFilesLabel(), strings.Join(r.Machine.ArtMissing, ", "))
				}
				return
			}
			kv(L.Version(), artVersionLabel(r.Machine.ArtBase))
			kv(L.Architecture(), arch(true))
			loc := r.Machine.ArtDir
			if loc == "" {
				loc = `bin\art`
			}
			kv(L.Location(), loc)
			if a.managedOnly() {
				muted(L.X64Managed(), 13).Style(style.Wrap(true))
				return
			}
			kv(L.ARTModesLabel(), L.ARTModesValue()+" · "+L.ARTVulkanNote())
		})

		// 4. App native code
		ntWord, ntTone := L.LevelNotYet(), toneNeutral
		if lv("native-n0") == winapk.Experimental {
			ntWord, ntTone = L.LevelExperimental(), toneWarn
		}
		var profParts []string
		for _, pName := range []string{"N0", "N1", "N2"} {
			st := string(lv("native-" + strings.ToLower(pName)))
			if st == "experimental" {
				st = "available"
			}
			profParts = append(profParts, pName+" "+st)
		}
		fw := "Mac.apk main"
		if r.Machine.FrameworkCommit != "" {
			fw += " · " + r.Machine.FrameworkCommit
		}
		diagCard(L.TodayNative(), []struct {
			word string
			t    tone
		}{{ntWord, ntTone}}, func() {
			if r.Machine.PreferredGuestABI != "" {
				kv(L.PreferredGuestABI(), r.Machine.PreferredGuestABI)
			}
			if r.Machine.GuestExecution != "" {
				kv(L.GuestExecution(), r.Machine.GuestExecution)
			}
			engine := strings.TrimSpace(r.Machine.TranslationEngine + " " + r.Machine.TranslationVersion)
			if engine == "" {
				engine = L.LevelNotYet()
			}
			kv(L.TranslationEngine(), engine)
			kv(L.ProfilesLabel(), strings.Join(profParts, " · "))
			kv(L.DefaultLabel(), L.OffEveryApp())
			kv(L.UnsupportedABIs(), L.NotSupported())
			kv(L.FrameworkLabel(), fw)
		})

		// 5. OpenGL ES (ANGLE)
		glWord, glTone := L.LevelNotYet(), toneNeutral
		if lv("gles") == winapk.Experimental {
			glWord, glTone = L.LevelExperimental(), toneWarn
		}
		d3d11Str, vkAngleStr, autoStr := "unavailable", "unavailable", "off"
		if r.Machine.AngleNative || r.Machine.AngleArm64 {
			d3d11Str = "available"
			if r.Machine.VulkanLoader == "available" || r.Machine.Vulkan != "" {
				vkAngleStr = "available"
				if r.Machine.VulkanTranslated {
					autoStr = "d3d11 (Dozen Vulkan)"
				} else {
					autoStr = "vulkan"
				}
			} else {
				autoStr = "d3d11"
			}
		}
		diagCard(L.DiagGLESTitle(), []struct {
			word string
			t    tone
		}{{glWord, glTone}}, func() {
			kv("Direct3D 11", d3d11Str)
			kv("Vulkan", vkAngleStr)
			kv(L.AutoUses(), autoStr)
		})

		// 6. Vulkan
		vkDrvChip, vkDrvTone := L.JavaMissingChip(), toneNeutral
		if r.Machine.VulkanLoader == "available" || r.Machine.Vulkan != "" {
			if r.Machine.VulkanTranslated {
				vkDrvChip, vkDrvTone = L.DriverTranslated(), toneWarn
			} else {
				vkDrvChip, vkDrvTone = L.DriverWorks(), toneGood
			}
		}
		loaderLine := "vulkan-1.dll"
		if r.Machine.VulkanInstance != "" {
			loaderLine += " " + r.Machine.VulkanInstance
		}
		if r.Machine.VulkanLoader != "" {
			loaderLine += " · " + r.Machine.VulkanLoader
		}
		devLine := r.Machine.GPU
		if r.Machine.VulkanDevice != "" {
			devLine = r.Machine.VulkanDevice
		}
		if r.Machine.Driver != "" {
			devLine += " · driver " + r.Machine.Driver
		}
		if r.Machine.Vulkan != "" {
			devLine += " · API " + r.Machine.Vulkan
		}
		wsiLine := "not supported"
		if r.Machine.Win32Surface {
			wsiLine = "supported"
			if r.Machine.Win32Present != "" {
				wsiLine += " · " + r.Machine.Win32Present
			}
		}
		diagCard("Vulkan", []struct {
			word string
			t    tone
		}{{vkDrvChip, vkDrvTone}, {L.AppsNotYet(), toneNeutral}}, func() {
			kv("Loader", loaderLine)
			kv(L.Device(), devLine)
			kv(L.Win32Surface(), wsiLine)
			kv(L.VulkanForApps(), L.FeatVulkanHint()+" (guestVulkan: false)")
		})
	})

	// What this PC can't run yet (2-column bullet card).
	ui.Column().Style(style.Width(style.Fill), style.Padding(14, 16), style.Gap(8), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Background(p.pane)).Children(func() {
		ui.Text(L.CantRunYetTitle()).Style(style.FontWeight(600))
		ui.Box().Style(style.Gap(6), style.Width(style.Fill), style.Columns(func() style.TrackList {
			if narrow() {
				return style.Repeat(1, style.Fr(1))
			}
			return style.Repeat(2, style.Fr(1))
		})).Children(func() {
			limits := []string{L.Cant32(), L.CantVulkan(), L.CantDevices(), L.CantPlay(), L.CantOutside(), L.CantSandbox()}
			if a.managedOnly() {
				limits = []string{L.TodayNative(), L.Cant32(), L.CantDevices(), L.CantPlay(), L.CantVulkan(), L.CantSandbox()}
			}
			for _, s := range limits {
				ui.Row().Style(style.Gap(8)).Children(func() {
					ui.Text("•").Style(style.TextColor(p.muted))
					muted(s, 13).Style(style.Wrap(true))
				})
			}
		})
	})
}

// appLogs renders Diagnostics › App logs (design/DiagnosticsLogs.html).
// Notes: made in a Dynamic that follows the model.
func (a *App) appLogs() {
	p := pal()
	var ids, names []string
	for _, e := range a.library {
		if len(a.runs[e.ID]) > 0 {
			ids = append(ids, e.ID)
			names = append(names, e.APK.Label)
		}
	}
	if len(ids) == 0 {
		muted(L.NoLogs(), fontBody).Style(style.Wrap(true))
		return
	}
	shown, shownRun := a.diagShown()
	curAppIdx := 0
	for i, id := range ids {
		if id == shown {
			curAppIdx = i
		}
	}
	curAppName := names[curAppIdx]

	runs := a.runs[shown]
	runOpts := make([]string, len(runs))
	for i, rn := range runs {
		runOpts[i] = runWords(rn)
	}
	curRunName := runOpts[shownRun]

	// Top selector toolbar: App select, Run select, Errors and warnings only.
	ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Center)).Children(func() {
		app := ui.NewSignal(curAppName)
		ui.Select(app, names).Key("diag-app-sel").Label(L.AppLabel()).Style(style.MinWidth(220)).OnChange(a.act(func() {
			for i, nm := range names {
				if nm == app.Peek() {
					a.diag.app, a.diag.run = ids[i], 0
				}
			}
		}))
		run := ui.NewSignal(curRunName)
		ui.Select(run, runOpts).Key("diag-run-sel").Label(L.RunLabel()).Style(style.MinWidth(280)).OnChange(a.act(func() {
			for i, ro := range runOpts {
				if ro == run.Peek() {
					a.diag.app, a.diag.run = shown, i
				}
			}
		}))
		ui.Spacer()
		ui.Checkbox(bind(a, &a.diag.errorsOnly), L.ErrorsOnly()).Key("diag-errors")
	})

	r := a.diagRun()
	if r == nil {
		return
	}
	e := a.entry(shown)

	// 8-field failure summary card when the selected run failed.
	if r.state.Phase == winapk.Failed {
		ui.Column().Style(style.Width(style.Fill), style.Padding(14, 16), style.Gap(10), style.Radius(radiusCard), style.Background(p.dangerBg), style.BorderWidth(1), style.BorderColor(p.dangerBorder)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Icon(icCircleX).Style(style.FontSize(18), style.TextColor(p.danger))
				title := L.StoppedWhileStarting()
				if strings.HasPrefix(r.state.Category, "GUEST_") || strings.HasPrefix(r.state.Category, "ELF_") {
					title = L.StoppedLoadingNative()
				}
				ui.Text(title).Style(style.FontWeight(600), style.Grow(1))
				if r.state.Category != "" {
					chip(r.state.Category, toneBad)
				}
			})
			f := r.state.Failure
			stage := dashEmpty(f.Stage)
			mod := dashEmpty(f.Module)
			sym := dashEmpty(f.Symbol)
			where := dashEmpty(f.Where)
			prof := string(r.native)
			if r.native == winapk.NativeRestricted && r.profile != "" {
				prof = string(r.profile) + " (restricted)"
			} else if prof == "" {
				prof = "off"
			}
			gfx := dashEmpty(r.reqGfx)
			if r.state.Graphics != "" {
				gfx += " → " + r.state.Graphics
			}
			procStr := fmt.Sprintf("pid %d · exit %d", r.state.PID, r.state.ExitCode)
			if r.vm == winapk.VMART {
				procStr += " · ART"
			}
			if r.runtimeWin {
				procStr += " · runtime window"
			}
			apkSha := "—"
			if e != nil && e.APK.SHA256 != "" {
				sha := e.APK.SHA256
				if len(sha) > 12 {
					sha = sha[:6] + "…" + sha[len(sha)-4:]
				}
				apkSha = "sha256 " + sha
			}
			ui.Box().Style(style.Columns(style.Repeat(2, style.Fr(1))), style.Gap(4), style.Width(style.Fill)).Children(func() {
				kv(L.FailStage(), stage)
				kv(L.FailModule(), mod)
				kv(L.FailSymbol(), sym)
				kv(L.FailNeededAt(), where)
				kv(L.FailProfile(), prof)
				kv(L.FailGraphics(), gfx)
				kv(L.FailProcess(), procStr)
				kv(L.FailAPK(), apkSha)
			})
			muted(failedWords(r.state.Category), 13).Style(style.Wrap(true))
		})
	}

	// 5-column monospace log table: Time | pid/tid | Level | Stage | Message.
	entries := logEntries(r.state, a.diag.errorsOnly)
	ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Overflow(style.Clip), style.Background(p.pane)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Padding(8, 14), style.Gap(12), style.Background(p.subtle), style.BorderColor(p.hover), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			muted(L.ColTime(), fontSmall).Style(style.Font(fontMono), style.FontWeight(600), style.Width(92), style.NoShrink(true))
			muted(L.ColPID(), fontSmall).Style(style.Font(fontMono), style.FontWeight(600), style.Width(104), style.NoShrink(true))
			muted(L.ColLevel(), fontSmall).Style(style.Font(fontMono), style.FontWeight(600), style.Width(56), style.NoShrink(true))
			muted(L.ColStage(), fontSmall).Style(style.Font(fontMono), style.FontWeight(600), style.Width(120), style.NoShrink(true))
			muted(L.ColMessage(), fontSmall).Style(style.Font(fontMono), style.FontWeight(600), style.Grow(1))
		})
		ui.Column().Style(style.Width(style.Fill), style.Padding(8, 14), style.Gap(4)).Children(func() {
			if len(entries) == 0 {
				muted(L.NoLines(), fontSmall)
				return
			}
			for _, en := range entries {
				col := p.text
				weight := 400
				switch en.Level {
				case "error":
					col = p.danger
					weight = 600
				case "warn":
					col = p.warn
				}
				ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Start)).Children(func() {
					ui.Text(en.Time).Style(style.Font(fontMono), style.FontSize(fontSmall), style.TextColor(col), style.Width(92), style.NoShrink(true)).Selectable()
					ui.Text(en.PIDTID).Style(style.Font(fontMono), style.FontSize(fontSmall), style.TextColor(p.muted), style.Width(104), style.NoShrink(true)).Selectable()
					ui.Text(en.Level).Style(style.Font(fontMono), style.FontSize(fontSmall), style.FontWeight(style.Weight(weight)), style.TextColor(col), style.Width(56), style.NoShrink(true)).Selectable()
					ui.Text(en.Stage).Style(style.Font(fontMono), style.FontSize(fontSmall), style.TextColor(p.muted), style.Width(120), style.NoShrink(true)).Selectable()
					ui.Text(en.Message).Style(style.Font(fontMono), style.FontSize(fontSmall), style.TextColor(col), style.Grow(1)).Selectable()
				})
			}
		})
	})
	muted(L.LogsPrivate(), fontSmall).Style(style.Wrap(true))
}

// dashEmpty is s, or a dash for nothing.
func dashEmpty(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// logEntries are a run's log as the table's rows, parsed from its plain
// lines when the runtime gave none; only errors and warnings when errorsOnly.
func logEntries(st winapk.State, errorsOnly bool) []winapk.LogEntry {
	src := st.Entries
	if len(src) == 0 && len(st.Log) > 0 {
		pid := strconv.Itoa(st.PID)
		if st.PID == 0 {
			pid = "0"
		}
		for _, line := range st.Log {
			f := strings.Fields(line)
			en := winapk.LogEntry{PIDTID: pid + "/" + pid, Level: "info", Stage: "runtime", Message: line}
			if len(f) >= 4 {
				en.Time, en.Level, en.Stage = f[0], f[1], f[2]
				en.Message = strings.Join(f[3:], " ")
			}
			src = append(src, en)
		}
	}
	if !errorsOnly {
		return src
	}
	var out []winapk.LogEntry
	for _, en := range src {
		if en.Level == "error" || en.Level == "warn" {
			out = append(out, en)
		}
	}
	return out
}

// diagShown is the app and run App logs shows: those chosen while the app
// has runs, else the first app in the library with runs and its newest run.
// Notes: views read it rather than writing the fallback back into a.diag
// while they are made, so the toolbar and the log agree.
func (a *App) diagShown() (id string, run int) {
	id, run = a.diag.app, a.diag.run
	if len(a.runs[id]) == 0 {
		id, run = "", 0
		for _, e := range a.library {
			if len(a.runs[e.ID]) > 0 {
				id = e.ID
				break
			}
		}
	}
	if run < 0 || run >= len(a.runs[id]) {
		run = 0
	}
	return id, run
}

// diagRun is the run App logs shows, nil for none.
func (a *App) diagRun() *session {
	id, run := a.diagShown()
	if rs := a.runs[id]; run < len(rs) {
		return rs[run]
	}
	return nil
}

// runWords says when a run started and how it ended.
func runWords(s *session) string {
	end := L.StateRunning()
	switch {
	case s.state.Phase == winapk.Failed:
		end = L.StateFailed()
	case s.state.Phase == winapk.Stopped && !s.stopAt.IsZero():
		end = L.StoppedByYou()
	case s.state.Phase == winapk.Stopped:
		end = L.StateStopped()
	case s.state.Phase == winapk.Starting:
		end = L.StateStarting()
	}
	return s.started.Format("15:04") + " · " + end
}

// logLevel is a log line's level, as the runtime writes it after the time.
func logLevel(line string) string {
	f := strings.Fields(line)
	if len(f) < 2 {
		return ""
	}
	return f[1]
}

// logLines are a run's lines, only its errors and warnings when errorsOnly.
func logLines(log []string, errorsOnly bool) []string {
	if !errorsOnly {
		return log
	}
	var out []string
	for _, l := range log {
		if lv := logLevel(l); lv == "error" || lv == "warn" {
			out = append(out, l)
		}
	}
	return out
}

// saveLog writes a run's log where the person chooses, for a bug report.
func (a *App) saveLog(r *session) {
	parent := a.window
	text := []byte(strings.Join(r.state.Log, "\r\n") + "\r\n")
	name := r.id + "-" + r.started.Format("20060102-150405") + ".log"
	a.async(func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: parent, Title: L.SaveLog(), DefaultPath: name})
		if err != nil || path == "" {
			return
		}
		if err := os.WriteFile(path, text, 0o644); err != nil {
			a.later(func() { a.setToast(L.ToastFailed()) })
		}
	})
}

// saveReport writes the doctor report as JSON where the person chooses.
func (a *App) saveReport() {
	parent := a.window
	b := a.reportJSON()
	a.async(func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: parent, Title: L.SaveJSON(), DefaultPath: "doctor.json"})
		if err != nil || path == "" {
			return
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			a.later(func() { a.setToast(L.ToastFailed()) })
		}
	})
}
