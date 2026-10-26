package main

import (
	"reflect"
	"strings"

	"charm.land/glamour/v2/ansi"
	glamourstyles "charm.land/glamour/v2/styles"
	"github.com/alecthomas/chroma/v2"
)

// Tokens are a theme's colours by role: hex, an ANSI number, or "" for the terminal's own. The chrome,
// the markdown and the code all draw from these, so nothing else in mark2 names a colour.
// mark2 keeps the terminal's background: there are no background tokens for the panes, only for surfaces.
type Tokens struct {
	Text          string `yaml:"text"`
	TextSecondary string `yaml:"text_secondary"`
	TextMuted     string `yaml:"text_muted"`
	TextFaint     string `yaml:"text_faint"`
	Accent        string `yaml:"accent"`
	Accent2       string `yaml:"accent_2"`
	Accent3       string `yaml:"accent_3"`
	Border        string `yaml:"border"`
	BorderSubtle  string `yaml:"border_subtle"`
	Surface       string `yaml:"surface"`   // the cursor row of an unfocused pane
	SelBg         string `yaml:"selection"` // the cursor row of the focused pane, drag selection, picked link
	SelFg         string `yaml:"selection_text"`
	OnAccent      string `yaml:"on_accent"` // text on an accent background: the active match, overlay titles
	H1            string `yaml:"h1"`
	H2            string `yaml:"h2"`
	H3            string `yaml:"h3"`
	HMuted        string `yaml:"h4"` // h4 to h6
	Link          string `yaml:"link"`
	LinkAlt       string `yaml:"link_visited"`
	CodeFg        string `yaml:"inline_code"`
	CodeBg        string `yaml:"inline_code_bg"`
	BlockBg       string `yaml:"code_block_bg"`
	BlockBorder   string `yaml:"code_block_rail"`
	Match         string `yaml:"match"`
	MatchFg       string `yaml:"match_text"`
	MatchActive   string `yaml:"match_active"`
	Success       string `yaml:"success"`
	Warning       string `yaml:"warning"`
	Error         string `yaml:"error"`
	Info          string `yaml:"info"`
	StatusBg      string `yaml:"status_bg"`
	StatusFg      string `yaml:"status_text"`
	StatusKey     string `yaml:"status_key"`
	Syntax        Syntax `yaml:"syntax"`
}

// Syntax is the code palette, so highlighted code belongs to the theme rather than to a separate scheme.
type Syntax struct {
	Keyword string `yaml:"keyword"`
	Func    string `yaml:"function"`
	Type    string `yaml:"type"`
	String  string `yaml:"string"`
	Number  string `yaml:"number"`
	Comment string `yaml:"comment"`
	Punct   string `yaml:"punctuation"`
	Builtin string `yaml:"builtin"`
}

// fields lists the tokens by config name, syntax ones as "syntax.keyword", in declaration order, so
// config checking and the config editor walk the same list.
func (k *Tokens) fields() []tokenField {
	var out []tokenField
	var walk func(v reflect.Value, prefix string)
	walk = func(v reflect.Value, prefix string) {
		for i := range v.NumField() {
			name := prefix + v.Type().Field(i).Tag.Get("yaml")
			if f := v.Field(i); f.Kind() == reflect.Struct {
				walk(f, name+".")
			} else {
				out = append(out, tokenField{name, f.Addr().Interface().(*string)})
			}
		}
	}
	walk(reflect.ValueOf(k).Elem(), "")
	return out
}

type tokenField struct {
	name string
	v    *string
}

// tokens is the theme's own token set, or one derived from its palette.
func (t Theme) tokens() Tokens {
	if t.Tokens != nil {
		return *t.Tokens
	}
	return t.Palette.derive()
}

// derive maps a nine-colour palette onto the tokens, so the themes made before tokens draw as they did.
func (p Palette) derive() Tokens {
	onAccent := ""
	if p.Accent != "" {
		onAccent = "#000000"
	}
	return Tokens{
		Text: p.Text, TextSecondary: p.Text, TextMuted: p.Muted, TextFaint: p.Muted,
		Accent: p.Accent, Accent2: p.BorderActive, Accent3: p.Warning,
		Border: p.BorderInactive, BorderSubtle: p.BorderInactive,
		Surface: p.BorderInactive, SelBg: p.Selection, SelFg: p.Text, OnAccent: onAccent,
		H1: p.Accent, H2: p.BorderActive, H3: p.Text, HMuted: p.Muted,
		Link: p.BorderActive, LinkAlt: p.Accent,
		CodeFg: p.Warning, CodeBg: p.Selection, BlockBg: "", BlockBorder: p.CodeBorder,
		Match: p.Match, MatchFg: onAccent, MatchActive: p.Match,
		Success: p.BorderActive, Warning: p.Warning, Error: p.Warning, Info: p.BorderActive,
		StatusBg: p.Selection, StatusFg: p.Text, StatusKey: p.Accent,
		Syntax: Syntax{Keyword: p.Accent, Func: p.BorderActive, Type: p.BorderActive, String: p.Match,
			Number: p.Warning, Comment: p.Muted, Punct: p.Muted, Builtin: p.Warning},
	}
}

// markdownStyle is glamour's style for the tokens: headings set by colour and weight rather than #
// marks, quiet link targets, inline code on a raised surface. basic drops the surface for terminals
// with 16 colours, where it would land on an arbitrary one.
func markdownStyle(k Tokens, light, basic bool) *ansi.StyleConfig {
	c := glamourstyles.DarkStyleConfig // margins, indents and list layout stay glamour's
	if light {
		c = glamourstyles.LightStyleConfig // and so do the few colours the tokens don't set
	}
	str := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	yes := func() *bool { b := true; return &b }
	bg := func(s string) *string {
		if basic {
			return nil
		}
		return str(s)
	}
	heading := func(color string) ansi.StyleBlock {
		return ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Color: str(color), Bold: yes()}}
	}

	c.Document.Color = str(k.Text)
	c.BlockQuote = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Color: str(k.TextSecondary), Italic: yes()},
		Indent: c.BlockQuote.Indent, IndentToken: str("▎ ")}
	c.Heading = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{BlockSuffix: "\n", Color: str(k.H3), Bold: yes()}}
	c.H1, c.H2, c.H3 = heading(k.H1), heading(k.H2), heading(k.H3)
	c.H1.BlockSuffix = "\n\n" // loadDoc rules the first blank line; the second keeps the text off the rule
	c.H2.BlockPrefix = "\n"   // a section opens with more air than a subsection
	c.H4, c.H5, c.H6 = heading(k.HMuted), heading(k.HMuted), heading(k.HMuted)
	c.Strikethrough = ansi.StylePrimitive{CrossedOut: yes(), Color: str(k.TextMuted)}
	c.HorizontalRule = ansi.StylePrimitive{Color: str(k.TextFaint), Format: "\n" + thematicBreak + "\n"}
	c.Task.Ticked, c.Task.Unticked = "☑ ", "☐ "
	c.Link = ansi.StylePrimitive{Color: str(k.TextFaint)} // the URL glamour prints after the text
	c.LinkText = ansi.StylePrimitive{Color: str(k.Link), Underline: yes()}
	c.Image = ansi.StylePrimitive{Color: str(k.TextFaint)}
	c.ImageText = ansi.StylePrimitive{Color: str(k.Link), Format: "Image: {{.text}} →"}
	c.Code = ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Prefix: " ", Suffix: " ",
		Color: str(k.CodeFg), BackgroundColor: bg(k.CodeBg)}}
	// fenced code is lifted out and drawn by codebox.go; this only shows a fence glamour kept (an empty one)
	c.CodeBlock = ansi.StyleCodeBlock{StyleBlock: ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Color: str(k.TextSecondary)}, Margin: c.CodeBlock.Margin}}
	return &c
}

// thematicBreak is how a horizontal rule reads; loadDoc centres it in the measure.
const thematicBreak = "·  ·  ·"

// syntaxStyle is chroma's style for the tokens. Colours that aren't hex (ANSI numbers, the terminal's
// own) are left out: chroma can't express them, and the token then uses the code's text colour.
func syntaxStyle(k Tokens) *chroma.Style {
	s := k.Syntax
	e := chroma.StyleEntries{}
	set := func(t chroma.TokenType, color string, attrs ...string) {
		if strings.HasPrefix(color, "#") {
			e[t] = strings.Join(append(attrs, color), " ")
		}
	}
	set(chroma.Text, k.Text)
	set(chroma.Error, k.Error, "underline")
	set(chroma.Comment, s.Comment, "italic")
	set(chroma.CommentPreproc, s.Keyword)
	set(chroma.Keyword, s.Keyword)
	set(chroma.KeywordType, s.Type)
	set(chroma.Name, k.Text)
	set(chroma.NameFunction, s.Func)
	set(chroma.NameClass, s.Type)
	set(chroma.NameBuiltin, s.Builtin)
	set(chroma.NameTag, s.Keyword)
	set(chroma.NameAttribute, s.Func)
	set(chroma.NameDecorator, s.Builtin)
	set(chroma.LiteralString, s.String)
	set(chroma.LiteralStringEscape, s.Builtin)
	set(chroma.LiteralNumber, s.Number)
	set(chroma.NameConstant, s.Number)
	set(chroma.Operator, s.Punct)
	set(chroma.Punctuation, s.Punct)
	set(chroma.GenericDeleted, k.Error)
	set(chroma.GenericInserted, k.Success)
	set(chroma.GenericHeading, s.Func, "bold")
	set(chroma.GenericSubheading, s.Type)
	return chroma.MustNewStyle("mark2", e)
}
