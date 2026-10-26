package main

import (
	"path/filepath"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"mark/internal/config"
	"mark/internal/history"
)

// cliHelp is --help: what mark opens, its options, examples, the main keys, the files it reads and
// keeps, and the environment it reads. Lip Gloss renders it for stdout's colours, so there are none when
// stdout isn't a terminal or NO_COLOR is set.
func cliHelp() string {
	head := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	term := lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	dim := lipgloss.NewStyle().Faint(true)

	type section struct {
		name string
		rows [][2]string
	}
	var sections []section
	add := func(name string, rows ...[2]string) { sections = append(sections, section{name, rows}) }
	add("USAGE",
		[2]string{"mark [path]", "read a markdown file, or browse a folder (default: here)"},
		[2]string{"mark -c [-g]", "write a starter config and open it in your editor"},
	)
	add("ARGUMENTS",
		[2]string{"path", "a .md, .markdown or .txt file, or a folder of them\n" +
			dim.Render("with subfolders; skips hidden ones, node_modules, vendor, …")},
	)
	add("OPTIONS",
		[2]string{"-c, --config", "write ./.mark.yaml (unless it exists) and open it"},
		[2]string{"-g, --global", "with -c: the global config instead"},
		[2]string{"-v, --version", "print the version"},
		[2]string{"-h, --help", "show this help"},
		[2]string{"--", "end of options: what follows is a path, even with a -"},
	)
	add("EXAMPLES",
		[2]string{"mark", "browse the current folder"},
		[2]string{"mark docs/", "browse docs/ and its subfolders"},
		[2]string{"mark README.md", "read one file"},
		[2]string{"mark -c -g", "set your theme, keys and layout for every folder"},
	)
	add("KEYS "+dim.Render("(defaults; ? in the viewer lists them all)"),
		[2]string{"? / q", "all keys / quit"},
		[2]string{"/ or ctrl+f", "find; n / N step through the matches"},
		[2]string{"] [ / o", "pick the next / previous link / list every link"},
		[2]string{"tab / t / e", "next pane / choose a theme / edit the file"},
		[2]string{"L", "lint the file"},
	)
	files := [][2]string{
		{"global config", config.TildePath(config.Path())},
		{"local config", config.Local + dim.Render("  in this folder, read on top")},
	}
	if d := config.ThemesDir([]string{config.Path()}); d != "" {
		files = append(files, [2]string{"your themes", config.TildePath(d) + string(filepath.Separator) + "\n" + dim.Render("one .yaml file per theme, named after it")})
	}
	if h := history.Path(); h != "" {
		files = append(files, [2]string{"history", config.TildePath(h) + "\n" + dim.Render("only while history.remember is on")})
	}
	add("FILES", files...)
	add("ENVIRONMENT",
		[2]string{"MARK_CONFIG", "a global config file to use instead"},
		[2]string{"NO_COLOR", "no colours"},
		[2]string{"VISUAL, EDITOR", "the editor e opens"},
	)
	w := 0 // one column for every section
	for _, sec := range sections {
		for _, r := range sec.rows {
			w = max(w, lipgloss.Width(r[0]))
		}
	}
	var b strings.Builder
	b.WriteString(lipgloss.NewStyle().Bold(true).Render("mark") + " " + dim.Render(version) + "  a terminal markdown viewer\n")
	for _, sec := range sections {
		b.WriteString("\n" + head.Render(sec.name) + "\n")
		for _, r := range sec.rows {
			for i, l := range strings.Split(r[1], "\n") {
				left := strings.Repeat(" ", w)
				if i == 0 {
					left = term.Render(pad(r[0], w))
				}
				b.WriteString("  " + left + "  " + l + "\n")
			}
		}
	}
	b.WriteString("\n" + dim.Render("More: docs/usage.md and docs/configuration.md") + "\n")
	return b.String()
}
