package appearance

import "testing"

func TestNormalized(t *testing.T) {
	tests := []struct {
		in   State
		want State
	}{
		{State{}, Default()},
		{State{Mode: Mode("purple"), FontSize: -4}, State{Mode: System, FontSize: MinFontSize}},
		{State{Mode: Dark, FontSize: 999}, State{Mode: Dark, FontSize: MaxFontSize}},
		{State{Mode: Light, FontSize: 15}, State{Mode: Light, FontSize: 15}},
	}
	for _, tt := range tests {
		if got := tt.in.Normalized(); got != tt.want {
			t.Errorf("%+v.Normalized() = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestZoom(t *testing.T) {
	if got := ZoomIn(DefaultFontSize); got != 15 {
		t.Errorf("ZoomIn(14) = %v", got)
	}
	if got := ZoomOut(DefaultFontSize); got != 13 {
		t.Errorf("ZoomOut(14) = %v", got)
	}
	if got := ZoomOut(MinFontSize); got != MinFontSize {
		t.Errorf("ZoomOut(min) = %v", got)
	}
	if got := ZoomIn(MaxFontSize); got != MaxFontSize {
		t.Errorf("ZoomIn(max) = %v", got)
	}
	if got := ResetFont(); got != DefaultFontSize {
		t.Errorf("ResetFont() = %v", got)
	}
}

func TestThemes(t *testing.T) {
	light, dark := Theme(false), Theme(true)
	if light.Dark || !dark.Dark {
		t.Fatalf("theme darkness wrong: light=%v dark=%v", light.Dark, dark.Dark)
	}
	for _, th := range []*struct {
		dark bool
		size float32
	}{{light.Dark, light.FontSize}, {dark.Dark, dark.FontSize}} {
		if th.size != DefaultFontSize {
			t.Errorf("theme font size = %v, want %v", th.size, DefaultFontSize)
		}
	}
}
