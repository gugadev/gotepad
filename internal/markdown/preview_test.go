package markdown

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestOptionsAreSafeAndSized(t *testing.T) {
	opts := Options(18)
	if opts.Theme == nil || opts.Theme.FontSize != 18 {
		t.Fatalf("theme = %+v", opts.Theme)
	}
	if opts.HTML != nil {
		t.Fatal("HTML rendering must stay disabled for previews")
	}
	if opts.LoadImage != nil {
		t.Fatal("automatic image loading must stay disabled for previews")
	}
}

func TestPreviewRendersMarkdown(t *testing.T) {
	src := ui.NewSignal("# Título\n\nTexto **fuerte**.")
	tt := ui.NewTester(func() {
		Preview(src.Get, 14)
	}, 480, 320)
	if !tt.HasText("Título") || !tt.HasText("fuerte") {
		t.Fatalf("preview texts = %q", tt.Texts())
	}
	src.Set("# Otro")
	tt.Frame()
	if !tt.HasText("Otro") || tt.HasText("Título") {
		t.Fatalf("preview did not follow source: %q", tt.Texts())
	}
}
