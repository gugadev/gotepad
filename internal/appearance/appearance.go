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
// NoWordWrap keeps the zero value aligned with the default (word wrap enabled)
// so older sessions without the field restore with wrapping turned on.
type State struct {
	Mode       Mode    `json:"mode"`
	FontSize   float32 `json:"fontSize"`
	NoWordWrap bool    `json:"noWordWrap,omitempty"`
}

// WordWrap reports whether soft line wrapping is enabled.
func (s State) WordWrap() bool { return !s.NoWordWrap }

// Default returns the initial preferences: follow the system, 14px text,
// word wrap enabled.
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
// palette follows the Windows 11 Notepad-inspired design from the Rust/GPUI
// version, with matching light and dark variants.
func Theme(dark bool) *ui.Theme {
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
		t.Background = s.Hex("#272727")
		t.Surface = s.Hex("#2b2b2b")
		t.SurfaceHover = s.Hex("#333333")
		t.SurfacePressed = s.Hex("#3f3f3f")
		t.Border = s.Hex("#333333")
		t.BorderStrong = s.Hex("#474747")
		t.Text = s.Hex("#f2f2f2")
		t.TextMuted = s.Hex("#9a9a9a")
		t.Accent = s.Hex("#4cc2ff")
		t.AccentHover = s.Hex("#66ccff")
		t.AccentPressed = s.Hex("#3ba9e6")
		t.AccentText = s.Hex("#001e33")
		t.Selection = s.Hex("#264f78")
		t.Focus = s.Hex("#4cc2ff")
		t.Scrollbar = s.Hex("#5a5a5a")
		t.Danger = s.Hex("#c42b1c")
		t.Warning = s.Hex("#f3d38a")
		t.Success = s.Hex("#5ed195")
	} else {
		t = ui.LightTheme()
		t.Background = s.Hex("#f9f9f9")
		t.Surface = s.Hex("#ffffff")
		t.SurfaceHover = s.Hex("#e4edf5")
		t.SurfacePressed = s.Hex("#d7e4ef")
		t.Border = s.Hex("#d9e2ec")
		t.BorderStrong = s.Hex("#bfcfdd")
		t.Text = s.Hex("#1b1b1b")
		t.TextMuted = s.Hex("#6b6b6b")
		t.Accent = s.Hex("#005fb8")
		t.AccentHover = s.Hex("#1b6ec2")
		t.AccentPressed = s.Hex("#004c99")
		t.AccentText = s.Hex("#ffffff")
		t.Selection = s.Hex("#add6ff")
		t.Focus = s.Hex("#005fb8")
		t.Scrollbar = s.Hex("#c2c2c2")
		t.Danger = s.Hex("#c42b1c")
		t.Warning = s.Hex("#6b5200")
		t.Success = s.Hex("#0f7b0f")
	}
	t.FontSize = DefaultFontSize
	t.Radius = 8
	return t
}
