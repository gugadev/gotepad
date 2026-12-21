// Package appearance holds the user's appearance preferences and the
// themes derived from them. It has no dependency on the desktop APIs so
// it can be tested without a window.
package appearance

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Mode is the appearance selected by the user.
type Mode string

const (
	// System follows the operating system's light or dark appearance.
	System Mode = "system"
	// Light always uses the light appearance.
	Light Mode = "light"
	// Dark always uses the dark appearance.
	Dark Mode = "dark"
)

// Font size limits, in DIPs. The editor starts at DefaultFontSize.
const (
	DefaultFontSize float32 = 14
	MinFontSize     float32 = 8
	MaxFontSize     float32 = 32
	FontStep        float32 = 1
)

// State is the persisted appearance configuration.
type State struct {
	Mode     Mode    `json:"mode"`
	FontSize float32 `json:"fontSize"`
}

// Default returns the initial preferences: follow the system, 14px text.
func Default() State {
	return State{Mode: System, FontSize: DefaultFontSize}
}

// Normalized returns s with a valid mode and a clamped font size.
func (s State) Normalized() State {
	switch s.Mode {
	case System, Light, Dark:
	default:
		s.Mode = System
	}
	if math.IsNaN(float64(s.FontSize)) || math.IsInf(float64(s.FontSize), 0) || s.FontSize == 0 {
		s.FontSize = DefaultFontSize
	}
	s.FontSize = RoundFontSize(s.FontSize)
	return s
}

// RoundFontSize rounds a size to whole DIPs and clamps it to the supported
// range.
func RoundFontSize(size float32) float32 {
	if math.IsNaN(float64(size)) || math.IsInf(float64(size), 0) {
		return DefaultFontSize
	}
	size = float32(math.Round(float64(size)))
	if size < MinFontSize {
		return MinFontSize
	}
	if size > MaxFontSize {
		return MaxFontSize
	}
	return size
}

// ZoomIn returns the next larger font size.
func ZoomIn(size float32) float32 { return RoundFontSize(RoundFontSize(size) + FontStep) }

// ZoomOut returns the next smaller font size.
func ZoomOut(size float32) float32 { return RoundFontSize(RoundFontSize(size) - FontStep) }

// ResetFont returns the default font size.
func ResetFont() float32 { return DefaultFontSize }

// Theme returns the MyGo native UI theme for the given appearance. The
// palette follows a minimal note editor: dark content surfaces, quiet
// chrome, blue accent and clear secondary text, with a matching light
// variant for daylight use.
func Theme(dark bool) *ui.Theme {
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
		t.Background = s.Hex("#272727")
		t.Surface = s.Hex("#2d2d2d")
		t.SurfaceHover = s.Hex("#363636")
		t.SurfacePressed = s.Hex("#404040")
		t.Border = s.Hex("#3a3a3a")
		t.BorderStrong = s.Hex("#555555")
		t.Text = s.Hex("#f2f2f2")
		t.TextMuted = s.Hex("#a0a0a0")
		t.Accent = s.Hex("#4daafc")
		t.AccentHover = s.Hex("#70bfff")
		t.AccentPressed = s.Hex("#3b93df")
		t.AccentText = s.Hex("#0b1f33")
		t.Selection = s.RGBA(77, 170, 252, 0.30)
		t.Focus = s.Hex("#4daafc")
		t.Scrollbar = s.Hex("#5c5c5c")
		t.Danger = s.Hex("#ff7b72")
		t.Warning = s.Hex("#e3b341")
		t.Success = s.Hex("#5ed195")
	} else {
		t = ui.LightTheme()
		t.Background = s.Hex("#ffffff")
		t.Surface = s.Hex("#ededed")
		t.SurfaceHover = s.Hex("#e4e4e4")
		t.SurfacePressed = s.Hex("#d8d8d8")
		t.Border = s.Hex("#dcdcdc")
		t.BorderStrong = s.Hex("#b5b5b5")
		t.Text = s.Hex("#1f1f1f")
		t.TextMuted = s.Hex("#666666")
		t.Accent = s.Hex("#0067c0")
		t.AccentHover = s.Hex("#1976c9")
		t.AccentPressed = s.Hex("#005a9e")
		t.AccentText = s.Hex("#ffffff")
		t.Selection = s.RGBA(0, 103, 192, 0.22)
		t.Focus = s.Hex("#0067c0")
		t.Scrollbar = s.Hex("#b0b0b0")
		t.Danger = s.Hex("#c42b1c")
		t.Warning = s.Hex("#8a5a00")
		t.Success = s.Hex("#0f7b0f")
	}
	t.FontSize = DefaultFontSize
	t.Radius = 8
	return t
}
