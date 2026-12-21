// Package markdown wraps MyGo's native Markdown view with safe defaults for
// document previews: raw HTML is shown as text and no images or remote
// resources are loaded automatically.
package markdown

import (
	"github.com/egoist/mygo/ui"
	md "github.com/egoist/mygo/ui/markdown"
)

// Options returns the preview options for a font size. HTML and LoadImage
// are deliberately left unset, so raw HTML renders as text and images show
// only their alt text instead of fetching local or remote resources.
func Options(fontSize float32) *md.Options {
	return &md.Options{
		Theme: &md.Theme{FontSize: fontSize},
	}
}

// Preview shows Markdown from src, following it as it changes.
func Preview(src func() string, fontSize float32) ui.Element {
	return md.View(src, Options(fontSize)).Element
}
