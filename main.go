package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"notepad-go/internal/appearance"
	"notepad-go/internal/documents"
	"notepad-go/internal/notepad"
	"notepad-go/internal/session"
)

// iconPNG is the square app icon derived from logo.png by
// scripts/icongen.go. Window.SetIcon shows it in the title bar and taskbar
// during development and on Linux/Windows; the build embeds it in the
// platform bundles too.
//
//go:embed resources/icon.png
var iconPNG []byte

func themeSource(m appearance.Mode) mygo.ThemeSource {
	switch m {
	case appearance.Light:
		return mygo.ThemeLight
	case appearance.Dark:
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

func (a *app) buildMenu() *mygo.Menu {
	mode := a.ws.Prefs().Mode
	items := map[appearance.Mode]*mygo.MenuItem{}
	mkTheme := func(m appearance.Mode, label string) *mygo.MenuItem {
		it := &mygo.MenuItem{
			ID:      "theme-" + string(m),
			Label:   label,
			Type:    mygo.MenuItemRadio,
			Checked: mode == m,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.setThemeMode(m) },
		}
		items[m] = it
		return it
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "Archivo", Submenu: []*mygo.MenuItem{
			{Label: "Nueva pestaña", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) { a.newTab() }},
			{Label: "Abrir…", Accelerator: "CmdOrCtrl+O", Click: func(*mygo.MenuItem, *mygo.Window) { a.openDialog() }},
			mygo.Separator(),
			{Label: "Guardar", Accelerator: "CmdOrCtrl+S", Click: func(*mygo.MenuItem, *mygo.Window) { a.saveActive() }},
			{Label: "Guardar como…", Accelerator: "CmdOrCtrl+Shift+S", Click: func(*mygo.MenuItem, *mygo.Window) { a.saveAsActive() }},
			mygo.Separator(),
			{Label: "Cerrar pestaña", Accelerator: "CmdOrCtrl+W", Click: func(*mygo.MenuItem, *mygo.Window) { a.closeActiveTab() }},
			{Role: mygo.RoleQuit, Label: "Salir"},
		}},
		{Label: "Editar", Submenu: []*mygo.MenuItem{
			{Role: mygo.RoleUndo, Label: "Deshacer"},
			{Role: mygo.RoleRedo, Label: "Rehacer"},
			mygo.Separator(),
			{Role: mygo.RoleCut, Label: "Cortar"},
			{Role: mygo.RoleCopy, Label: "Copiar"},
			{Role: mygo.RolePaste, Label: "Pegar"},
			{Role: mygo.RoleDelete, Label: "Eliminar"},
			mygo.Separator(),
			{Role: mygo.RoleSelectAll, Label: "Seleccionar todo"},
		}},
		{Label: "Ver", Submenu: []*mygo.MenuItem{
			mkTheme(appearance.System, "Tema del sistema"),
			mkTheme(appearance.Light, "Tema claro"),
			mkTheme(appearance.Dark, "Tema oscuro"),
			mygo.Separator(),
			{Label: "Vista", Submenu: []*mygo.MenuItem{
				{Label: "Solo editor", Click: func(*mygo.MenuItem, *mygo.Window) { a.setActiveViewMode(documents.ViewEdit) }},
				{Label: "Vista dividida", Click: func(*mygo.MenuItem, *mygo.Window) { a.setActiveViewMode(documents.ViewSplit) }},
				{Label: "Solo vista previa", Click: func(*mygo.MenuItem, *mygo.Window) { a.setActiveViewMode(documents.ViewPreview) }},
			}},
			mygo.Separator(),
			{Label: "Ajuste de línea", Accelerator: "Alt+Z", Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleWordWrap() }},
			mygo.Separator(),
			{Label: "Aumentar tamaño de fuente", Accelerator: "CmdOrCtrl+Plus", Click: func(*mygo.MenuItem, *mygo.Window) { a.zoomIn() }},
			{Label: "Reducir tamaño de fuente", Accelerator: "CmdOrCtrl+-", Click: func(*mygo.MenuItem, *mygo.Window) { a.zoomOut() }},
			{Label: "Restablecer tamaño de fuente", Accelerator: "CmdOrCtrl+0", Click: func(*mygo.MenuItem, *mygo.Window) { a.resetFont() }},
		}},
		{Role: mygo.RoleWindowMenu, Label: "Ventana"},
	})
	a.menu = menu
	a.themeItems = items
	return menu
}

func (a *app) createWindow() {
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           a.windowTitle(),
		Width:           960,
		Height:          640,
		MinWidth:        640,
		MinHeight:       420,
		StateKey:        "main",
		TitleBarStyle:   mygo.TitleBarHidden,
		TitleBarHeight:  titleBarHeight,
		AutoHideMenuBar: true,
		BackgroundColor: "light-dark(#f9f9f9, #272727)",
		Content:         ui.View(a.view),
	})
	if len(a.iconPNG) > 0 {
		if err := a.win.SetIcon(a.iconPNG); err != nil {
			log.Printf("notepad-go: no se pudo establecer el icono: %v", err)
		}
	}
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.flushSession() {
			e.PreventDefault()
		}
	})
	a.deferMessages = false
	a.flushPendingMessages()
}

func (a *app) openFromSystem(path string) {
	open := func() {
		if err := a.openPath(path); err != nil {
			a.showError("No se pudo abrir", err.Error())
		}
	}
	if a.win != nil {
		a.win.Update(open)
	} else {
		open()
	}
}

func (a *app) openInitialArgs(args []string, quiet bool) {
	for _, arg := range args {
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}
		abs, err := filepath.Abs(arg)
		if err != nil {
			abs = arg
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			if !quiet {
				a.showError("No se pudo abrir", "No se encontró el archivo: "+arg)
			}
			continue
		}
		if _, ok := documents.KindForPath(abs); !ok {
			if !quiet {
				a.showError("No se pudo abrir", documents.ErrUnsupportedExtension.Error()+": "+filepath.Base(abs))
			}
			continue
		}
		if err := a.openPath(abs); err != nil && !quiet {
			a.showError("No se pudo abrir", err.Error())
		}
	}
}

func (a *app) openSecondInstanceArgs(args []string, workingDir string) {
	// The first argument is the executable of the second launch; only open
	// supported document paths among the rest.
	for _, arg := range args {
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}
		p := arg
		if workingDir != "" && !filepath.IsAbs(p) {
			p = filepath.Join(workingDir, p)
		}
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		if _, ok := documents.KindForPath(p); !ok {
			continue
		}
		a.openFromSystem(p)
	}
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatal(err)
	}
	store := session.NewStore(dataDir)
	rec := store.LoadLatest()
	st := rec.State

	ws := notepad.New(appearance.Default())
	ws.Restore(st)

	a := newApp(ws, store, func(mode appearance.Mode) {
		mygo.Theme.SetSource(themeSource(mode))
	})
	a.iconPNG = iconPNG
	if len(rec.Warnings) > 0 {
		title := "No se pudo recuperar el borrador anterior"
		if len(st.Tabs) > 0 {
			title = "Se recuperó una copia de seguridad del borrador"
		}
		a.showNotice("warning", title, strings.Join(rec.Warnings, " ")+" Los archivos se conservan en "+dataDir+".")
	}
	// Apply the saved appearance before the first window is created so it
	// opens already in the right theme.
	mygo.Theme.SetSource(themeSource(ws.Prefs().Mode))
	mygo.App.SetMenu(a.buildMenu())
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		a.flushSession()
	})
	mygo.App.OnDidBecomeActive(func() {
		a.refreshConflicts()
	})
	mygo.App.OnOpenFile(func(path string) {
		a.openFromSystem(path)
	})
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		a.openSecondInstanceArgs(args, workingDir)
		if a.win != nil {
			a.win.Update(func() {
				a.win.Show()
				a.win.Focus()
			})
		}
	})

	// Files passed on the command line open before the window is built so
	// its title and tabs already show them. Defer native error dialogs until
	// the window is ready and App.Run has started.
	a.deferMessages = true
	a.openInitialArgs(os.Args[1:], false)

	mygo.App.WhenReady(func() {
		a.createWindow()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
