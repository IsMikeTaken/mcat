// Package theme turns a colour theme into the escape sequences and styles the viewer draws with: the
// built-in themes, the HSL and contrast arithmetic they are made with, and the compiled Styles.
package theme

import (
	"strings"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/lipgloss"
)

// Palette is a theme's semantic colours: hex ("#ff79c6") or an ANSI number ("5"); empty means the terminal's own.
type Palette struct {
	Text           string `yaml:"text"`
	Muted          string `yaml:"muted"`
	Accent         string `yaml:"accent"`
	BorderActive   string `yaml:"border_active"`
	BorderInactive string `yaml:"border_inactive"`
	Selection      string `yaml:"selection"` // background of cursor, selection and picked link
	Match          string `yaml:"match"`     // background of find matches
	CodeBorder     string `yaml:"code_border"`
	Warning        string `yaml:"warning"`
}

// Theme is a palette plus the renderer styles that go with it.
type Theme struct {
	Palette
	Markdown string // glamour style
	Code     string // chroma style
}

// Fields lists the palette by config name, for validation.
func (p *Palette) Fields() map[string]*string {
	return map[string]*string{
		"text": &p.Text, "muted": &p.Muted, "accent": &p.Accent, "border_active": &p.BorderActive,
		"border_inactive": &p.BorderInactive, "selection": &p.Selection, "match": &p.Match,
		"code_border": &p.CodeBorder, "warning": &p.Warning,
	}
}

// SGR is a style compiled to its opening and closing escape codes, so drawing is plain string building.
type SGR struct{ On, Off string }

func (c SGR) Wrap(s string) string { return c.On + s + c.Off }

func compile(s lipgloss.Style) SGR {
	on, off, _ := strings.Cut(s.Render("\x00"), "\x00")
	return SGR{on, off}
}

// Styles is everything the UI draws with, built once per theme by NewStyles.
type Styles struct {
	Text, Muted, Warning, Pill      SGR
	Border, BorderActive            SGR
	Title, TitleActive, Thumb       SGR
	Cursor, Mark                    SGR // list rows
	Selection, Link, Match, Current SGR // document highlights
	CodeBorder, CodeLabel           SGR
	CodeBox                         lipgloss.Style
	Help                            help.Styles
	Grid                            table.Styles // the lint and link lists (bubbles table)
	Markdown, Code                  string
}

// NewStyles compiles a theme into the escape pairs and Lip Gloss styles the UI draws with.
func NewStyles(t Theme) Styles {
	color := func(c string) lipgloss.TerminalColor {
		if c == "" {
			return lipgloss.NoColor{}
		}
		return lipgloss.Color(c)
	}
	p, base := t.Palette, lipgloss.NewStyle()
	fg := func(c string) lipgloss.Style { return base.Foreground(color(c)) }
	// a highlight uses its colour as background when there is one, otherwise reverse video
	hl := func(c string) lipgloss.Style {
		if c == "" {
			return base.Reverse(true)
		}
		return base.Background(color(c)).Foreground(lipgloss.Color(onColor(c)))
	}
	inactive := fg(p.BorderInactive)
	if p.BorderInactive == "" {
		inactive = inactive.Faint(true)
	}
	muted := fg(p.Muted)
	if p.Muted == "" {
		muted = muted.Faint(true)
	}
	selection := base.Reverse(true)
	if p.Selection != "" {
		selection = base.Background(color(p.Selection)).Foreground(color(p.Text))
	}
	keyStyle := fg(p.Accent).Bold(true)
	return Styles{
		Text:         compile(fg(p.Text)),
		Muted:        compile(muted),
		Warning:      compile(fg(p.Warning).Bold(true)),
		Pill:         compile(hl(p.Accent).Bold(true)),
		Border:       compile(inactive),
		BorderActive: compile(fg(p.BorderActive)),
		Title:        compile(inactive),
		TitleActive:  compile(fg(p.Accent).Bold(true)),
		Thumb:        compile(fg(p.Accent)),
		Cursor:       compile(selection),
		Mark:         compile(fg(p.Accent).Bold(true)),
		Selection:    compile(selection),
		Link:         compile(selection.Underline(true)),
		Match:        compile(hl(p.Match)),
		Current:      compile(hl(p.Match).Underline(true).Bold(true)),
		CodeBorder:   compile(fg(p.CodeBorder)),
		CodeLabel:    compile(fg(p.Accent).Bold(true)),
		CodeBox:      base.Border(lipgloss.RoundedBorder(), false, true, true, true).BorderForeground(color(p.CodeBorder)).Padding(0, 1),
		Grid: table.Styles{
			Header:   fg(p.Accent).Bold(true).PaddingRight(2).Border(lipgloss.NormalBorder(), false, false, true).BorderForeground(color(p.BorderInactive)),
			Cell:     base.PaddingRight(2),
			Selected: selection,
		},
		Help:     help.Styles{ShortKey: keyStyle, ShortDesc: muted, ShortSeparator: muted, FullKey: keyStyle, FullDesc: muted, FullSeparator: muted, Ellipsis: muted},
		Markdown: t.Markdown,
		Code:     t.Code,
	}
}

// Swatch shows a theme's main colours as blocks, for the theme picker. Built once at startup.
func Swatch(t Theme) string {
	if t.Accent == "" {
		return compile(lipgloss.NewStyle().Faint(true)).Wrap("terminal colours")
	}
	var b strings.Builder
	for _, c := range []string{t.Accent, t.BorderActive, t.Match, t.Warning, t.Muted} {
		b.WriteString(compile(lipgloss.NewStyle().Foreground(lipgloss.Color(c))).Wrap("██"))
	}
	return b.String()
}

// Reset ends every style: a line drawn from styled pieces ends with it, so nothing leaks into the next.
const Reset = "\x1b[0m"
