package ui

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/IsMikeTaken/mcat/internal/config"
)

// mcat --config doesn't catch signals. Instead, while there are unsaved changes it keeps them in a
// draft file beside the global config; closed by accident (a terminal closed, the process killed), the
// next mcat --config finds the draft and offers to restore or discard it. Saving, discarding or
// quitting cleanly removes it. The sample the preview draws lives in a fixed folder there too, reused
// by the next run rather than left behind.

// draftFile is the unsaved state of the editor, as kept on disk.
type draftFile struct {
	Path     string              `yaml:"path"` // the config file being edited
	When     time.Time           `yaml:"when"`
	Name     string              `yaml:"name"`
	From     string              `yaml:"from"`
	Markdown string              `yaml:"markdown"`
	Code     string              `yaml:"code"`
	Colors   map[string]string   `yaml:"colors,omitempty"`
	Tokens   map[string]string   `yaml:"tokens,omitempty"`
	Keys     map[string][]string `yaml:"keys,omitempty"`
	Sidebar  int                 `yaml:"sidebar_width"`
	MaxWidth int                 `yaml:"max_width"`
	Focus    string              `yaml:"focus"`
	Popup    string              `yaml:"copy_popup,omitempty"` // "on" or "off"; empty in older drafts
	Remember string              `yaml:"remember,omitempty"`   // the same
	Use      bool                `yaml:"use"`
	Advanced bool                `yaml:"advanced"`
}

// editorFiles separates recovery data by the absolute config file being edited.
func editorFiles(target string) (draft, sample string) {
	global := config.Path()
	if global == "" || !filepath.IsAbs(target) {
		return "", ""
	}
	id := fmt.Sprintf("%x", sha256.Sum256([]byte(target)))
	dir := filepath.Dir(global)
	return filepath.Join(dir, "drafts", id+".yaml"), filepath.Join(dir, ".preview", id)
}

func (c *configModel) snapshot() draftFile {
	return draftFile{Path: c.path, When: time.Now().Round(time.Second), Name: c.name, From: c.from, Markdown: c.markdown,
		Code: c.code, Colors: c.colors, Tokens: c.tokens, Keys: c.keys, Sidebar: c.sidebar, MaxWidth: c.maxW,
		Focus: c.focus, Popup: c.popup, Remember: c.remember, Use: c.use, Advanced: c.advanced}
}

// keepDraft writes the draft while there are unsaved changes and removes it once there are none.
// It only touches the disk when the draft changed.
func (c *configModel) keepDraft() {
	if c.draft == "" || c.found != nil { // no draft file (tests), or one found and not yet answered
		return
	}
	if len(c.changes()) == 0 {
		if c.drafted != nil {
			_ = os.Remove(c.draft)
			c.drafted = nil
		}
		return
	}
	d := c.snapshot()
	d.When = time.Time{} // compared without the time, so an unchanged draft isn't rewritten
	b, _ := yaml.Marshal(d)
	if bytes.Equal(b, c.drafted) {
		return
	}
	d.When = time.Now().Round(time.Second)
	out, _ := yaml.Marshal(d)
	if err := config.WriteAtomic(c.draft, out); err != nil {
		c.msg = styles.Warning.Wrap("! couldn't keep a draft: " + err.Error())
		return
	}
	c.drafted = b
}

// dropDraft removes the draft file: the changes were saved or discarded.
func (c *configModel) dropDraft() {
	if c.draft != "" {
		_ = os.Remove(c.draft)
	}
	c.drafted = nil
}

// setAside moves a draft that can't be restored to <draft>.bad, so the changes in it aren't lost, and
// says where it went.
func setAside(draft string) string {
	if draft == "" || os.Rename(draft, draft+".bad") != nil {
		return ""
	}
	return "; kept as " + config.TildePath(draft+".bad")
}

// findDraft reads a draft left by an editor that was closed with unsaved changes.
func findDraft(path string) (*draftFile, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var d draftFile
	if err := yaml.Unmarshal(b, &d); err != nil || d.Path == "" {
		return nil, fmt.Errorf("%s isn't a draft mcat can read", config.TildePath(path))
	}
	return &d, nil
}

// restore takes up the draft found at start. A draft for a theme that no longer exists is refused.
func (c *configModel) restore(d *draftFile) error {
	if !filepath.IsAbs(d.Path) || d.Path != c.path {
		return errors.New("draft belongs to a different config file")
	}
	if _, ok := c.s.Themes[d.From]; !ok {
		return fmt.Errorf("the draft copies %q, which isn't a theme any more", d.From)
	}
	c.name, c.from, c.markdown, c.code = d.Name, d.From, d.Markdown, d.Code
	c.colors, c.tokens, c.keys = orEmpty(d.Colors), orEmpty(d.Tokens), d.Keys
	maps.DeleteFunc(c.colors, func(n, _ string) bool { return !slices.Contains(paletteNames, n) }) // a hand-edited draft
	if c.keys == nil {
		c.keys = map[string][]string{}
	}
	c.sidebar, c.maxW, c.focus, c.use, c.advanced = d.Sidebar, d.MaxWidth, d.Focus, d.Use, d.Advanced
	if d.Popup != "" {
		c.popup = d.Popup
	}
	if d.Remember != "" {
		c.remember = d.Remember
	}
	c.buildRows()
	return nil
}

func orEmpty(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
