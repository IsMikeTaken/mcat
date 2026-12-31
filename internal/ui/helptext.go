package ui

import (
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"

	"github.com/IsMikeTaken/mcat/internal/config"
	"github.com/IsMikeTaken/mcat/internal/history"
)

// cliHelp is --help: what mcat opens, its options, examples, the main keys, the files it reads and
// keeps, and the environment it reads. Run prints it with lipgloss.Println, which drops the colour when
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
		[2]string{"mcat [path]", "read a file, or browse a folder (default: here)"},
		[2]string{"mcat render file", "print a file as mcat draws it, then stop"},
		[2]string{"command | mcat", "read what is piped in"},
		[2]string{"mcat -c [-g]", "edit settings and make a theme, with a live preview"},
	)
	add("ARGUMENTS",
		[2]string{"path", "a file, or a folder of them, with subfolders\n" +
			dim.Render("markdown, text, code, JSON, YAML, TOML, CSV,\n"+
				"logs, diffs, HTML, XML, AsciiDoc, RST, EPUB,\n"+
				"DOCX, ODT and pictures. A folder listing skips\n"+
				"hidden files, node_modules, vendor, …")},
		[2]string{"file -", "with render: standard input"},
	)
	add("OPTIONS",
		[2]string{"-c, --config", "open the config editor on ./.mcat.yaml"},
		[2]string{"-g, --global", "with -c: edit the global config instead"},
		[2]string{"-v, --version", "print the version"},
		[2]string{"-h, --help", "show this help"},
		[2]string{"--as format", "read the file as this format (json, csv, log, markdown, …)"},
		[2]string{"--", "end of options: what follows is a path, even with a -"},
		[2]string{"--width n", "with render: cells per line"},
		[2]string{"--source", "with render: the file as written"},
		[2]string{"--plain, --color", "with render: without colours, or with them into a pipe"},
	)
	add("EXAMPLES",
		[2]string{"mcat", "browse the current folder"},
		[2]string{"mcat docs/", "browse docs/ and its subfolders"},
		[2]string{"mcat README.md", "read one file"},
		[2]string{"git diff | mcat", "review changes"},
		[2]string{"mcat -c -g", "set your theme, keys and layout for every folder"},
	)
	add("KEYS "+dim.Render("(defaults; ? in the viewer lists them all)"),
		[2]string{"? / q", "all keys / quit"},
		[2]string{"/ or ctrl+f", "find; c:regex finds code blocks; n / N step"},
		[2]string{"# { }", "jump to a heading, previous / next heading"},
		[2]string{"y / w", "copy the code block on screen / full width"},
		[2]string{"tab / t / e", "next pane / choose a theme / edit the file"},
		[2]string{"ctrl+p / ctrl+s", "quick open / search the folder"},
		[2]string{"s / S", "source view / settings for this file"},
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
		[2]string{"MCAT_CONFIG", "a global config file to use instead"},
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
	b.WriteString(lipgloss.NewStyle().Bold(true).Render("mcat") + " " + dim.Render(version) + "  a reader for your terminal\n")
	for _, sec := range sections {
		b.WriteString("\n" + head.Render(sec.name) + "\n")
		grid := table.New().BorderLeft(false).BorderRight(false).BorderTop(false).BorderBottom(false).BorderRow(false).BorderColumn(false).StyleFunc(func(_, col int) lipgloss.Style {
			if col == 0 {
				return term.Padding(0, 2)
			}
			return lipgloss.NewStyle()
		})
		for _, r := range sec.rows {
			grid.Row(pad(r[0], w), r[1])
		}
		b.WriteString(grid.String() + "\n")
	}
	b.WriteString("\n" + dim.Render("More: docs/usage.md and docs/configuration.md") + "\n")
	return b.String()
}
