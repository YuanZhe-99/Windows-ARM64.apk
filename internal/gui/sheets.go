package gui

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Windows-ARM64.apk/internal/winapk"
	L "github.com/YuanZhe-99/Windows-ARM64.apk/locales"
)

// addState is Add an app while open: the APK being read, then what it
// holds and how it will open.
type addState struct {
	open, reading bool
	path          string
	apk           winapk.APK
	failed        bool
	inWindow      int // 0 as a pane, 1 in a window of its own
	nativeMode    int // 0 Off (default per AGENTS.md), 1 Restricted
}

// inspect reads an APK with the runtime and opens Add an app with it.
// Nothing in the file runs.
func (a *App) inspect(path string) {
	win := 0
	if a.prefs.OpenInWindow {
		win = 1
	}
	a.add = addState{open: true, reading: true, path: path, inWindow: win}
	a.async(func() {
		apk, err := a.rt.Inspect(a.ctx, path)
		a.later(func() {
			if a.add.path != path {
				return
			}
			apk = a.hostAPK(apk)
			a.add.reading, a.add.apk, a.add.failed = false, apk, err != nil
			if err == nil && !a.managedOnly() {
				if old := a.entry(apk.Package); old != nil {
					if old.Native == winapk.NativeRestricted {
						a.add.nativeMode = 1
					} else {
						a.add.nativeMode = 0
					}
				} else if apk.Verdict == winapk.NeedsNative && len(apk.NativeLibs) > 0 {
					a.add.nativeMode = 1
				}
			}
		})
	})
}

// sheet is a dialog over the dimmed window with a title and a close
// button, open while *open is; body fills it and foot (optional) anchors at
// the bottom. title is read as it opens; body and foot follow the model.
func (a *App) sheet(key string, open *bool, title func() string, width float32, body func(), foot ...func()) {
	p := pal()
	ui.DialogBase(bind(a, open), func(backdrop, panel ui.Element) {
		t := title()
		backdrop.Style(style.Background(p.scrim))
		panel.Style(style.Direction(style.Vertical), style.Width(width), style.MaxWidth(style.Percent(92)), style.MaxHeight(style.Percent(90)), style.Radius(radiusDlg), style.Background(p.pane), style.Overflow(style.Clip),
			style.Shadow(style.BoxShadow{X: 0, Y: 18, Blur: 48, Spread: 0, Color: style.RGBA(10, 16, 24, 0.3)})).Label(t)
		ui.Row().Style(style.Width(style.Fill), style.Height(52), style.NoShrink(true), style.Padding(0, 12, 0, 20), style.Align(style.Center), style.BorderColor(p.border), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(t).Style(style.FontSize(16), style.FontWeight(600), style.Grow(1)).Level(1)
			iconButton(key+"-close", icClose, L.WindowClose()).OnClick(a.act(func() {
				*open = false
			}))
		})
		ui.ScrollView().Key(key+"-body").Style(style.Grow(1), style.Width(style.Fill), style.Padding(20, 24), style.Gap(16)).Children(func() {
			ui.Dynamic(func() {
				a.rev.Get()
				body()
			})
		})
		if len(foot) > 0 && foot[0] != nil {
			ui.Row().Style(style.Width(style.Fill), style.NoShrink(true), style.Padding(12, 24), style.Gap(8), style.Align(style.Center), style.Background(p.subtle), style.BorderColor(p.border), style.BorderWidth(1, 0, 0, 0)).Children(func() {
				ui.Dynamic(func() {
					a.rev.Get()
					foot[0]()
				})
			})
		}
	})
}

// featureRow is a line of what an APK holds: an icon, a title over a
// sentence, and how far it works here.
func featureRow(i int, icon *ui.SVG, title, hint, word string, t tone) {
	p := pal()
	ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Padding(10, 16), style.Align(style.Center), style.BorderColor(p.hover), style.BorderWidth(min(float32(i), 1), 0, 0, 0)).Children(func() {
		tile(icon, 32, p.hover, p.text)
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			ui.Text(title).Style(style.FontWeight(600))
			if hint != "" {
				muted(hint, 13).Style(style.Wrap(true))
			}
		})
		if word != "" {
			chip(word, t)
		}
	})
}

// permissionWords formats Android permission identifiers into readable words.
func permissionWords(perms []string) string {
	var words []string
	seen := map[string]bool{}
	other := 0
	add := func(w string) {
		if !seen[w] {
			seen[w] = true
			words = append(words, w)
		}
	}
	for _, p := range perms {
		switch p {
		case "android.permission.INTERNET":
			add(L.PermInternet())
		case "android.permission.ACCESS_NETWORK_STATE", "android.permission.ACCESS_WIFI_STATE":
			add(L.PermNetwork())
		case "android.permission.VIBRATE":
			add(L.PermVibrate())
		case "android.permission.READ_EXTERNAL_STORAGE", "android.permission.WRITE_EXTERNAL_STORAGE",
			"android.permission.READ_MEDIA_IMAGES", "android.permission.READ_MEDIA_VIDEO", "android.permission.READ_MEDIA_AUDIO":
			add(L.PermStorage())
		case "android.permission.RECORD_AUDIO":
			add(L.PermAudio())
		case "android.permission.CAMERA":
			add(L.PermCamera())
		case "android.permission.ACCESS_FINE_LOCATION", "android.permission.ACCESS_COARSE_LOCATION":
			add(L.PermLocation())
		case "android.permission.POST_NOTIFICATIONS":
			add(L.PermNotifications())
		case "android.permission.BLUETOOTH", "android.permission.BLUETOOTH_CONNECT", "android.permission.BLUETOOTH_SCAN":
			add(L.PermBluetooth())
		default:
			other++
		}
	}
	if other > 0 {
		words = append(words, L.PermOther(other))
	}
	return strings.Join(words, ", ")
}

// apkFeatures are the lines of what an APK holds (design/Inspect.html,
// AppDetails.html), with how far each works for e's settings.
func (a *App) apkFeatures(apk winapk.APK, native winapk.Native, showPerms bool) {
	p := pal()
	ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Overflow(style.Clip)).Children(func() {
		i := 0
		featureRow(i, icJava, L.FeatJava(), L.FeatJavaHint(), L.LevelWorks(), toneGood)
		i++
		if len(apk.NativeLibs) > 0 {
			word, t := L.NativeOffChip(), toneWarn
			switch {
			case apk.Verdict == winapk.Unsupported:
				word, t = L.NotSupported(), toneBad
			case a.managedOnly():
				word, t = L.LevelNotYet(), toneNeutral
			case native == winapk.NativeRestricted:
				word, t = L.LevelExperimental(), toneWarn
			}
			featureRow(i, icChip, L.FeatNative(strings.Join(apk.ABIs, ", ")), L.FeatNativeHint(len(apk.NativeLibs)), word, t)
			i++
		}
		if apk.GLES {
			glesTitle := "OpenGL ES"
			if apk.GLESVersion != "" {
				glesTitle += " " + apk.GLESVersion
			}
			featureRow(i, icCube, glesTitle, L.FeatGLESHint(), L.LevelExperimental(), toneWarn)
			i++
		}
		if apk.Vulkan {
			vkWord, vkTone := L.LevelNotYet(), toneNeutral
			if a.report.Machine.VulkanLoader == "available" {
				vkWord, vkTone = L.LevelExperimental(), toneWarn
			}
			featureRow(i, icMonitor, "Vulkan", L.FeatVulkanHint(), vkWord, vkTone)
			i++
		}
		if showPerms && len(apk.Permissions) > 0 {
			if pw := permissionWords(apk.Permissions); pw != "" {
				featureRow(i, icShield, L.AsksFor(), L.AsksForHint(pw), "", toneNeutral)
			}
		}
	})
}

// verdictCard is what this PC can do with an APK, in words.
func (a *App) verdictCard(apk winapk.APK) {
	p := pal()
	title, body, t := L.VerdictCanRun(), L.VerdictCanRunBody(), toneGood
	switch apk.Verdict {
	case winapk.NeedsNative:
		title, body, t = L.VerdictJavaOnly(), L.VerdictJavaOnlyBody(), toneWarn
	case winapk.NotYet:
		title, body, t = L.CantRunYet(), L.VerdictNotYetBody(), toneWarn
		if a.managedOnly() && len(apk.NativeLibs) > 0 {
			body = L.X64NativeUnavailable()
		}
	case winapk.Unsupported:
		title, body, t = L.NotSupported(), L.VerdictUnsupportedBody(), toneBad
	}
	fg, bg := t.colors(p)
	icon := icCheck
	if t != toneGood {
		icon = icWarn
	}
	ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Padding(12, 16), style.Radius(radiusCard), style.Background(bg)).Children(func() {
		ui.Icon(icon).Style(style.FontSize(18), style.TextColor(fg), style.NoShrink(true))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(3)).Children(func() {
			ui.Text(title).Style(style.FontWeight(600), style.TextColor(fg))
			ui.Text(body).Style(style.FontSize(13))
		})
	})
}

// addSheet is Add an app (design/Inspect.html): what's inside the APK and
// what this PC can run, how it opens, and Add to library or Add and open.
func (a *App) addSheet() {
	p := pal()
	a.sheet("add", &a.add.open, L.AddAnApp, 680, func() {
		apk := a.add.apk
		if a.add.reading {
			ui.Row().Style(style.Gap(10)).Children(func() {
				ui.Spinner()
				muted(L.Reading(filepath.Base(a.add.path)), fontBody)
			})
			return
		}
		if a.add.failed {
			ui.Text(L.ReadFailed(filepath.Base(a.add.path)))
			return
		}
		tmp := &entry{ID: apk.Package, APK: apk}
		a.loadIcon(tmp)
		ui.Row().Style(style.Width(style.Fill), style.Gap(16), style.Align(style.Center)).Children(func() {
			appIcon(tmp, 52)
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
				ui.Text(apk.Label).Style(style.FontSize(20), style.FontWeight(600))
				muted(L.VersionLine(apk.Version, apk.Package, mib(apk.Size)), 13)
				muted(L.FromFile(filepath.Base(a.add.path)), 13)
			})
			button("add-other", L.ChooseAnother(), nil).OnClick(a.chooseAPK)
		})
		a.verdictCard(apk)
		sectionTitle(L.WhatsInside())
		selNative := winapk.NativeOff
		if a.add.nativeMode == 1 {
			selNative = winapk.NativeRestricted
		}
		a.apkFeatures(apk, selNative, true)
		if a.entry(apk.Package) != nil {
			ui.Text(L.AlreadyAdded()).Style(style.FontSize(13), style.TextColor(p.warn))
		}
		if !a.managedOnly() && len(apk.NativeLibs) > 0 && apk.Verdict != winapk.Unsupported {
			ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
				muted(L.NativeCodeTitle(), 13).Style(style.Grow(1))
				ui.Segmented(bind(a, &a.add.nativeMode), L.NativeOff(), L.NativeRestricted()).Key("add-native").Label(L.NativeCodeTitle())
			})
		}
		ui.Row().Style(style.Width(style.Fill), style.Gap(12), style.Align(style.Center)).Children(func() {
			muted(L.Opens(), 13).Style(style.Grow(1))
			ui.Segmented(bind(a, &a.add.inWindow), L.AsPane(), L.InOwnWindow()).Key("add-opens").Label(L.Opens())
		})
	}, func() {
		apk := a.add.apk
		ui.Icon(icInfo).Style(style.FontSize(16), style.TextColor(p.muted))
		muted(L.NothingRan(), 13).Style(style.Grow(1))
		button("add-cancel", L.Cancel(), nil).OnClick(a.act(func() {
			a.add.open = false
		}))
		if !a.add.reading && !a.add.failed {
			button("add-lib", L.AddToLibrary(), nil).OnClick(a.act(func() {
				a.addEntry(false)
			}))
			addVM := winapk.ManagedVM("")
			if old := a.entry(apk.Package); old != nil {
				addVM = old.VM
			} else if a.prefs.VM == winapk.VMART && a.report.ArtReady() {
				addVM = winapk.VMART
			}
			primary("add-open", L.AddAndOpen(), nil).Disabled(apk.Verdict == winapk.NotYet || apk.Verdict == winapk.Unsupported || !a.report.ReadyFor(addVM)).OnClick(a.act(func() {
				a.addEntry(true)
			}))
		}
	})
}

// addEntry puts the APK read into the library, replacing an entry of the
// same package, and opens it when open.
func (a *App) addEntry(open bool) {
	apk := a.add.apk
	e := a.newEntry(apk)
	e.InWindow = a.add.inWindow == 1
	if !a.managedOnly() && len(apk.NativeLibs) > 0 && apk.Verdict != winapk.Unsupported {
		if a.add.nativeMode == 1 {
			e.Native = winapk.NativeRestricted
			e.Profile = maxProfile(winapk.N2, apk.Profile)
			if e.Graphics == "" {
				e.Graphics = "auto"
			}
		} else {
			e.Native = winapk.NativeOff
			e.Profile = ""
		}
	}
	if old := a.entry(apk.Package); old != nil {
		delete(a.missing, old.APK.Path)
		if e.Graphics == "" {
			e.Graphics = old.Graphics
		}
		e.Screen, e.Added, e.VM, e.RuntimeWindow = old.Screen, old.Added, old.VM, old.RuntimeWindow
		if !a.demo && apk.SHA256 != "" && apk.SHA256 == old.APK.SHA256 {
			if managed, err := winapk.ManagedAPKPath(a.appDataDir(), apk.Package); err == nil && samePath(old.APK.Path, managed) {
				if _, err := os.Stat(managed); err == nil {
					e.APK.Path = managed
				}
			}
		}
		*old = *e
		e = old
	} else {
		a.library = append(a.library, e)
	}
	a.saveLibrary()
	delete(a.missing, e.APK.Path)
	a.add = addState{}
	a.stageAPK(e)
	if open {
		a.launchAs(e, e.defaultMode(), false)
	}
}

// detailsState is an app's details while open on Home.
type detailsState struct {
	open     bool
	id       string
	advanced bool
}

// openDetails opens an app's details and settings inside Home (design/AppDetails.html).
func (a *App) openDetails(id string) {
	a.details = detailsState{open: true, id: id, advanced: true}
	a.refreshStorage()
	a.showTab(tabHome, false)
}

// addedWords says when an app was added: today, or its date.
func addedWords(t time.Time) string {
	if t.IsZero() {
		return L.AddedToday()
	}
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return L.AddedToday()
	}
	return L.AddedOn(t.Format("2 Jan 2006"))
}

// detailsView is an app's two-column details and settings inside Home
// (design/AppDetails.html); narrower than 780 points, one column.
func (a *App) detailsView() {
	p := pal()
	ui.Column().Key("details-"+a.details.id).Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		// Header bar: < Back, 48pt icon, title & metadata, state, Open/Show ▾, ⋯
		ui.Dynamic(func() {
			a.rev.Get()
			e := a.entry(a.details.id)
			if e == nil {
				return
			}
			s := a.open[e.ID]
			ui.Row().Style(style.Width(style.Fill), style.Padding(14, 24), style.Gap(12), style.NoShrink(true), style.Align(style.Center), style.BorderColor(p.hover), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				iconButton("det-back", icBack, L.BackToApps()).OnClick(a.act(func() {
					a.details.open = false
				}))
				appIcon(e, 48)
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Text(e.APK.Label).Style(style.FontSize(22), style.FontWeight(600), style.Ellipsis("…"), style.MaxLines(1))
					muted(L.Version()+" "+e.APK.Version+" · "+e.APK.Package+" · "+addedWords(e.Added), 13).Style(style.Ellipsis("…"), style.MaxLines(1))
				})
				state := L.StateStopped()
				if s != nil {
					state = stateWords(s, false, e, a)
				}
				muted(state, 13).Style(style.NoWrap(true))
				if s != nil && s.live() {
					a.showButton(e)
				} else if e.runnable() {
					a.openButton(e)
				}
				iconButton("det-more", icMore, L.More()).Menu(func(m *ui.Menu) { a.rowMenu(m, e) })
			})
		})
		scroll := ui.ScrollView().Key("det-scroll").Style(style.Grow(1), style.Width(style.Fill), style.Padding(18, 24), style.Gap(24))
		width := scroll.Size()
		scroll.Children(func() {
			ui.Box().Key("det-grid").Style(style.Gap(24), style.Width(style.Fill),
				style.Columns(func() style.TrackList {
					if w := width.Get().Width; w > 0 && w < 780 {
						return style.Repeat(1, style.Fr(1))
					}
					return style.Repeat(2, style.Fr(1))
				})).Children(func() {
				ui.Dynamic(func() {
					a.rev.Get()
					if e := a.entry(a.details.id); e != nil {
						a.detailsColumns(e)
					}
				})
			})
		})
	})
}

// detailsColumns are Details' two columns: what works, opening and data;
// then Advanced.
// Notes: made in a Dynamic that follows the model.
func (a *App) detailsColumns(e *entry) {
	p := pal()
	s := a.open[e.ID]
	live := s != nil && s.live()
	// Left column: What works on this PC, Opening, Data.
	ui.Column().Style(style.Gap(18), style.MinWidth(0)).Children(func() {
		ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
			sectionTitle(L.WhatWorks())
			a.apkFeatures(e.APK, e.Native, false)
			if e.LastFailed != "" {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					muted(L.LastFailed(), 13)
					link("det-log", L.WhatHappened()).OnClick(a.act(func() {
						a.details.open = false
						a.diag.page, a.diag.app = 1, e.ID
						a.showTab(tabDiag, false)
					}))
				})
			}
		})

		ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
			sectionTitle(L.Opening())
			ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Overflow(style.Clip)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Padding(10, 16), style.Align(style.Center)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						ui.Text(L.OpensTitle()).Style(style.FontWeight(600))
						muted(L.OpensHint(), 13).Style(style.Wrap(true))
					})
					openOpts := []string{L.AsPane(), L.InOwnWindow(), L.InRuntimeWindow()}
					openCur := openOpts[0]
					switch e.defaultMode() {
					case modeWindow:
						openCur = openOpts[1]
					case modeRuntimeWindow:
						openCur = openOpts[2]
					}
					opens := ui.NewSignal(openCur)
					ui.Select(opens, openOpts).Key("det-opens").Label(L.OpensTitle()).Style(style.MinWidth(175)).OnChange(a.act(func() {
						switch opens.Peek() {
						case openOpts[1]:
							e.InWindow, e.RuntimeWindow = true, false
						case openOpts[2]:
							e.InWindow, e.RuntimeWindow = false, true
						default:
							e.InWindow, e.RuntimeWindow = false, false
						}
						a.saveLibrary()
					}))
				})
				ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Padding(10, 16), style.Align(style.Center), style.BorderColor(p.hover), style.BorderWidth(1, 0, 0, 0)).Children(func() {
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						ui.Text(L.ScreenSize()).Style(style.FontWeight(600))
						muted(L.ScreenSizeHint(), 13).Style(style.Wrap(true))
					})
					opts := []string{L.ScreenPhone(), L.ScreenTablet(), L.ScreenFit()}
					screen := ui.NewSignal(opts[min(max(e.Screen, 0), 2)])
					ui.Select(screen, opts).Key("det-screen").Label(L.ScreenSize()).Style(style.MinWidth(175)).OnChange(a.act(func() {
						for i, o := range opts {
							if o == screen.Peek() {
								e.Screen = i
							}
						}
						a.saveLibrary()
					}))
				})
			})
		})

		ui.Column().Style(style.Gap(8), style.Width(style.Fill)).Children(func() {
			sectionTitle(L.Data())
			dataSz := mib(a.appDataBytes[e.ID])
			ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Overflow(style.Clip)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Padding(10, 16), style.Align(style.Center)).Children(func() {
					tile(icFolder, 32, p.hover, p.text)
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						ui.Text(L.AppDataSize(dataSz)).Style(style.FontWeight(600))
						muted(L.AppDataHint(), 13).Style(style.Wrap(true))
					})
					iconButton("det-folder", icFolder, L.OpenFolder()).OnClick(func() {
						dir := winapk.AppDataDir(a.appDataDir(), e.APK.Package)
						a.async(func() {
							_ = os.MkdirAll(dir, 0o700)
							_ = mygo.Shell.OpenPath(dir)
						})
					})
					button("det-clear", L.Clear(), nil).Disabled(live).OnClick(func() {
						pkg := e.APK.Package
						root := a.appDataDir()
						a.async(func() {
							_ = winapk.ClearAppData(root, pkg)
							a.later(func() {
								a.appDataBytes[pkg] = 0
								a.refreshStorage()
								a.setToast(L.ClearDone())
							})
						})
					})
					dangerButton("det-remove", L.RemoveApp()).OnClick(a.act(func() {
						a.openRemoveConfirm(e.ID)
					}))
				})
			})
		})
	})

	// Right column: Advanced (native profile & graphics backend).
	ui.Column().Style(style.Gap(8), style.MinWidth(0)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			sectionTitle(L.Advanced())
			ui.Spacer()
			advLabel := L.ShowAdvanced()
			if a.details.advanced {
				advLabel = L.Hide()
			}
			link("det-adv", advLabel).OnClick(a.act(func() {
				a.details.advanced = !a.details.advanced
			}))
		})
		if a.details.advanced {
			a.advanced(e)
		}
	})
}

// choice is the index of a two-way choice that is on.
func choice(on bool) int {
	if on {
		return 1
	}
	return 0
}

// radioCard is a choice among a few, as a card with a radio ring: the
// accent's tint while on.
func radioCard(key, title, hint string, on bool, choose func()) {
	p := pal()
	look := style.Hover(style.Background(p.subtle))
	if on {
		look = style.Background(p.tint)
	}
	ui.ButtonBase().Key(key).Label(title).AccessSelected(on).Style(style.Width(style.Fill), style.Padding(8, 10), style.Radius(radiusCtl), look).OnClick(choose).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Align(style.Start)).Children(func() {
			ringCol := p.muted
			if on {
				ringCol = p.accent
			}
			ui.Box().Style(style.Width(16), style.Height(16), style.Radius(8), style.BorderWidth(1.5), style.BorderColor(ringCol), style.Align(style.Center), style.Justify(style.Center), style.Margin(2, 0, 0, 0), style.NoShrink(true)).Children(func() {
				if on {
					ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(p.accent))
				}
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
				ui.Text(title).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.text))
				muted(hint, fontSmall).Style(style.Wrap(true))
			})
		})
	})
}

// advanced is an app's managed runtime, native code and graphics settings
// card (design/AppDetails.html). The default JVM stays selected until the
// person chooses the experimental ART.
func (a *App) advanced(e *entry) {
	p := pal()
	art := e.VM == winapk.VMART
	ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Overflow(style.Clip)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Padding(12, 16), style.Gap(8)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Start)).Children(func() {
				tile(icCode, 32, p.hover, p.text)
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(L.ManagedTitle()).Style(style.FontWeight(600))
					hint := L.ManagedHint()
					if a.managedOnly() {
						hint = L.X64Managed()
					}
					muted(hint, 13).Style(style.Wrap(true))
				})
				vm := ui.NewSignal(choice(art))
				ui.Segmented(vm, L.ManagedJava(), L.ManagedART()).Key("det-vm").Label(L.ManagedTitle()).Disabled(a.managedOnly() && !art && (!a.report.ArtReady() || len(e.APK.NativeLibs) > 0)).OnChange(a.act(func() {
					e.VM = ""
					if vm.Peek() == 1 {
						e.VM = winapk.VMART
					}
					a.saveLibrary()
				}))
			})
			effGfx := e.Graphics
			if effGfx == "" {
				effGfx = a.prefs.Graphics
			}
			switch {
			case art && !a.report.ArtReady():
				ui.Text(L.ARTUnavailableNote()).Style(style.FontSize(12), style.TextColor(p.danger), style.Padding(0, 0, 0, 46), style.Wrap(true))
			case art && a.managedOnly():
				// X0 has no N1/N2 recovery action, even for a restored library.
				return
			case art && len(e.APK.NativeLibs) > 0 && e.APK.Verdict != winapk.Unsupported && e.Native == winapk.NativeOff:
				ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, 46), style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Text(L.ARTNeedNativeNote()).Style(style.FontSize(12), style.TextColor(p.warn), style.Grow(1), style.Wrap(true))
					button("det-art-n2", L.ARTEnableN2(), nil).OnClick(a.act(func() {
						e.Native = winapk.NativeRestricted
						e.Profile = maxProfile(winapk.N2, e.APK.Profile)
						a.saveLibrary()
					}))
				})
			case art && e.Native == winapk.NativeRestricted && a.profile(e) == winapk.N0:
				ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, 46), style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Text(L.ARTNeedN1OrN2Note()).Style(style.FontSize(12), style.TextColor(p.warn), style.Grow(1), style.Wrap(true))
					button("det-art-prof-n2", L.ARTSwitchN2(), nil).OnClick(a.act(func() {
						e.Profile = winapk.N2
						a.saveLibrary()
					}))
				})
			case art && e.Native == winapk.NativeRestricted && a.profile(e) == winapk.N2 && effGfx == "vulkan":
				ui.Row().Style(style.Width(style.Fill), style.Padding(0, 0, 0, 46), style.Gap(10), style.Align(style.Center)).Children(func() {
					ui.Text(L.ARTVulkanUnsupportedNote()).Style(style.FontSize(12), style.TextColor(p.warn), style.Grow(1), style.Wrap(true))
					button("det-art-d3d11", L.ARTUseD3D11(), nil).OnClick(a.act(func() {
						e.Graphics = "d3d11"
						a.saveLibrary()
					}))
				})
			}
		})
		if !a.managedOnly() && len(e.APK.NativeLibs) > 0 && e.APK.Verdict != winapk.Unsupported {
			ui.Column().Style(style.Width(style.Fill), style.Padding(12, 16), style.Gap(10), style.BorderColor(p.hover), style.BorderWidth(1, 0, 0, 0)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Start)).Children(func() {
					tile(icChip, 32, p.hover, p.text)
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						ui.Text(L.NativeCodeTitle()).Style(style.FontWeight(600))
						muted(L.NativeCodeHint(), 13).Style(style.Wrap(true))
					})
					native := ui.NewSignal(choice(e.Native == winapk.NativeRestricted))
					ui.Segmented(native, L.NativeOff(), L.NativeRestricted()).Key("det-native").Label(L.NativeCodeTitle()).OnChange(a.act(func() {
						e.Native = winapk.NativeOff
						if native.Peek() == 1 {
							e.Native = winapk.NativeRestricted
							if profileRank(e.Profile) < profileRank(maxProfile(winapk.N2, e.APK.Profile)) {
								e.Profile = maxProfile(winapk.N2, e.APK.Profile)
							}
						}
						a.saveLibrary()
					}))
				})
				if e.Native == winapk.NativeRestricted {
					ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, 0, 46), style.Gap(4)).Children(func() {
						ui.Text(L.ProfileTitle()).Style(style.FontSize(13), style.FontWeight(600))
						choices := []struct {
							p           winapk.Profile
							title, hint string
						}{
							{"", L.ProfileDefault(string(a.prefs.Profile)), L.ProfileDefaultHint()},
							{winapk.N0, L.ProfileN0(), L.ProfileN0Hint()},
							{winapk.N1, L.ProfileN1(), L.ProfileN1Hint()},
							{winapk.N2, L.ProfileN2(), L.ProfileN2Hint()},
						}
						for _, ch := range choices {
							hint := ch.hint
							if ch.p != "" && ch.p == e.APK.Profile {
								hint += " " + L.ProfileNeeded()
							}
							radioCard("det-prof-"+string(ch.p), ch.title, hint, e.Profile == ch.p, a.act(func() {
								if e.Profile != ch.p {
									e.Profile = ch.p
									a.saveLibrary()
								}
							}))
						}
					})
				}
			})
		}
		ui.Column().Style(style.Width(style.Fill), style.Padding(12, 16), style.Gap(8), style.BorderColor(p.hover), style.BorderWidth(1, 0, 0, 0)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(14), style.Align(style.Start)).Children(func() {
				tile(icCube, 32, p.hover, p.text)
				ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
					ui.Text(L.GraphicsTitle()).Style(style.FontWeight(600))
					muted(L.GraphicsHint(), 13).Style(style.Wrap(true))
				})
				artGlesReady := art && e.Native == winapk.NativeRestricted && a.profile(e) == winapk.N2
				a.graphicsSelect("det-gfx", &e.Graphics, true, a.saveLibrary).Disabled(art && !artGlesReady)
			})
			effGfx := e.Graphics
			if effGfx == "" {
				effGfx = a.prefs.Graphics
			}
			artGlesReady := art && e.Native == winapk.NativeRestricted && a.profile(e) == winapk.N2
			if art && artGlesReady {
				ui.Text(L.ARTStandaloneGraphicsNote()).Style(style.FontSize(12), style.TextColor(p.muted), style.Padding(0, 0, 0, 46))
			} else if art {
				ui.Text(L.ARTGraphicsNote()).Style(style.FontSize(12), style.TextColor(p.muted), style.Padding(0, 0, 0, 46))
			} else if effGfx == "vulkan" && a.report.Machine.VulkanTranslated {
				ui.Text(L.VulkanTranslatedNote()).Style(style.FontSize(12), style.TextColor(p.warn), style.Padding(0, 0, 0, 46))
			}
		})
	})
	muted(L.ChangesNextOpen(), 13)
}

// graphicsSelect chooses a graphics backend via a segmented control matching
// design/, writing the choice to *v and calling changed.
// Returns: the control, for the caller to disable.
// Notes: made in a Dynamic that follows the model; *v is read as it is made.
func (a *App) graphicsSelect(key string, v *string, withDefault bool, changed func()) ui.Element {
	effective := *v
	if withDefault && effective == "" {
		effective = a.prefs.Graphics
		if effective == "" {
			effective = "auto"
		}
	}
	ids := []string{"auto", "vulkan", "d3d11"}
	i := 0
	for k, id := range ids {
		if id == effective {
			i = k
		}
	}
	cur := ui.NewSignal(i)
	return ui.Segmented(cur, L.GfxAuto(), "Vulkan", "Direct3D 11").Key(key).Label(L.GraphicsTitle()).OnChange(a.act(func() {
		*v = ids[cur.Peek()]
		changed()
	}))
}

// docViewSheet shows a local text document (LICENSE or THIRD_PARTY_NOTICES.md).
func (a *App) docViewSheet() {
	a.sheet("docview", &a.docView.open, func() string { return a.docView.title }, 740, func() {
		ui.Text(a.docView.body).Style(style.Font(fontMono), style.FontSize(fontSmall))
	}, func() {
		ui.Spacer()
		primary("docview-ok", L.CloseDoc(), nil).OnClick(a.act(func() {
			a.docView.open = false
		}))
	})
}

type confirmKind int

const (
	confirmClose confirmKind = iota
	confirmRemove
)

// confirmState is a confirmation while open: closing the main window with
// apps in panes, or removing an app.
type confirmState struct {
	open     bool
	kind     confirmKind
	id       string
	closing  bool // the window closes now, without asking again
	dontAsk  bool
	keepData bool // for confirmRemove: keep app data when deleting the managed APK
}

// openRemoveConfirm opens the remove confirmation dialog defaulting to keeping
// saved app data while refreshing per-app storage sizes.
func (a *App) openRemoveConfirm(id string) {
	a.confirm = confirmState{open: true, kind: confirmRemove, id: id, keepData: true}
	a.refreshStorage()
}

// confirmDialog asks before what can't be undone (design/
// CloseConfirm.html).
func (a *App) confirmDialog() {
	p := pal()
	ui.DialogBase(bind(a, &a.confirm.open), func(backdrop, panel ui.Element) {
		title := L.CloseTitle()
		if a.confirm.kind == confirmRemove {
			if e := a.entry(a.confirm.id); e != nil {
				title = L.RemoveTitle(e.APK.Label)
			}
		}
		backdrop.Style(style.Background(p.scrim))
		panel.Style(style.Direction(style.Vertical), style.Width(480), style.Radius(radiusDlg), style.Background(p.pane), style.Padding(24), style.Gap(14)).Label(title)
		ui.Text(title).Style(style.FontSize(18), style.FontWeight(600)).Level(1)
		ui.Dynamic(func() {
			a.rev.Get()
			if a.confirm.kind == confirmRemove {
				if e := a.entry(a.confirm.id); e != nil {
					a.removeChoices(e)
				}
				return
			}
			a.closeChoices()
		})
	})
}

// removeChoices are the remove confirmation's body: keep the app's data or
// delete it, then Cancel and remove.
// Notes: made in a Dynamic that follows the model.
func (a *App) removeChoices(e *entry) {
	p := pal()
	muted(L.RemoveBody(), fontBody).Style(style.Wrap(true))
	delHint := L.RemoveDeleteDataHintEmpty()
	if sz := a.appDataBytes[e.ID]; sz > 0 {
		delHint = L.RemoveDeleteDataHint(mib(sz))
	}
	ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Padding(4), style.Gap(4)).Children(func() {
		radioCard("rm-keep-data", L.RemoveKeepData(), L.RemoveKeepDataHint(), a.confirm.keepData, a.act(func() { a.confirm.keepData = true }))
		radioCard("rm-del-data", L.RemoveDeleteData(), delHint, !a.confirm.keepData, a.act(func() { a.confirm.keepData = false }))
	})
	ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		ui.Spacer()
		button("rm-cancel", L.Cancel(), nil).OnClick(a.act(func() {
			a.confirm = confirmState{}
		}))
		remove := func(keepData bool) func() {
			return a.act(func() {
				id := a.confirm.id
				a.confirm = confirmState{}
				a.details.open = false
				a.removeEntry(id, keepData)
			})
		}
		if a.confirm.keepData {
			primary("rm-ok", L.RemoveAPKOnly(), nil).OnClick(remove(true))
		} else {
			dangerButton("rm-ok", L.RemoveAndDeleteData()).OnClick(remove(false))
		}
	})
}

// closeChoices are the close confirmation's body: the apps that stop and
// those that keep running, Don't ask again, then Cancel and Stop and close.
// Notes: made in a Dynamic that follows the model.
func (a *App) closeChoices() {
	p := pal()
	muted(L.CloseBody(), fontBody).Style(style.Wrap(true))
	panes := a.paneApps()
	ui.Column().Style(style.Width(style.Fill), style.BorderWidth(1), style.BorderColor(p.border), style.Radius(radiusCard), style.Overflow(style.Clip)).Children(func() {
		i := 0
		line := func(id, word string, t tone) {
			e := a.entry(id)
			if e == nil {
				return
			}
			ui.Row().Style(style.Width(style.Fill), style.Gap(10), style.Padding(10, 14), style.BorderColor(p.hover), style.BorderWidth(min(float32(i), 1), 0, 0, 0)).Children(func() {
				appIcon(e, 24)
				ui.Text(e.APK.Label).Style(style.Grow(1))
				chip(word, t)
			})
			i++
		}
		for _, id := range panes {
			line(id, L.Stops(), toneWarn)
		}
		for _, id := range a.windowApps() {
			if a.prefs.CloseStopsAll {
				line(id, L.Stops(), toneWarn)
			} else {
				line(id, L.KeepsRunning(), toneGood)
			}
		}
	})
	muted(L.CloseHint(), 13).Style(style.Wrap(true))
	ui.Row().Style(style.Width(style.Fill), style.Gap(8), style.Align(style.Center)).Children(func() {
		ui.Checkbox(bind(a, &a.confirm.dontAsk), L.DontAskAgain()).Key("close-dont")
		ui.Spacer()
		button("close-cancel", L.Cancel(), nil).OnClick(a.act(func() {
			a.confirm = confirmState{}
		}))
		n := len(panes)
		if a.prefs.CloseStopsAll {
			n += len(a.windowApps())
		}
		primary("close-ok", L.StopAndClose(n), nil).OnClick(a.act(func() {
			if a.confirm.dontAsk {
				pr := a.prefs
				pr.AskOnClose = false
				a.setPrefs(pr)
			}
			a.confirm = confirmState{closing: true}
			if a.window != nil {
				a.window.Close()
			}
		}))
	})
}
