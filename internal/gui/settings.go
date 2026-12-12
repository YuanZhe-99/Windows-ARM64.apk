package gui

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Windows-ARM64.apk/internal/version"
	"github.com/YuanZhe-99/Windows-ARM64.apk/internal/winapk"
	L "github.com/YuanZhe-99/Windows-ARM64.apk/locales"
)

type settingsPage int

// Settings' pages, in the order of its list.
const (
	spGeneral settingsPage = iota
	spRuntime
	spAbout
)

// settingsState is the Settings sheet while open.
type settingsState struct {
	open  bool
	page  settingsPage
	query string
}

// openSettings opens the Settings sheet at a page.
func (a *App) openSettings(pg settingsPage) {
	a.settings = settingsState{open: true, page: pg}
	a.refreshStorage()
}

// name is a Settings page's title.
func (pg settingsPage) name() string {
	switch pg {
	case spRuntime:
		return L.PageRuntime()
	case spAbout:
		return L.PageAbout()
	}
	return L.PageGeneral()
}

// words are every setting's words on a page, for search.
func (pg settingsPage) words() string {
	switch pg {
	case spRuntime:
		return L.JavaRuntime() + " " + L.ARTRuntime() + " ART " + L.KeepUpdated() + " " + L.GraphicsTitle() + " " + L.DefaultProfile() + " " + L.NativeCodeTitle()
	case spAbout:
		return L.BasedOn() + " " + L.SourceCode() + " " + L.Licenses() + " " + L.Updates()
	}
	return L.NewAppsOpen() + " " + L.WhenClosing() + " " + L.AskFirst() + " " + L.AppData() + " " + L.Language() + " " + L.Appearance()
}

// settingsSheet is Settings over the dimmed window: search and the pages
// on the left, the page on the right (design/SettingsGeneral.html).
func (a *App) settingsSheet() {
	p := pal()
	ui.DialogBase(bind(a, &a.settings.open), func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(p.scrim))
		panel.Style(style.Direction(style.Vertical), style.Width(style.Percent(90)), style.MaxWidth(1100), style.Height(style.Percent(90)), style.MaxHeight(740), style.Radius(radiusDlg), style.Background(p.pane), style.Overflow(style.Clip),
			style.Shadow(style.BoxShadow{Y: 18, Blur: 48, Color: style.RGBA(10, 16, 24, 0.3)})).Label(L.NavSettings())
		ui.Row().Style(style.Width(style.Fill), style.Height(52), style.NoShrink(true), style.Padding(0, 12, 0, 20), style.Align(style.Center), style.BorderColor(p.border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(L.NavSettings()).Style(style.FontSize(16), style.FontWeight(600), style.Grow(1)).Level(1)
			iconButton("set-close", icClose, L.WindowClose()).OnClick(a.act(func() {
				a.settings.open = false
			}))
		})
		ui.Row().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Stretch)).Children(func() {
			a.settingsNav()
			ui.ScrollView().Key("set-page").Style(style.Grow(1), style.MinWidth(0), style.Padding(28, 40), style.Gap(22)).Children(func() {
				ui.Dynamic(func() {
					a.rev.Get()
					if a.settings.page != spAbout {
						ui.Column().Style(style.Gap(4), style.MaxWidth(720), style.Width(style.Fill)).Children(func() {
							ui.Text(a.settings.page.name()).Style(style.FontSize(fontTitle), style.FontWeight(600)).Level(2)
							muted(a.pageAbout(), fontBody).Style(style.Wrap(true))
						})
					}
					switch a.settings.page {
					case spRuntime:
						a.runtimePage()
					case spAbout:
						a.aboutPage()
					default:
						a.generalPage()
					}
				})
			})
		})
	})
}

// pageAbout is the sentence under a page's title.
func (a *App) pageAbout() string {
	switch a.settings.page {
	case spRuntime:
		return L.RuntimeAbout()
	case spAbout:
		return L.AboutAbout()
	}
	return L.GeneralAbout()
}

// settingsNav is search and the list of pages, or the pages search found.
func (a *App) settingsNav() {
	p := pal()
	ui.Column().Style(style.Width(248), style.NoShrink(true), style.Padding(14, 12), style.Gap(2), style.Background(p.subtle), style.BorderColor(p.border), style.BorderWidth(0, 1, 0, 0)).Children(func() {
		ui.SearchField(bind(a, &a.settings.query)).Placeholder(L.SearchSettings()).Key("set-search").Style(style.Margin(0, 0, 12, 0))
		ui.Dynamic(func() {
			a.rev.Get()
			words := strings.Fields(strings.ToLower(a.settings.query))
			found := func(pg settingsPage) bool {
				text := strings.ToLower(pg.name() + " " + pg.words())
				for _, w := range words {
					if !strings.Contains(text, w) {
						return false
					}
				}
				return true
			}
			item := func(key string, pg settingsPage) {
				if !found(pg) {
					return
				}
				on := a.settings.page == pg
				look, weight, color := style.Hover(style.Background(p.hover)), 400, p.text
				if on {
					look, weight, color = style.Background(p.tint), 600, p.accentText
				}
				ui.ButtonBase().Key(key).Label(pg.name()).AccessSelected(on).
					Style(style.Width(style.Fill), style.Height(34), style.Padding(0, 10), style.Radius(radiusCtl), style.Justify(style.Start), look).
					OnClick(a.act(func() { a.settings.page = pg })).
					Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
							ui.Text(pg.name()).Style(style.Grow(1), style.FontWeight(weight), style.TextColor(color))
						})
					})
			}
			group := func(name string) {
				if len(words) == 0 {
					muted(name, fontSmall).Style(style.FontWeight(600), style.Padding(10, 10, 4, 10))
				}
			}
			group(L.GroupPreferences())
			item("set-nav-general", spGeneral)
			group(L.GroupRunning())
			item("set-nav-runtime", spRuntime)
			if len(words) == 0 {
				ui.ButtonBase().Key("set-nav-diag").Label(L.Diagnostics()).
					Style(style.Width(style.Fill), style.Height(34), style.Padding(0, 10), style.Radius(radiusCtl), style.Justify(style.Start), style.Hover(style.Background(p.hover))).
					OnClick(a.act(func() {
						a.settings.open = false
						a.showTab(tabDiag, false)
					})).
					Children(func() {
						ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
							ui.Text(L.Diagnostics()).Style(style.Grow(1))
							ui.Icon(icWindow).Style(style.FontSize(14), style.TextColor(p.muted))
						})
					})
			}
			group("Windows-ARM64.apk")
			item("set-nav-about", spAbout)
			if len(words) > 0 && !found(spGeneral) && !found(spRuntime) && !found(spAbout) {
				muted(L.NoSettingsFound(), 13).Style(style.Padding(6, 10))
			}
		})
	})
}

// rows builds a section's rounded list of rows.
type rows struct{ n int }

// row is an icon tile, a title over one sentence, and its control.
func (r *rows) row(key string, icon *ui.SVG, title, hint string, control func()) {
	p := pal()
	bw := float32(0)
	if r.n > 0 {
		bw = 1
	}
	r.n++
	ui.Row().Key(key).Style(style.Width(style.Fill), style.Gap(14), style.Padding(12, 16), style.BorderWidth(bw, 0, 0, 0), style.BorderColor(p.hover)).Children(func() {
		tile(icon, 32, p.hover, p.text)
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(title).Style(style.FontWeight(600))
			if hint != "" {
				muted(hint, 13).Style(style.Wrap(true))
			}
		})
		ui.Row().Style(style.Gap(8), style.NoShrink(true)).Children(control)
	})
}

// section is a muted title over a rounded list of rows.
func section(title string, build func(r *rows)) {
	p := pal()
	ui.Column().Style(style.Gap(8), style.MaxWidth(720), style.Width(style.Fill)).Children(func() {
		if title != "" {
			muted(title, 13).Style(style.FontWeight(600))
		}
		ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Overflow(style.Clip)).Children(func() {
			build(&rows{})
		})
	})
}

// generalPage is Settings → General: how new apps open, closing, app data
// and converted code, language and appearance.
// Notes: made in a Dynamic that follows the model.
func (a *App) generalPage() {
	section(L.SectionOpening(), func(r *rows) {
		r.row("set-opens", icWindow, L.NewAppsOpen(), L.NewAppsOpenHint(), func() {
			opens := ui.NewSignal(choice(a.prefs.OpenInWindow))
			ui.Segmented(opens, L.AsPane(), L.InOwnWindows()).Key("set-opens-seg").Label(L.NewAppsOpen()).OnChange(a.act(func() {
				pr := a.prefs
				pr.OpenInWindow = opens.Peek() == 1
				a.setPrefs(pr)
			}))
		})
		r.row("set-close", icPower, L.WhenClosing(), L.WhenClosingHint(), func() {
			opts := []string{L.KeepWindowsRunning(), L.StopEveryApp()}
			closing := ui.NewSignal(opts[choice(a.prefs.CloseStopsAll)])
			ui.Select(closing, opts).Key("set-close-sel").Label(L.WhenClosing()).Style(style.MinWidth(260)).OnChange(a.act(func() {
				pr := a.prefs
				pr.CloseStopsAll = closing.Peek() == opts[1]
				a.setPrefs(pr)
			}))
		})
		r.row("set-ask", icInfo, L.AskFirst(), L.AskFirstHint(), func() {
			ask := ui.NewSignal(a.prefs.AskOnClose)
			ui.Switch(ask, "").Key("set-ask-sw").Label(L.AskFirst()).OnChange(a.act(func() {
				pr := a.prefs
				pr.AskOnClose = ask.Peek()
				a.setPrefs(pr)
			}))
		})
	})
	running := len(a.paneApps())+len(a.windowApps()) > 0
	section(L.SectionStorage(), func(r *rows) {
		r.row("set-data", icFolder, L.AppData(), a.appDataDir()+"\n"+L.AppDataTotalHint(mib(a.totalDataBytes)), func() {
			button("set-data-open", L.OpenFolder(), nil).OnClick(func() {
				dir := a.appDataDir()
				_ = os.MkdirAll(dir, 0o700)
				a.openPath(dir)
			})
			b := button("set-data-move", L.Move(), nil).Disabled(running || len(a.staging) > 0).OnClick(a.chooseAppData)
			if running {
				b.Tooltip(L.MoveNeedsStopped())
			}
		})
		r.row("set-code", icCode, L.ConvertedCode(), L.ConvertedCodeHint(mib(a.codeBytes)), func() {
			button("set-code-clear", L.Clear(), nil).Disabled(running).OnClick(func() {
				root := a.appDataDir()
				a.async(func() {
					_ = winapk.ClearConvertedCode(root)
					a.later(func() {
						a.codeBytes = 0
						a.refreshStorage()
						a.setToast(L.ClearDone())
					})
				})
			})
		})
	})
	section(L.SectionLook(), func(r *rows) {
		r.row("set-lang", icLanguage, L.Language(), L.LanguageHint(), func() {
			tags := []string{"", "en", "zh-Hans"}
			opts := []string{L.FollowWindows(), "English", "简体中文"}
			cur := 0
			for i, t := range tags {
				if t == a.prefs.Language {
					cur = i
				}
			}
			lang := ui.NewSignal(opts[cur])
			ui.Select(lang, opts).Key("set-lang-sel").Label(L.Language()).Style(style.MinWidth(180)).OnChange(a.act(func() {
				for i, o := range opts {
					if o == lang.Peek() {
						pr := a.prefs
						pr.Language = tags[i]
						a.setPrefs(pr)
						if a.window != nil {
							mygo.App.SetLocale(tags[i])
						}
					}
				}
			}))
		})
		r.row("set-theme", icContrast, L.Appearance(), L.AppearanceHint(), func() {
			themes := []string{"system", "light", "dark"}
			cur := 0
			for i, t := range themes {
				if t == a.prefs.Theme {
					cur = i
				}
			}
			theme := ui.NewSignal(cur)
			ui.Segmented(theme, L.ThemeSystem(), L.ThemeLight(), L.ThemeDark()).Key("set-theme-seg").Label(L.Appearance()).OnChange(a.act(func() {
				pr := a.prefs
				pr.Theme = themes[theme.Peek()]
				a.setPrefs(pr)
				if a.window != nil {
					ApplyTheme(pr.Theme)
				}
			}))
		})
	})
}

// chooseAppData asks for the folder apps keep their data in and migrates
// existing app data, converted code and logs there when all apps are stopped.
func (a *App) chooseAppData() {
	parent := a.window
	oldDir := a.appDataDir()
	a.async(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: L.AppData(), Directory: true, CreateDirectories: true})
		if err != nil || len(paths) == 0 {
			return
		}
		dst := paths[0]
		merr := winapk.MoveDataDir(oldDir, dst)
		a.later(func() {
			if merr != nil {
				a.setToast(L.ToastFailed())
				return
			}
			pr := a.prefs
			pr.AppData = dst
			a.setPrefs(pr)
			changed := false
			for _, e := range a.library {
				if e.APK.Package == "" {
					continue
				}
				oldManaged, err1 := winapk.ManagedAPKPath(oldDir, e.APK.Package)
				newManaged, err2 := winapk.ManagedAPKPath(dst, e.APK.Package)
				if err1 == nil && err2 == nil && samePath(e.APK.Path, oldManaged) {
					if _, err := os.Stat(newManaged); err == nil {
						delete(a.missing, e.APK.Path)
						e.APK.Path = newManaged
						changed = true
					}
				}
			}
			if changed {
				a.saveLibrary()
			}
			a.refreshStorage()
		})
	})
}

// javaDir is the folder of Windows-ARM64.apk's own Java runtime.
func javaDir() string {
	return winapk.DefaultRuntimeDir()
}

// chooseJavaFolder asks for a Java runtime's folder, then checks it.
func (a *App) chooseJavaFolder() {
	parent := a.window
	a.async(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: L.UseFolder(), Directory: true})
		if err != nil || len(paths) == 0 {
			return
		}
		a.later(func() {
			pr := a.prefs
			pr.JavaHome = paths[0]
			a.setPrefs(pr)
			a.check()
		})
	})
}

// runtimePage is Settings → Runtime: the Java runtime and keeping it
// updated, the default graphics backend, and native code's default profile.
// Notes: made in a Dynamic that follows the model.
func (a *App) runtimePage() {
	p := pal()
	j := a.report.Java
	section(L.JavaRuntime(), func(r *rows) {
		r.row("rt-use", icJava, L.JavaUse(), L.JavaUseHint(arch(true)), func() {
			ownLabel := L.JavaOwn()
			if j.Found && j.Own {
				ownLabel = L.JavaOwnInstalled()
			}
			opts := []string{ownLabel, L.JavaFolder()}
			cur := opts[0]
			if a.prefs.JavaHome != "" {
				cur = opts[1]
			}
			use := ui.NewSignal(cur)
			ui.Select(use, opts).Key("rt-use-sel").Label(L.JavaUse()).Style(style.MinWidth(300)).OnChange(a.act(func() {
				if use.Peek() == opts[1] {
					a.chooseJavaFolder()
					return
				}
				pr := a.prefs
				pr.JavaHome = ""
				a.setPrefs(pr)
				a.check()
			}))
		})
		hint := L.JavaNotFound()
		switch {
		case j.Found && j.Own && j.InstalledAt != "":
			hint = L.JavaInstalledOn(j.InstalledAt)
		case j.Found && j.Own:
			hint = L.JavaOwnHint()
		case j.Found:
			hint = j.Path
		}
		title := L.JavaRuntime()
		if j.Found {
			title = "OpenJDK " + j.Version + " · " + arch(j.Native)
		}
		ui.Row().Key("rt-java").Style(style.Width(style.Fill), style.Gap(14), style.Padding(12, 16), style.BorderColor(p.hover), style.Align(style.Center), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			if j.Found {
				tile(icCheck, 32, p.successBg, p.success)
			} else {
				tile(icWarn, 32, p.warnBg, p.warn)
			}
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(title).Style(style.FontWeight(600))
				muted(hint, 13).Style(style.Wrap(true))
			})
			if a.prefs.JavaHome == "" && !a.hostMismatch {
				label := L.GetJava()
				if j.Found && j.Own {
					button("rt-update", L.Update(), nil).Disabled(a.install.running).OnClick(a.act(a.installJava))
					label = L.Reinstall()
				}
				button("rt-reinstall", label, nil).Disabled(a.install.running).OnClick(a.act(a.installJava))
			}
		})
		r.row("rt-keep", icRotate, L.KeepUpdated(), L.KeepUpdatedHint(), func() {
			keep := ui.NewSignal(a.prefs.JavaUpdates)
			ui.Switch(keep, "").Key("rt-keep-sw").Label(L.KeepUpdated()).Disabled(a.prefs.JavaHome != "").OnChange(a.act(func() {
				pr := a.prefs
				pr.JavaUpdates = keep.Peek()
				a.setPrefs(pr)
			}))
		})
	})
	artReady := a.report.ArtReady()
	section(L.ARTRuntime(), func(r *rows) {
		artTitle := L.ARTRuntime()
		artHint := L.ARTMissingHint()
		if artReady {
			artTitle = L.ARTBundledTitle(artVersionLabel(a.report.Machine.ArtBase), arch(true))
			artHint = L.ARTBundledHint()
			if a.managedOnly() {
				artHint = L.X64Managed()
			}
		}
		ui.Row().Key("rt-art-status").Style(style.Width(style.Fill), style.Gap(14), style.Padding(12, 16), style.Align(style.Center)).Children(func() {
			if artReady {
				tile(icCheck, 32, p.successBg, p.success)
			} else {
				tile(icWarn, 32, p.warnBg, p.warn)
			}
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				ui.Text(artTitle).Style(style.FontWeight(600))
				muted(artHint, 13).Style(style.Wrap(true))
			})
			if artReady {
				chip(L.ARTBundledChip(), toneGood)
				chip(L.LevelExperimental(), toneWarn)
			} else {
				chip(L.JavaMissingChip(), toneBad)
				button("rt-art-recheck", L.CheckAgain(), nil).OnClick(a.act(a.check))
			}
		})
		r.n++
		r.row("rt-vm", icCode, L.ARTDefaultRuntime(), L.ARTDefaultRuntimeHint(), func() {
			vmChoice := ui.NewSignal(choice(a.prefs.VM == winapk.VMART && artReady))
			ui.Segmented(vmChoice, L.ManagedJava(), L.ManagedART()).Key("rt-vm-seg").Label(L.ARTDefaultRuntime()).Disabled(!artReady).OnChange(a.act(func() {
				pr := a.prefs
				pr.VM = ""
				if vmChoice.Peek() == 1 && artReady {
					pr.VM = winapk.VMART
				}
				a.setPrefs(pr)
			}))
		})
	})
	section(L.GraphicsTitle(), func(r *rows) {
		r.row("rt-gfx", icCube, L.GraphicsDefault(), L.GraphicsHint(), func() {
			pr := a.prefs
			a.graphicsSelect("rt-gfx-sel", &pr.Graphics, false, func() { a.setPrefs(pr) })
		})
	})
	if a.prefs.Graphics == "vulkan" && a.report.Machine.VulkanTranslated {
		ui.Text(L.VulkanTranslatedNote()).Style(style.FontSize(12), style.TextColor(p.warn))
	}
	section(L.AdvancedNative(), func(r *rows) {
		if a.managedOnly() {
			r.row("rt-native", icShield, L.TodayNative(), L.X64Managed(), func() {
				chip(L.LevelNotYet(), toneNeutral)
			})
			return
		}
		r.row("rt-native", icShield, L.NewAppsNativeOff(), L.NewAppsNativeOffHint(), func() {
			chip(L.LevelExperimental(), toneWarn)
		})
		r.row("rt-profile", icChip, L.DefaultProfile(), L.DefaultProfileHint(), func() {
			profiles := []winapk.Profile{winapk.N0, winapk.N1, winapk.N2}
			cur := 1
			for i, pr := range profiles {
				if pr == a.prefs.Profile {
					cur = i
				}
			}
			profile := ui.NewSignal(cur)
			ui.Segmented(profile, "N0", "N1", "N2").Key("rt-profile-seg").Label(L.DefaultProfile()).OnChange(a.act(func() {
				pr := a.prefs
				pr.Profile = profiles[profile.Peek()]
				a.setPrefs(pr)
			}))
		})
	})
	ui.Row().Style(style.Gap(4)).Children(func() {
		ui.Text(L.SupportsNow()).Style(style.FontSize(13), style.TextColor(p.muted))
		link("rt-diag", L.Diagnostics()).OnClick(a.act(func() {
			a.settings.open = false
			a.showTab(tabDiag, false)
		}))
	})
}

// arch names an architecture as Diagnostics does.
func arch(native bool) string {
	if native {
		if winapk.HostArch() == "x64" {
			return "x64"
		}
		return "ARM64"
	}
	return L.Emulated()
}

// aboutPage is Settings → About: the version, where it comes from, its
// licenses and updates.
// Notes: made in a Dynamic that follows the model.
func (a *App) aboutPage() {
	c := ui.Current()
	ui.Row().Style(style.MaxWidth(720), style.Width(style.Fill), style.Gap(20), style.Align(style.Center)).Children(func() {
		mark(72)
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(4)).Children(func() {
			ui.Text("Windows-ARM64.apk").Style(style.FontSize(24), style.FontWeight(600))
			muted(L.AboutAbout(), fontBody).Style(style.Wrap(true))
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				muted(L.VersionRow(version.Version)+" · "+platformName(), 13)
				chip(L.LevelExperimental(), toneWarn)
			})
		})
		button("ab-copy", L.CopyVersion(), icDoc).OnClick(a.act(func() {
			c.WriteClipboard("Windows-ARM64.apk " + version.Version + " (" + platformName() + ", runtime " + a.report.Version + ")")
			a.setToast(L.Copied())
		}))
	})
	section(L.WhereFrom(), func(r *rows) {
		r.row("ab-based", icInfo, L.BasedOn(), L.BasedOnHint(), func() {
			button("ab-macapk", "Mac.apk", icWindow).OnClick(func() {
				a.openURL("https://github.com/kksimp/Mac.apk")
			})
		})
		r.row("ab-source", icCode, L.SourceCode(), L.SourceCodeHint(), func() {
			button("ab-source-open", L.Open(), icWindow).OnClick(func() {
				a.openURL(sourceURL)
			})
		})
	})
	section(L.Licenses(), func(r *rows) {
		r.row("ab-agpl", icDoc, "GNU Affero General Public License 3.0", L.LicenseHint(), func() {
			button("ab-agpl-view", L.View(), nil).OnClick(a.act(func() {
				a.openLocalDoc("GNU Affero General Public License 3.0", "LICENSE", sourceURL+"/blob/main/LICENSE")
			}))
		})
		r.row("ab-notices", icDoc, L.Notices(), L.NoticesHint(), func() {
			button("ab-notices-view", L.View(), nil).OnClick(a.act(func() {
				a.openLocalDoc(L.Notices(), "THIRD_PARTY_NOTICES.md", sourceURL+"/blob/main/THIRD_PARTY_NOTICES.md")
			}))
		})
	})
	section(L.Updates(), func(r *rows) {
		if mygo.Updater.Enabled() {
			hint := L.SignedUpdatesHint()
			if len(a.paneApps())+len(a.windowApps()) > 0 && a.appUpdate != nil {
				hint += "\n" + L.UpdateStopsApps()
			}
			r.row("ab-updates", icInfo, L.SignedUpdates(), hint, func() {
				if a.appUpdate != nil {
					label := L.InstallUpdate(a.appUpdate.Version)
					if a.appUpdateBusy {
						if a.appUpdateTotal > 0 && a.appUpdateDone < a.appUpdateTotal {
							label = L.DownloadMB(fmt.Sprintf("%d", a.appUpdateDone>>20), fmt.Sprintf("%d", a.appUpdateTotal>>20))
						} else {
							label = L.UpdateInstalling()
						}
					}
					primary("ab-update-install", label, nil).Disabled(a.appUpdateBusy).OnClick(a.act(a.installAppUpdate))
				} else {
					button("ab-update-check", L.CheckUpdates(), nil).Disabled(a.appUpdateBusy).OnClick(a.act(a.checkAppUpdate))
				}
				button("ab-releases", L.Releases(), icWindow).OnClick(func() {
					a.openURL(sourceURL + "/releases")
				})
			})
			return
		}
		r.row("ab-updates", icInfo, L.NoAutoUpdates(), L.NoAutoUpdatesHint(), func() {
			button("ab-releases", L.Releases(), icWindow).OnClick(func() {
				a.openURL(sourceURL + "/releases")
			})
		})
	})
}

// checkAppUpdate queries the signed release feed for a newer build.
func (a *App) checkAppUpdate() {
	if a.appUpdateBusy {
		return
	}
	a.appUpdateBusy = true
	a.async(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		upd, err := mygo.Updater.Check(ctx)
		a.later(func() {
			a.appUpdateBusy = false
			if err != nil {
				log.Printf("app update check: %v", err)
				a.setToast(L.ToastFailed())
				return
			}
			a.appUpdate = upd
			if upd == nil {
				a.setToast(L.AppUpToDate(version.Version))
			}
		})
	})
}

// installAppUpdate downloads, verifies and installs a discovered update.
func (a *App) installAppUpdate() {
	if a.appUpdateBusy || a.appUpdate == nil {
		return
	}
	a.runAppUpdate(a.appUpdate.Install)
}

// runAppUpdate stops every open app so nothing in bin\ is in use while the
// update swaps files, reports download progress in whole megabytes, and
// relaunches past the Ask-first close confirmation.
//
// Inputs: install downloads, verifies and swaps the update on disk.
// Side effects: terminates running app processes, updates appUpdateDone/Total,
// and on success sets quitting and calls relaunch.
func (a *App) runAppUpdate(install func(context.Context, func(int64, int64)) error) {
	if a.appUpdateBusy || install == nil {
		return
	}
	a.appUpdateBusy = true
	a.appUpdateDone, a.appUpdateTotal = 0, 0
	var procs []winapk.Process
	for _, s := range a.open {
		if s != nil && s.live() {
			procs = append(procs, s.proc)
		}
	}
	a.async(func() {
		// Kill ends each winapk.exe and its Job Object DEX child at once so
		// Windows releases handles inside bin\; mygo's retryInUse covers the
		// brief teardown before swapFiles renames the folder.
		for _, p := range procs {
			_ = p.Kill()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		lastMB := int64(-1)
		var doneSent bool
		err := install(ctx, func(done, total int64) {
			mb := done >> 20
			finished := total > 0 && done >= total
			if mb == lastMB && (!finished || doneSent) {
				return
			}
			lastMB = mb
			if finished {
				doneSent = true
			}
			d, t := done, total
			a.later(func() {
				a.appUpdateDone, a.appUpdateTotal = d, t
			})
		})
		a.later(func() {
			a.appUpdateBusy = false
			a.appUpdateDone, a.appUpdateTotal = 0, 0
			if err != nil {
				log.Printf("app update: %v", err)
				a.setToast(L.UpdateFailed())
				return
			}
			a.quitting = true
			a.confirm = confirmState{}
			if a.relaunch != nil {
				a.relaunch()
			}
		})
	})
}

// openLocalDoc shows filename in a local dialog if bundled on disk, else opens fallbackURL.
func (a *App) openLocalDoc(title, filename, fallbackURL string) {
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(dir, filename), filepath.Join(filepath.Dir(dir), filename))
	}
	candidates = append(candidates, filename)
	for _, p := range candidates {
		if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
			a.docView = docViewState{open: true, title: title, body: string(b)}
			return
		}
	}
	a.openURL(fallbackURL)
}

// sourceURL is where the source code lives.
const sourceURL = "https://github.com/YuanZhe-99/Windows-ARM64.apk"

// openURL opens a page in the browser.
func (a *App) openURL(url string) {
	a.async(func() { _ = mygo.Shell.OpenExternal(url) })
}

// platformName is the OS and architecture this build runs on.
func platformName() string {
	osName := map[string]string{"windows": "Windows", "darwin": "macOS", "linux": "Linux"}[runtime.GOOS]
	cpu := map[string]string{"arm64": "ARM64", "amd64": "x64"}[runtime.GOARCH]
	return strings.TrimSpace(osName + " " + cpu)
}
