package theme

// pal lists a palette in Palette's field order:
// text, muted, accent, border active, border inactive, selection, match, code border, warning.
func pal(c ...string) Palette {
	return Palette{c[0], c[1], c[2], c[3], c[4], c[5], c[6], c[7], c[8]}
}

// designed is a theme drawn from its own tokens, markdown and code included. Its palette is the tokens'
// nearest nine colours, so a copy with changed colours still makes sense; its match is one that black
// text reads on, as a palette's match is drawn (mark draws these same nine).
func designed(k Tokens, light bool) Theme {
	match := k.MatchActive
	if light {
		match = legible(40, 90, 84, "#000000", 7)
	}
	return Theme{Palette: pal(k.Text, k.TextMuted, k.Accent, k.Accent2, k.Border, k.SelBg, match, k.BlockBorder, k.Warning), Tokens: &k, Light: light}
}

// scheme is a built-in theme in HSL: the hue and saturation of its neutrals and three accent hues. Every
// colour is taken from these at fixed lightness steps, then moved away from the background the theme is
// made for until it reads at a set contrast (legible), so every built-in theme is as easy to read.
type scheme struct {
	hue, sat float64 // the neutrals: text, borders, surfaces
	a, b, c  float64 // accents: a is "you are here" (cursor, h2, keys), b links and h3, c inline code and numbers
}

// tokens draws the scheme for a dark terminal, or a light one.
func (sc scheme) tokens(light bool) Tokens {
	n := func(l float64) string { return hsl(sc.hue, sc.sat, l) }
	// L picks the lightness for a dark terminal or a light one
	L := func(dark, lite float64) float64 {
		if light {
			return lite
		}
		return dark
	}
	bg := n(L(9, 98)) // a typical terminal background for the theme; mark keeps the terminal's own
	read := func(h, s, l, ratio float64) string { return legible(h, s, l, bg, ratio) }
	onAccent := n(L(8, 98))
	k := Tokens{
		Background:    bg,
		Text:          read(sc.hue, sc.sat, L(90, 12), 13),
		TextSecondary: read(sc.hue, sc.sat, L(76, 26), 9),
		TextMuted:     read(sc.hue, sc.sat*0.8, L(62, 38), 6),
		TextFaint:     read(sc.hue, sc.sat, L(44, 62), 3), // rules and link targets: quiet, still readable
		Accent:        read(sc.a, 80, L(68, 38), 7),
		Accent2:       read(sc.b, 70, L(68, 36), 7),
		Accent3:       read(sc.c, 80, L(68, 38), 7),
		Border:        read(sc.hue, sc.sat, L(28, 80), 1.7), // pane edges and rails: seen, not loud
		BorderSubtle:  read(sc.hue, sc.sat, L(20, 88), 1.3),
		Surface:       read(sc.hue, sc.sat, L(15, 94), 1.15),
		SelFg:         n(L(98, 6)),
		OnAccent:      onAccent,
		H1:            read(sc.a, 35, L(92, 12), 14),
		Link:          read(sc.b, 85, L(74, 34), 7.5),
		LinkAlt:       read(sc.b+50, 55, L(76, 36), 7),
		CodeBg:        read(sc.hue, sc.sat, L(15, 94), 1.15),
		BlockBg:       hsl(sc.b, sc.sat*0.75, L(13, 95)),
		Match:         hsl(44, L(60, 95), L(20, 82)),
		MatchActive:   legible(40, 90, L(62, 40), onAccent, 8),
		Success:       read(145, 60, L(62, 28), 7),
		Warning:       read(36, 85, L(62, 32), 7),
		Error:         read(355, 75, L(66, 38), 7),
		StatusBg:      n(L(12, 93)),
		Syntax: Syntax{
			Keyword: read(sc.a, 70, L(74, 36), 7),
			Func:    read(sc.b, 70, L(74, 32), 7),
			Type:    read(sc.b+35, 55, L(72, 32), 7),
			String:  read(sc.c+70, 50, L(72, 30), 7),
			Builtin: read(sc.a+40, 65, L(74, 36), 7),
			Comment: read(sc.hue, sc.sat, L(54, 46), 4.5),
		},
	}
	k.BlockBorder = legible(sc.b, 42, L(44, 54), k.BlockBg, 3)
	k.SelBg = legible(sc.a, L(45, 80), L(26, 88), k.Text, 7.5) // a tint the text still reads on
	k.CodeFg = legible(sc.c, 75, L(74, 34), k.CodeBg, 7.5)     // read on its own surface, so on the page too
	k.H2, k.H3, k.HMuted = k.Accent, k.Accent2, k.TextSecondary
	k.MatchFg, k.Info = k.Text, k.Accent2
	k.StatusFg, k.StatusKey = legible(sc.hue, sc.sat, L(66, 34), k.StatusBg, 6), legible(sc.a, 80, L(68, 38), k.StatusBg, 6)
	k.Syntax.Number, k.Syntax.Punct = k.Accent3, k.TextMuted
	return k
}

// schemes are the built-in colour themes; each comes as name (dark) and name-light.
var schemes = map[string]scheme{
	"letterpress": {hue: 41, sat: 16, a: 353, b: 217, c: 32},   // warm paper, carmine headings, ink-blue links, ochre code
	"tidepool":    {hue: 182, sat: 22, a: 170, b: 28, c: 284},  // marine greys, sea glass, coral, sea lavender
	"ember":       {hue: 30, sat: 14, a: 36, b: 190, c: 14},    // warm paper greys, amber, teal links, terracotta
	"harbor":      {hue: 215, sat: 16, a: 212, b: 158, c: 24},  // cool blue-grey, one clear blue, mint, orange
	"midnight":    {hue: 232, sat: 26, a: 188, b: 262, c: 38},  // deep indigo, cyan, violet, amber
	"grove":       {hue: 150, sat: 10, a: 148, b: 196, c: 40},  // moss greys, green, sky, gold
	"orchid":      {hue: 290, sat: 14, a: 318, b: 266, c: 30},  // plum greys, pink, violet, apricot
	"slate":       {hue: 220, sat: 6, a: 246, b: 176, c: 16},   // near-neutral greys, indigo, teal, coral
	"aurora":      {hue: 250, sat: 18, a: 160, b: 285, c: 330}, // night-sky blue, aurora green, violet, magenta
	"sakura":      {hue: 340, sat: 10, a: 340, b: 200, c: 95},  // blossom greys, cherry pink, sky, leaf green
	"dune":        {hue: 38, sat: 20, a: 24, b: 178, c: 50},    // sand, burnt orange, oasis teal, gold
	"glacier":     {hue: 200, sat: 20, a: 192, b: 226, c: 350}, // ice greys, glacier cyan, deep blue, rose
	"copper":      {hue: 20, sat: 12, a: 22, b: 205, c: 150},   // smoky brown, copper, steel blue, patina
	"phosphor":    {hue: 140, sat: 12, a: 112, b: 172, c: 52},  // a green screen: lime, aqua, amber
	"lavender":    {hue: 265, sat: 14, a: 272, b: 188, c: 44},  // lilac greys, lavender, cyan, gold
}

// Builtin is the built-in library. Built-in themes can't be changed from the config, only copied
// under a new name (see loadConfig).
var Builtin = func() map[string]Theme {
	t := map[string]Theme{
		// monochrome keeps the terminal's own colours and font; emphasis is bold, faint and reverse only
		"monochrome": {Tokens: &Tokens{}},
	}
	for name, sc := range schemes {
		t[name] = designed(sc.tokens(false), false)
		t[name+"-light"] = designed(sc.tokens(true), true)
	}
	return t
}()
