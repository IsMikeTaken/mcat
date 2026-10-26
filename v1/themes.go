package main

// pal lists a palette in Palette's field order:
// text, muted, accent, border active, border inactive, selection, match, code border, warning.
func pal(c ...string) Palette {
	return Palette{c[0], c[1], c[2], c[3], c[4], c[5], c[6], c[7], c[8]}
}

// scheme is a built-in theme in HSL: the hue and saturation of its neutrals and three accent hues. Every
// colour is taken from these at fixed lightness steps, then moved away from the background the theme is
// made for until it reads at a set contrast (legible), so every built-in theme is as easy to read.
// mark2 draws the same schemes with its design tokens; this is the same nine colours it picks from them.
type scheme struct {
	hue, sat float64 // the neutrals: text, borders, surfaces
	a, b, c  float64 // accents: a is "you are here" (cursor, keys), b the focused border, c (mark2's inline code)
	code     string  // chroma style for the code, nearest to the scheme (mark2 draws its own)
	codeDay  string  // and for the light variant
}

// palette draws the scheme for a dark terminal, or a light one.
func (sc scheme) palette(light bool) Palette {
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
	match := legible(40, 90, 62, n(8), 8) // a highlight under black text: bright amber, pale yellow
	if light {
		match = legible(40, 90, 84, "#000000", 7)
	}
	border, text := read(sc.hue, sc.sat, L(28, 80), 1.7), read(sc.hue, sc.sat, L(90, 12), 13)
	return Palette{
		Text:           text,
		Muted:          read(sc.hue, sc.sat*0.8, L(62, 38), 6),
		Accent:         read(sc.a, 80, L(68, 38), 7),
		BorderActive:   read(sc.b, 70, L(68, 36), 7),
		BorderInactive: border,
		Selection:      legible(sc.a, L(45, 80), L(26, 88), text, 7.5), // a tint the text still reads on
		Match:          match,
		CodeBorder:     border,
		Warning:        read(36, 85, L(62, 32), 7),
	}
}

// schemes are the built-in colour themes; each comes as name (dark) and name-light.
var schemes = map[string]scheme{
	"ember":    {30, 14, 36, 190, 14, "gruvbox", "gruvbox-light"},                // warm paper greys, amber, teal, terracotta
	"harbor":   {215, 16, 212, 158, 24, "github-dark", "github"},                 // cool blue-grey, one clear blue, mint, orange
	"midnight": {232, 26, 188, 262, 38, "tokyonight-night", "tokyonight-day"},    // deep indigo, cyan, violet, amber
	"grove":    {150, 10, 148, 196, 40, "nord", "solarized-light"},               // moss greys, green, sky, gold
	"orchid":   {290, 14, 318, 266, 30, "dracula", "catppuccin-latte"},           // plum greys, pink, violet, apricot
	"slate":    {220, 6, 246, 176, 16, "onedark", "github"},                      // near-neutral greys, indigo, teal, coral
	"aurora":   {250, 18, 160, 285, 330, "catppuccin-mocha", "catppuccin-latte"}, // night-sky blue, aurora green, violet, magenta
	"sakura":   {340, 10, 340, 200, 95, "rose-pine", "rose-pine-dawn"},           // blossom greys, cherry pink, sky, leaf green
	"dune":     {38, 20, 24, 178, 50, "solarized-dark", "solarized-light"},       // sand, burnt orange, oasis teal, gold
	"glacier":  {200, 20, 192, 226, 350, "nord", "github"},                       // ice greys, glacier cyan, deep blue, rose
	"copper":   {20, 12, 22, 205, 150, "paraiso-dark", "paraiso-light"},          // smoky brown, copper, steel blue, patina
	"phosphor": {140, 12, 112, 172, 52, "monokai", "monokailight"},               // a green screen: lime, aqua, amber
	"lavender": {265, 14, 272, 188, 44, "doom-one", "xcode"},                     // lilac greys, lavender, cyan, gold
}

// themes is the built-in library. Built-in themes can't be changed from the config, only copied
// under a new name (see loadConfig). Themes with the "light" markdown style suit light terminals.
var themes = func() map[string]Theme {
	t := map[string]Theme{
		// monochrome keeps the terminal's own colours and font; emphasis is bold, faint and reverse only
		"monochrome": {Markdown: "dark", Code: "monokai"},
	}
	for name, sc := range schemes {
		t[name] = Theme{sc.palette(false), "dark", sc.code}
		t[name+"-light"] = Theme{sc.palette(true), "light", sc.codeDay}
	}
	return t
}()
