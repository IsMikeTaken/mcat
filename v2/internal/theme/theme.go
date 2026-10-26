// Package theme turns a colour theme into the escape sequences and styles the viewer draws with: the
// built-in themes, the HSL and contrast arithmetic they are made with, and the compiled Styles.
package theme

import (
	"image/color"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	"charm.land/glamour/v2/ansi"
	glamourstyles "charm.land/glamour/v2/styles"
	"charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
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

// Theme is a palette plus the renderer styles that go with it. A theme with Tokens is drawn from them;
// one without derives them from its palette. Markdown and Code name glamour and chroma styles; empty
// means they are generated from the tokens too.
type Theme struct {
	Palette
	Markdown string // glamour style
	Code     string // chroma style
	Tokens   *Tokens
	Light    bool // made for a light terminal; a theme with a named markdown style says so by "light"
}

// IsLight reports a theme made for a light terminal: it is listed under Light and tints the status bar there.
func (t Theme) IsLight() bool { return t.Light || t.Markdown == "light" }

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

func col(c string) color.Color {
	if c == "" {
		return lipgloss.NoColor{}
	}
	return lipgloss.Color(c)
}

// Styles is everything mark2 draws with, built once per theme by NewStyles and grouped by where it
// shows. Hot paths use the compiled sgr pairs; nothing outside NewStyles builds a style.
type Styles struct {
	Text, Muted, Faint, Accent SGR // Accent is bold: "you are here", keys, the focused pane
	Success, Warning, Error    SGR

	Pane struct {
		Label, LabelFocus, Crumb, CrumbEnd SGR
		Marker, Rule, Thumb                string // ▌ before the focused label, the sidebar's rule, a scrollbar thumb
	}
	List struct {
		Cursor, CursorBlur, Here SGR // the cursor row when the pane has focus and when it hasn't; the open file or heading being read
		Rail                     string
	}
	Doc struct {
		Selection, Link, Match, Current, H1Rule SGR
	}
	Table struct {
		Head, Rule, Code, Strong, Emph, Link SGR
	}
	Code struct {
		Rail, Label, Bg SGR // Bg is the block's surface, put back after each reset in the highlighted code
	}
	Status struct {
		Bar, Mode, Dim, Key, MeterOn, MeterOff SGR
	}
	Overlay struct {
		Edge, Title, Tab SGR
		Scrim            string // dims the screen behind an overlay
	}
	Help help.Styles
	Grid table.Styles // the lint, link and heading lists (bubbles table)
	Find textinput.Styles

	Markdown  *ansi.StyleConfig
	Syntax    *chroma.Style
	Generated bool // the markdown style comes from the tokens: loadDoc rules H1s and centres breaks
}

// NewStyles builds the styles for t. tint paints the status bar, for a theme made for the terminal's
// background. basic is a terminal with 16 colours: surfaces are dropped there and highlights turn to
// reverse video, since the nearest of 16 colours is rarely a good stand-in for a subtle tone.
func NewStyles(t Theme, tint, basic bool) Styles {
	k, base := t.Resolved(), lipgloss.NewStyle()
	fg := func(c string) lipgloss.Style { return base.Foreground(col(c)) }
	soft := func(c string) lipgloss.Style { return fg(c).Faint(c == "") } // secondary text: faint when it's the terminal's colour
	// fill is a highlight: background bg under text fgc, or reverse video when there's no colour for it
	fill := func(s lipgloss.Style, bg, fgc string) lipgloss.Style {
		if bg == "" || basic {
			return s.Reverse(true)
		}
		return s.Background(col(bg)).Foreground(col(fgc))
	}
	// line is a rule's colour: on 16 colours a dark border lands on black, so it's the terminal's own, faint
	line := func(c string) lipgloss.Style {
		if basic {
			return base.Faint(true)
		}
		return soft(c)
	}
	surface := func(s lipgloss.Style, bg string) lipgloss.Style {
		if bg == "" || basic {
			return s
		}
		return s.Background(col(bg))
	}

	var st Styles
	st.Text, st.Muted, st.Faint = compile(fg(k.Text)), compile(soft(k.TextMuted)), compile(soft(k.TextFaint))
	st.Accent = compile(fg(k.Accent).Bold(true))
	st.Success, st.Warning, st.Error = compile(fg(k.Success)), compile(fg(k.Warning).Bold(true)), compile(fg(k.Error).Bold(true))

	st.Pane.Label, st.Pane.LabelFocus = compile(soft(k.TextFaint)), st.Accent
	st.Pane.Crumb, st.Pane.CrumbEnd = st.Muted, compile(fg(k.Text).Bold(true))
	st.Pane.Marker = fg(k.Accent).Render("▌")
	st.Pane.Rule = line(k.BorderSubtle).Render("│")
	st.Pane.Thumb = soft(k.TextMuted).Render("┃")

	cursor := fill(base, k.SelBg, k.SelFg)
	st.List.Cursor = compile(cursor)
	st.List.CursorBlur = compile(base.Faint(true).Reverse(true))
	if k.Surface != "" && !basic {
		st.List.CursorBlur = compile(base.Background(col(k.Surface)).Foreground(col(k.TextSecondary)))
	}
	st.List.Here = st.Accent
	st.List.Rail = fill(fg(k.Accent), k.SelBg, k.Accent).Render("▌")

	st.Doc.Selection = compile(cursor)
	st.Doc.Link = compile(cursor.Underline(true))
	st.Doc.Match = compile(fill(base, k.Match, k.MatchFg))
	st.Doc.Current = compile(fill(base, k.MatchActive, k.OnAccent).Bold(true).Underline(true))
	st.Doc.H1Rule = compile(fg(k.Accent))

	st.Table.Head, st.Table.Rule = compile(fg(k.Text).Bold(true)), compile(line(k.Border))
	st.Table.Code = compile(surface(fg(k.CodeFg), k.CodeBg))
	st.Table.Strong, st.Table.Emph = compile(fg(k.Text).Bold(true)), compile(fg(k.Text).Italic(true))
	st.Table.Link = compile(fg(k.Link).Underline(true))

	st.Code.Rail = compile(line(k.BlockBorder))
	st.Code.Label = compile(surface(soft(k.TextFaint), k.BlockBg))
	st.Code.Bg = compile(surface(base, k.BlockBg))

	bar := base
	if tint {
		bar = surface(bar, k.StatusBg)
	}
	st.Status.Bar = compile(bar.Foreground(col(k.StatusFg)))
	st.Status.Mode = compile(bar.Foreground(col(k.Accent)).Bold(true))
	st.Status.Dim = compile(bar.Foreground(col(k.TextMuted)).Faint(k.TextMuted == ""))
	st.Status.Key = compile(bar.Foreground(col(k.StatusKey)).Bold(true))
	st.Status.MeterOn = compile(bar.Foreground(col(k.Accent)))
	st.Status.MeterOff = compile(bar.Foreground(col(k.TextFaint)).Faint(k.TextFaint == ""))

	st.Overlay.Edge = compile(line(k.Border))
	st.Overlay.Title = st.Accent
	st.Overlay.Tab = st.Muted
	st.Overlay.Scrim = strings.TrimSuffix(base.Faint(true).Render("\x00"), "\x00\x1b[m")

	key, desc := fg(k.StatusKey).Bold(true), soft(k.TextMuted)
	st.Find = textinput.DefaultStyles(true)
	st.Find.Focused.Prompt, st.Find.Focused.Text, st.Find.Cursor.Color = soft(k.TextMuted), fg(k.Text), col(k.Accent)
	st.Grid = table.Styles{
		Header:   fg(k.Accent).Bold(true).PaddingRight(2).Border(lipgloss.NormalBorder(), false, false, true).BorderForeground(col(k.BorderSubtle)),
		Cell:     base.PaddingRight(2),
		Selected: cursor,
	}
	st.Help = help.Styles{ShortKey: key, ShortDesc: desc, ShortSeparator: desc, FullKey: key, FullDesc: desc, FullSeparator: desc, Ellipsis: desc}

	st.Markdown, st.Generated = glamourstyles.DefaultStyles[t.Markdown], t.Markdown == ""
	if st.Generated {
		st.Markdown = MarkdownStyle(k, t.IsLight(), basic)
	}
	st.Syntax = t.Syntax()
	return st
}

// Syntax is the theme's chroma style: the named one, or one made from its tokens.
func (t Theme) Syntax() *chroma.Style {
	if t.Code != "" {
		return chromastyles.Get(t.Code)
	}
	return syntaxStyle(t.Resolved())
}

// Swatch shows a theme's main colours as blocks, for the theme picker. Built once at startup.
func Swatch(t Theme) string {
	k := t.Resolved()
	if k.Accent == "" {
		return compile(lipgloss.NewStyle().Faint(true)).Wrap("terminal colours")
	}
	var b strings.Builder
	for _, c := range []string{k.Accent, k.Accent2, k.Accent3, k.MatchActive, k.TextMuted} {
		b.WriteString(compile(lipgloss.NewStyle().Foreground(lipgloss.Color(c))).Wrap("██"))
	}
	return b.String()
}

// Reset ends every style: a line drawn from styled pieces ends with it, so nothing leaks into the next.
const Reset = "\x1b[0m"
