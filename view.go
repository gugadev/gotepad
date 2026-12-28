package main

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/egoist/mygo"

	"notepad-go/internal/appearance"
	"notepad-go/internal/documents"
	preview "notepad-go/internal/markdown"
)

const titleBarHeight = 46

var (
	pageStyle = s.Of(
		s.Direction(s.Vertical),
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(s.Palette.Background),
	)

	// Palette inspired by Windows 11 Notepad and matched to the Rust/GPUI
	// version: soft sky-blue title bar in light mode, connected active tab
	// and menu toolbar, quiet editor surface, and matching dark mode.
	chromeBg        = s.LightDark(s.Hex("#cbdded"), s.Hex("#181818"))
	toolbarBg       = s.LightDark(s.Hex("#f0f5fb"), s.Hex("#242424"))
	statusBg        = s.LightDark(s.Hex("#f2f4fa"), s.Hex("#1c1c1c"))
	activeTabBg     = s.LightDark(s.Hex("#f0f5fb"), s.Hex("#242424"))
	activeTabBorder = s.LightDark(s.Hex("#bfcfdd"), s.Hex("#474747"))
	segTrackBg      = s.LightDark(s.Hex("#e9e9e9"), s.Hex("#2b2b2b"))
	segActiveBg     = s.LightDark(s.Hex("#ffffff"), s.Hex("#3d3d3d"))
	dividerColor    = s.LightDark(s.Hex("#d9e2ec"), s.Hex("#333333"))
	dangerSoftBg    = s.LightDark(s.Hex("#fdf2f1"), s.Hex("#3a211e"))
	dangerBorder    = s.LightDark(s.Hex("#f1b9b3"), s.Hex("#6e3a35"))
	dangerText      = s.LightDark(s.Hex("#a4261a"), s.Hex("#ffb4ab"))
	warningSoftBg   = s.LightDark(s.Hex("#fff8e8"), s.Hex("#352c18"))
	warningBorder   = s.LightDark(s.Hex("#f1d99b"), s.Hex("#5d4b23"))
	warningText     = s.LightDark(s.Hex("#6b5200"), s.Hex("#f3d38a"))

	tabListStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.End),
		s.Height(s.Fill),
		s.Gap(2),
		s.MinWidth(0),
		s.Overflow(s.ScrollX),
	)

	tabStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(7),
		s.Height(34),
		s.Padding(0, 8, 0, 12),
		s.Radius(7, 7, 0, 0),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
		s.Background(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.BorderWidth(1, 1, 0, 1),
		s.BorderColor(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
		s.Checked(
			s.Background(activeTabBg),
			s.BorderColor(activeTabBorder),
			s.TextColor(s.Palette.Text),
			s.FontWeight(s.Semibold),
		),
	)

	tabTitleStyle = s.Of(
		s.FontSize(12.5),
		s.SingleLine(true),
		s.MaxWidth(230),
		s.Overflow(s.Clip),
	)

	tabIndicatorStyle = s.Of(
		s.Width(16),
		s.Height(18),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	)

	tabDotStyle = s.Of(
		s.Width(6),
		s.Height(6),
		s.Radius(999),
		s.NoShrink(true),
	)

	closeButtonStyle = s.Of(
		s.Width(18),
		s.Height(18),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Radius(4),
		s.TextColor(s.Transparent),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
	)

	addTabStyle = s.Of(
		s.Width(28),
		s.Height(34),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.AlignSelf(s.End),
		s.Padding(0),
		s.Radius(7),
		s.NoShrink(true),
		s.BorderWidth(0),
		s.Background(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	workStyle = s.Of(
		s.Direction(s.Vertical),
		s.Width(s.Fill),
		s.Grow(1),
		s.MinHeight(0),
	)

	toolbarStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(4),
		s.Height(34),
		s.Padding(0, 8),
		s.Background(toolbarBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(dividerColor),
	)

	menuButtonStyle = s.Of(
		s.Height(26),
		s.Padding(0, 8),
		s.Radius(5),
		s.BorderWidth(0),
		s.Background(s.Transparent),
		s.FontSize(13),
		s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	segTrackStyle = s.Of(
		s.Background(segTrackBg),
		s.BorderWidth(0),
		s.Padding(2),
		s.Radius(7),
		s.Gap(2),
	)

	segItemStyle = s.Of(
		s.Height(22),
		s.Padding(0, 9),
		s.Radius(5),
		s.FontSize(12),
		s.FontWeight(s.Medium),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.TextColor(s.Palette.Text)),
		s.Checked(s.Background(segActiveBg), s.TextColor(s.Palette.Text)),
	)

	viewModesStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(2),
		s.Padding(2),
		s.Radius(7),
		s.Background(segTrackBg),
		s.NoShrink(true),
	)

	modeButtonStyle = s.Of(
		s.Width(26),
		s.Height(22),
		s.Padding(0),
		s.Radius(5),
		s.NoShrink(true),
		s.BorderWidth(0),
		s.Background(s.Transparent),
		s.TextColor(s.Palette.TextMuted),
		s.Hover(s.TextColor(s.Palette.Text)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
	)

	modeButtonActiveStyle = s.Of(
		s.Background(segActiveBg),
		s.TextColor(s.Palette.Text),
	)

	contentAreaStyle = s.Of(
		s.Direction(s.Vertical),
		s.Grow(1),
		s.Width(s.Fill),
		s.MinHeight(0),
		s.Background(s.Palette.Background),
	)

	editorPaneStyle = s.Of(
		s.Direction(s.Vertical),
		s.Grow(1),
		s.Width(s.Fill),
		s.MinHeight(0),
		s.Padding(6, 8),
	)

	editorFillStyle = s.Of(
		s.Grow(1),
		s.Width(s.Fill),
		s.MinHeight(0),
	)

	previewPaneStyle = s.Of(
		s.Grow(1),
		s.Width(s.Fill),
		s.MinHeight(0),
	)

	previewColumnStyle = s.Of(
		s.Width(s.Fill),
		s.Padding(12, 20),
		s.Gap(10),
	)

	splitStyle = s.Of(
		s.Grow(1),
		s.Width(s.Fill),
		s.MinHeight(0),
	)

	statusStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(10),
		s.Height(26),
		s.Padding(0, 10),
		s.Background(statusBg),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(dividerColor),
	)

	bannerStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(10),
		s.Padding(9, 16),
		s.BorderWidth(0, 0, 1, 0),
		s.NoShrink(true),
	)

	bannerTextColStyle = s.Of(
		s.Direction(s.Vertical),
		s.Grow(1),
		s.MinWidth(0),
		s.Gap(2),
	)

	emptyPreviewStyle = s.Of(
		s.Direction(s.Vertical),
		s.Grow(1),
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Gap(8),
	)

	statusTextStyle = s.Of(
		s.FontSize(11),
		s.TextColor(s.Palette.TextMuted),
		s.NoWrap(true),
	)

	statusItemStyle = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(4),
	)
)

func themeLabel(m appearance.Mode) string {
	switch m {
	case appearance.Light:
		return "Claro"
	case appearance.Dark:
		return "Oscuro"
	default:
		return "Sistema"
	}
}

// view builds the window once. Everything that changes is bound to signals
// or lives in Show/For/DynamicOn children.
func (a *app) view() {
	c := ui.Current()
	a.ctx = c
	c.SetMenuPresentation(ui.PopoverMenus)
	a.applyUITheme(a.ws.Prefs().Mode)

	ui.Watch(a.themeMode.Get, func(mode string, _ string) {
		a.applyThemeMode(appearance.Mode(mode), true)
	})
	ui.Watch(a.fontSize.Get, func(size float32, _ float32) {
		for _, d := range a.docs {
			d.st.Font.Size = size
			d.st.Refresh()
		}
	})
	ui.Watch(a.activeIndex.Get, func(i int, _ int) {
		if a.ws.ActiveIndex() != i && a.ws.SetActiveIndex(i) {
			a.touch()
		}
	})
	ui.Watch(a.wordWrap.Get, func(wrap bool, _ bool) {
		for _, d := range a.docs {
			if d.st.SoftWrap != wrap {
				d.st.SoftWrap = wrap
				d.st.Refresh()
			}
		}
	})

	ui.Column().Style(pageStyle).Children(func() {
		a.titleBar()
		ui.DynamicOn(func() string {
			a.rev.Get()
			return a.ws.ActiveID()
		}, func(id string) {
			a.workArea(id)
		})
	})
	a.dialogs()
}

func (a *app) titleBar() {
	c := ui.Current()
	bar := c.TitleBar()
	size := c.Size()
	ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr {
		b := bar.Get()
		return s.Of(
			s.Direction(s.Horizontal),
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Gap(8),
			s.Height(max(b.Height, titleBarHeight)),
			s.Padding(0, b.Right+8, 0, b.Left+12),
			s.Background(chromeBg),
			s.NoShrink(true),
		)
	})).Children(func() {
		// Standalone application icon at the left, as in Windows 11 Notepad.
		// It must be made before TabsBase creates its list in this row.
		if appLogo != nil {
			ui.Image(appLogo).Style(s.Width(20), s.Height(20))
		} else {
			ui.Icon(iconNote).Style(s.Width(18), s.Height(18), s.TextColor(s.Palette.Accent))
		}
		ui.Box().Style(s.Width(2))
		tabs := ui.TabsBase(a.activeIndex)
		tabs.OnClose(func(i int) { a.closeTabFromTabs(i) })
		tabs.Reorder(func(from, to int) {
			if a.ws.MoveTab(from, to) {
				a.touch()
			}
		})
		tabs.List.Style(tabListStyle, s.MaxWidth(func() float32 {
			return max(size.Get().Width-210, 160)
		})).
			ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 3, ThumbWidth: 3}).
			Children(func() {
				ui.For(func() []tabItem {
					a.rev.Get()
					docs := a.ws.Docs()
					active := a.ws.ActiveID()
					items := make([]tabItem, 0, len(docs))
					for _, d := range docs {
						tip := d.Path
						if tip == "" {
							tip = d.Title()
						}
						items = append(items, tabItem{
							ID:       d.ID,
							Title:    d.Title(),
							Tooltip:  tip,
							Dirty:    d.Modified(),
							Active:   d.ID == active,
							Conflict: d.Conflict,
						})
					}
					return items
				}, func(t tabItem) string { return t.ID }, func(t tabItem) {
					hovered := ui.NewSignal(false)
					tabs.Tab().Label(t.Title).Tooltip(t.Tooltip).Style(tabStyle).
						OnHover(func(in bool) { hovered.Set(in) }).Children(func() {
						ui.Text(t.Title).Style(tabTitleStyle)
						ui.Box().Style(tabIndicatorStyle).Children(func() {
							ui.Show(func() bool { return hovered.Get() }, func() {
								tabs.CloseButton().Label("Cerrar pestaña").Tooltip("Cerrar pestaña").
									Style(closeButtonStyle).Children(func() {
									ui.Icon(iconClose).Style(s.Width(12), s.Height(12))
								})
							}, func() {
								ui.Show(func() bool { return t.Conflict }, func() {
									ui.Box().Style(tabDotStyle, s.Background(s.Palette.Danger))
								}, func() {
									ui.Show(func() bool { return t.Dirty }, func() {
										ui.Box().Style(tabDotStyle, s.Background(s.Palette.Accent))
									})
								})
							})
						})
					})
				})
			})
		ui.Button("").Label("Nueva pestaña").Tooltip("Nueva pestaña (Ctrl+N)").
			OnClick(a.newTab).Style(addTabStyle).Children(func() {
			ui.Icon(iconPlus).Style(s.Width(14), s.Height(14))
		})
		ui.Box().Style(s.Grow(1))
	})
}

func (a *app) menuButton(label string, build func(*ui.Menu)) {
	ui.Button(label).Label(label).Style(menuButtonStyle).Menu(build)
}

func (a *app) fileMenu(m *ui.Menu) {
	m.Item("Nueva pestaña").Shortcut(ui.Cmd, ui.KeyN).OnClick(a.newTab)
	m.Item("Abrir…").Shortcut(ui.Cmd, ui.KeyO).OnClick(a.openDialog)
	m.Separator()
	m.Item("Guardar").Shortcut(ui.Cmd, ui.KeyS).OnClick(a.saveActive)
	m.Item("Guardar como…").Shortcut(ui.Cmd|ui.Shift, ui.KeyS).OnClick(a.saveAsActive)
	m.Separator()
	m.Item("Cerrar pestaña").Shortcut(ui.Cmd, ui.KeyW).OnClick(a.closeActiveTab)
	m.Item("Salir").OnClick(func() {
		if a.win != nil {
			a.win.Close()
		} else {
			mygo.App.Quit()
		}
	})
}

func (a *app) runEditorCommand(cmd editor.Command) {
	if d := a.docs[a.ws.ActiveID()]; d != nil {
		d.st.Run(cmd)
	}
}

func (a *app) editMenu(m *ui.Menu) {
	m.Item("Deshacer").Shortcut(ui.Cmd, ui.KeyZ).OnClick(func() { a.runEditorCommand(editor.Undo) })
	m.Item("Rehacer").Shortcut(ui.Cmd|ui.Shift, ui.KeyZ).OnClick(func() { a.runEditorCommand(editor.Redo) })
	m.Separator()
	m.Item("Cortar").Shortcut(ui.Cmd, ui.KeyX).OnClick(func() { a.runEditorCommand(editor.Cut) })
	m.Item("Copiar").Shortcut(ui.Cmd, ui.KeyC).OnClick(func() { a.runEditorCommand(editor.Copy) })
	m.Item("Pegar").Shortcut(ui.Cmd, ui.KeyV).OnClick(func() { a.runEditorCommand(editor.Paste) })
	m.Separator()
	m.Item("Seleccionar todo").Shortcut(ui.Cmd, ui.KeyA).OnClick(func() { a.runEditorCommand(editor.SelectAll) })
}

func (a *app) viewMenu(m *ui.Menu) {
	mode := appearance.Mode(a.themeMode.Peek())
	m.Item("Ajuste de línea").Checked(a.ws.WordWrap()).Shortcut(ui.Alt, ui.KeyZ).OnClick(a.toggleWordWrap)
	m.Separator()
	m.Submenu("Tema", func(m *ui.Menu) {
		m.Item("Sistema").Radio(mode == appearance.System).OnClick(func() { a.setThemeMode(appearance.System) })
		m.Item("Claro").Radio(mode == appearance.Light).OnClick(func() { a.setThemeMode(appearance.Light) })
		m.Item("Oscuro").Radio(mode == appearance.Dark).OnClick(func() { a.setThemeMode(appearance.Dark) })
	})
	m.Separator()
	m.Item("Aumentar tamaño de fuente").Shortcut(ui.Cmd, ui.KeyEqual).OnClick(a.zoomIn)
	m.Item("Reducir tamaño de fuente").Shortcut(ui.Cmd, ui.KeyMinus).OnClick(a.zoomOut)
	m.Item("Restablecer tamaño de fuente").Shortcut(ui.Cmd, ui.Key0).OnClick(a.resetFont)
	core := a.ws.Active()
	if core != nil && core.Kind == documents.Markdown {
		m.Separator()
		m.Submenu("Vista", func(m *ui.Menu) {
			m.Item("Solo editor").Radio(core.ViewMode == documents.ViewEdit).OnClick(func() {
				a.setActiveViewMode(documents.ViewEdit)
			})
			m.Item("Vista dividida").Radio(core.ViewMode == documents.ViewSplit).OnClick(func() {
				a.setActiveViewMode(documents.ViewSplit)
			})
			m.Item("Solo vista previa").Radio(core.ViewMode == documents.ViewPreview).OnClick(func() {
				a.setActiveViewMode(documents.ViewPreview)
			})
		})
	}
}

func (a *app) workArea(id string) {
	d := a.docs[id]
	if d == nil {
		return
	}
	ui.Column().Style(workStyle).Children(func() {
		a.toolbar(d)
		a.autosaveBanner()
		a.noticeBanner()
		ui.Column().Style(contentAreaStyle).Children(func() {
			ui.DynamicOn(func() int {
				if d.kindSeg.Get() == 0 {
					return int(documents.ViewEdit)
				}
				return d.viewSeg.Get()
			}, func(mode int) {
				switch documents.ViewMode(mode) {
				case documents.ViewEdit:
					a.editorPane(d)
				case documents.ViewPreview:
					a.previewPane(d)
				default:
					ui.SplitPercent(a.splitPercent,
						func() { a.editorPane(d) },
						func() { a.previewPane(d) },
					).Style(splitStyle)
				}
			})
		})
		a.statusBar(d)
	})
}

func (a *app) toolbar(d *docUI) {
	ui.Row().Style(toolbarStyle).Children(func() {
		a.menuButton("Archivo", a.fileMenu)
		a.menuButton("Editar", a.editMenu)
		a.menuButton("Ver", a.viewMenu)
		ui.Box().Style(s.Grow(1))

		seg := ui.Segmented(d.kindSeg, "Texto sin formato", "Markdown")
		seg.Label("Tipo de documento")
		seg.Style(segTrackStyle)
		seg.Choice(0).Style(segItemStyle)
		seg.Choice(1).Style(segItemStyle)
		ui.Watch(d.kindSeg.Get, func(v int, _ int) {
			kind := documents.Text
			if v == 1 {
				kind = documents.Markdown
			}
			if d.core.Kind != kind {
				a.setDocKind(d, kind)
			}
		})

		ui.Show(func() bool { return d.kindSeg.Get() == 1 }, func() {
			ui.Row().Style(viewModesStyle).Children(func() {
				a.viewModeButton(d, documents.ViewEdit, iconPencil, "Solo editor")
				a.viewModeButton(d, documents.ViewSplit, iconSplit, "Vista dividida")
				a.viewModeButton(d, documents.ViewPreview, iconEye, "Solo vista previa")
			})
			ui.Watch(d.viewSeg.Get, func(v int, _ int) {
				if a.ws.SetViewMode(d.core.ID, documents.ViewMode(v)) {
					a.touch()
					a.scheduleAutosave()
				}
			})
		})
	})
}

func (a *app) viewModeButton(d *docUI, mode documents.ViewMode, icon *ui.SVG, label string) {
	ui.Button("").Label(label).Tooltip(label).OnClick(func() {
		a.setDocViewMode(d, mode)
	}).Style(modeButtonStyle, s.Dynamic(func() s.Attr {
		if d.viewSeg.Get() == int(mode) {
			return modeButtonActiveStyle
		}
		return s.Attr{}
	})).Children(func() {
		ui.Icon(icon).Style(s.Width(14), s.Height(14))
	})
}

func (a *app) editorPane(d *docUI) {
	ui.Column().Style(editorPaneStyle).Children(func() {
		ui.Watch(d.st.Version, func(_ uint64, _ uint64) {
			if a.ws.SetContent(d.core.ID, bufferRawText(d.buf)) {
				d.previewText.Set(d.buf.String())
				a.touch()
				a.scheduleAutosave()
			}
		})
		editor.View(d.st).Style(editorFillStyle).Focus()
	})
}

func (a *app) autosaveBanner() {
	ui.Show(func() bool { return a.autosaveError.Get() != "" }, func() {
		ui.Row().Style(bannerStyle, s.Background(dangerSoftBg), s.BorderColor(dangerBorder)).Children(func() {
			ui.Icon(iconAlert).Style(s.Width(16), s.Height(16), s.TextColor(dangerText), s.NoShrink(true))
			ui.Column().Style(bannerTextColStyle).Children(func() {
				ui.Text("No se pudo autoguardar el borrador").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(dangerText))
				ui.Text(func() string {
					errText := strings.TrimRight(a.autosaveError.Get(), ".")
					return errText + ". Tus cambios siguen en esta ventana; no la cierres hasta que se puedan guardar."
				}).Style(s.FontSize(12), s.TextColor(dangerText))
			})
			ui.Button("Reintentar").Label("Reintentar").OnClick(a.retrySaveNow).Style(menuButtonStyle, s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(dangerBorder), s.TextColor(dangerText))
		})
	})
}

func (a *app) noticeBanner() {
	ui.Show(func() bool { return a.noticeKind.Get() != "" }, func() {
		isErr := func() bool { return a.noticeKind.Get() == "error" }
		ui.Row().Style(bannerStyle, s.Dynamic(func() s.Attr {
			if isErr() {
				return s.Of(s.Background(dangerSoftBg), s.BorderColor(dangerBorder))
			}
			return s.Of(s.Background(warningSoftBg), s.BorderColor(warningBorder))
		})).Children(func() {
			ui.Show(isErr, func() {
				ui.Icon(iconAlert).Style(s.Width(16), s.Height(16), s.TextColor(dangerText), s.NoShrink(true))
			}, func() {
				ui.Icon(iconInfo).Style(s.Width(16), s.Height(16), s.TextColor(warningText), s.NoShrink(true))
			})
			ui.Column().Style(bannerTextColStyle).Children(func() {
				ui.Text(func() string { return a.noticeTitle.Get() }).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.Dynamic(func() s.Attr {
					if isErr() {
						return s.TextColor(dangerText)
					}
					return s.TextColor(warningText)
				}))
				ui.Show(func() bool { return a.noticeDetail.Get() != "" }, func() {
					ui.Text(func() string { return a.noticeDetail.Get() }).Style(s.FontSize(12), s.Dynamic(func() s.Attr {
						if isErr() {
							return s.TextColor(dangerText)
						}
						return s.TextColor(warningText)
					}))
				})
			})
			ui.Button("").Label("Cerrar aviso").Tooltip("Cerrar aviso").OnClick(a.dismissNotice).Style(closeButtonStyle).Children(func() {
				ui.Icon(iconClose).Style(s.Width(13), s.Height(13))
			})
		})
	})
}

func (a *app) previewPane(d *docUI) {
	ui.Show(func() bool { return strings.TrimSpace(d.previewText.Get()) == "" }, func() {
		ui.Column().Style(emptyPreviewStyle).Children(func() {
			ui.Icon(iconFileText).Style(s.Width(30), s.Height(30), s.TextColor(s.Palette.TextMuted))
			ui.Text("Nada que previsualizar todavía").Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
			ui.Text("Escribe algo de Markdown y aparecerá aquí.").Style(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
		})
	}, func() {
		ui.ScrollView().Style(previewPaneStyle).Children(func() {
			ui.Column().Style(previewColumnStyle).Children(func() {
				ui.DynamicOn(a.fontSize.Get, func(size float32) {
					preview.Preview(func() string { return d.previewText.Get() }, size).Style(s.Width(s.Fill))
				})
			})
		})
	})
}

func (a *app) statusBar(d *docUI) {
	ui.Row().Style(statusStyle).Children(func() {
		ui.Text(func() string {
			pos := d.st.CursorPos()
			words := len(strings.Fields(d.previewText.Get()))
			label := fmt.Sprintf("%d palabras", words)
			if words == 1 {
				label = "1 palabra"
			}
			return fmt.Sprintf("Línea %d, Col %d · %s", pos.Line+1, pos.Col+1, label)
		}).Style(statusTextStyle)
		ui.Box().Style(s.Grow(1))
		ui.Show(func() bool {
			a.rev.Get()
			return d.core.Conflict
		}, func() {
			ui.Text("Conflicto: el archivo cambió en el disco").Style(statusTextStyle, s.TextColor(s.Palette.Danger))
		}, func() {
			ui.Show(func() bool {
				return a.autosaveError.Get() != ""
			}, func() {
				ui.Row().Style(statusItemStyle).Children(func() {
					ui.Icon(iconAlert).Style(s.Width(13), s.Height(13), s.TextColor(dangerText))
					ui.Text("Error al guardar").Style(statusTextStyle, s.TextColor(dangerText))
				})
			}, func() {
				ui.Show(func() bool {
					return a.autosaved.Get()
				}, func() {
					ui.Row().Style(statusItemStyle).Children(func() {
						ui.Icon(iconCheck).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
						ui.Text("Autoguardado").Style(statusTextStyle)
					})
				}, func() {
					ui.Text("Guardando…").Style(statusTextStyle)
				})
			})
		})
		ui.Text("UTF-8").Style(statusTextStyle)
		ui.Text(func() string {
			a.rev.Get()
			if d.core.Kind == documents.Markdown {
				return "Markdown"
			}
			return "Texto sin formato"
		}).Style(statusTextStyle)
		ui.Text(func() string {
			pct := math.Round(float64(a.fontSize.Get()) / float64(appearance.DefaultFontSize) * 100)
			return fmt.Sprintf("%.0f %%", pct)
		}).Style(statusTextStyle)
	})
}

func (a *app) dialogs() {
	ui.AlertDialog(a.closeOpen,
		func() string { return a.closeTitle.Get() },
		func() string { return a.closeMessage.Get() },
		ui.AlertButton{Label: "Cancelar", OnClick: a.cancelClose},
		ui.AlertButton{Label: "Descartar", Destructive: true, OnClick: a.discardClose},
		ui.AlertButton{Label: "Guardar", OnClick: a.savePendingClose},
	)
	ui.AlertDialog(a.conflictOpen,
		"El archivo cambió en otro programa",
		func() string { return a.conflictMessage.Get() },
		ui.AlertButton{Label: "Cancelar", OnClick: a.cancelConflict},
		ui.AlertButton{Label: "Guardar como…", OnClick: a.conflictSaveAs},
		ui.AlertButton{Label: "Sobrescribir", Destructive: true, OnClick: a.conflictOverwrite},
	)
	ui.AlertDialog(a.errorOpen,
		func() string { return a.errorTitle.Get() },
		func() string { return a.errorDetail.Get() },
		ui.AlertButton{Label: "Aceptar"},
	)
}
