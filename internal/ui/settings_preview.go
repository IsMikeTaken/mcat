package ui

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
)

// previewDepths are what the preview can show the theme as: the colours of other terminals.
var previewDepths = []struct {
	name string
	prof colorprofile.Profile
}{{"truecolor", colorprofile.TrueColor}, {"256 colours", colorprofile.ANSI256}, {"16 colours", colorprofile.ANSI}, {"no colour", colorprofile.ASCII}}

// startPreview writes the sample to a temporary folder and opens the real viewer on it.
func (c *configModel) startPreview(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	c.sampleDir = dir
	entries, _ := sampleFS.ReadDir("sample")
	for _, e := range entries {
		b, _ := sampleFS.ReadFile("sample/" + e.Name())
		if err := os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644); err != nil {
			return err
		}
	}
	ps := c.s
	ps.File, ps.Focus, ps.Orphans = "", "files", nil // the preview never saves anything, nor asks
	ps.Theme, ps.ThemeName = c.theme(), "draft-0"
	c.preview = newModel(dir, discover(dir), filepath.Join(dir, "guide.md"), ps)
	return nil
}

// restyle shows the draft in the preview: a new name each time, so a cached render of an older draft
// isn't reused.
func (c *configModel) restyle() tea.Cmd {
	c.gen++
	c.preview.sideW, c.preview.maxW = c.sidebar, c.maxW
	c.preview.setTheme(c.theme(), fmt.Sprintf("draft-%d", c.gen))
	_, cmd := c.preview.Update(previewRefresh{})
	return cmd
}

type previewRefresh struct{}

// showcase puts a find, a picked link and the overlay chosen with o on the preview, once it has a document.
func (c *configModel) showcase() {
	p := c.preview
	if p.doc == nil {
		return
	}
	if p.find.Value() == "" {
		p.find.SetValue("render")
		p.search()
		if len(p.doc.Links) > 0 {
			p.link = 0
		}
	}
	p.showHelp, p.picking = c.over2 == 1, c.over2 == 2
	if p.showHelp && p.fullHelp == nil {
		p.refreshHelp()
	}
}

func (c *configModel) previewLabel(w int) string {
	overlays := []string{"no overlay", "help", "theme picker"}
	return pad(c.chrome.Pane.Label.Wrap(" live preview")+c.chrome.Muted.Wrap(" · as "+previewDepths[c.depth].name+" (p) · "+overlays[c.over2]+" (o)"), w)
}

// previewLines is the real mcat view at w×h, brought down to the chosen colour depth.
func (c *configModel) previewLines(w, h int) []string {
	if c.preview.w != w || c.preview.h != h {
		return []string{pad(c.chrome.Muted.Wrap(" sizing…"), w)}
	}
	v := c.preview.page.Paint(c.preview.view(), c.preview.w)
	if p := previewDepths[c.depth].prof; p != colorprofile.TrueColor {
		var b bytes.Buffer
		cw := &colorprofile.Writer{Forward: &b, Profile: p}
		_, _ = cw.WriteString(v)
		v = b.String()
	}
	return strings.Split(v, "\n")
}
