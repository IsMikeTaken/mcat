package doc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// How a file is read. The names are what `files:` in the config and `mcat render --as` take.
const (
	FormatMarkdown = "markdown"
	FormatText     = "text"
	FormatCode     = "code"
	FormatJSON     = "json"
	FormatJSONL    = "jsonl"
	FormatYAML     = "yaml"
	FormatTOML     = "toml"
	FormatINI      = "ini"
	FormatEnv      = "env"
	FormatCSV      = "csv"
	FormatTSV      = "tsv"
	FormatLog      = "log"
	FormatDiff     = "diff"
	FormatHTML     = "html"
	FormatXML      = "xml"
	FormatASCIIDoc = "asciidoc"
	FormatRST      = "rst"
	FormatEPUB     = "epub"
	FormatDOCX     = "docx"
	FormatODT      = "odt"
	FormatImage    = "image"
	FormatPDF      = "pdf"
	FormatBinary   = "binary" // nothing to read: its details are shown
)

// Formats is every format a file can be read as.
var Formats = []string{
	FormatMarkdown, FormatText, FormatCode, FormatJSON, FormatJSONL, FormatYAML, FormatTOML, FormatINI, FormatEnv,
	FormatCSV, FormatTSV, FormatLog, FormatDiff, FormatHTML, FormatXML, FormatASCIIDoc, FormatRST,
	FormatEPUB, FormatDOCX, FormatODT, FormatImage, FormatPDF, FormatBinary,
}

var byExt = map[string]string{
	".md": FormatMarkdown, ".markdown": FormatMarkdown, ".mdx": FormatMarkdown, ".txt": FormatText,
	".json": FormatJSON, ".jsonl": FormatJSONL, ".ndjson": FormatJSONL, ".yaml": FormatYAML, ".yml": FormatYAML,
	".toml": FormatTOML, ".ini": FormatINI, ".cfg": FormatINI, ".inf": FormatINI, ".env": FormatEnv,
	".csv": FormatCSV, ".tsv": FormatTSV, ".log": FormatLog, ".diff": FormatDiff, ".patch": FormatDiff,
	".html": FormatHTML, ".htm": FormatHTML, ".xhtml": FormatHTML, ".xml": FormatXML, ".svg": FormatXML,
	".adoc": FormatASCIIDoc, ".asciidoc": FormatASCIIDoc, ".rst": FormatRST,
	".epub": FormatEPUB, ".docx": FormatDOCX, ".odt": FormatODT, ".pdf": FormatPDF,
	".png": FormatImage, ".jpg": FormatImage, ".jpeg": FormatImage, ".gif": FormatImage, ".webp": FormatImage,
}

// textNames are the extensionless files of a project that are read as text.
var textNames = map[string]bool{
	"README": true, "LICENSE": true, "LICENCE": true, "CHANGELOG": true, "NOTICE": true,
	"AUTHORS": true, "CONTRIBUTORS": true, "COPYING": true, "TODO": true,
}

// FormatOf is the format path's name says it has, "" when the name says nothing.
func FormatOf(path string) string {
	base := filepath.Base(path)
	if f, ok := byExt[strings.ToLower(filepath.Ext(base))]; ok {
		return f
	}
	switch {
	case strings.HasPrefix(base, ".env."):
		return FormatEnv
	case textNames[base]:
		return FormatText
	case isCodeFile(base):
		return FormatCode
	}
	return ""
}

// Supported reports whether path is listed when a folder is browsed. Other files can still be opened by name.
func Supported(path string) bool { return FormatOf(path) != "" }

// IsText reports a format that is read as text; the others are decoded or only described.
func IsText(format string) bool {
	switch format {
	case FormatEPUB, FormatDOCX, FormatODT, FormatImage, FormatPDF, FormatBinary:
		return false
	}
	return true
}

// Secondary reports a file a folder should not open on by itself: a picture, a document that needs
// converting, or a licence-like file without an extension.
func Secondary(path string) bool {
	return !IsText(FormatOf(path)) || textNames[filepath.Base(path)]
}

// Readable reports whether path can be shown: a text format must hold text, anything else must open.
func Readable(path string) error {
	if f := FormatOf(path); f != "" && IsText(f) {
		return CheckText(path)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	return f.Close()
}

// Lines is a text file's lines as they are shown: no control codes, tabs expanded.
func Lines(path string) ([]string, error) {
	b, err := readText(path)
	if err != nil {
		return nil, err
	}
	return strings.Split(clean(string(b)), "\n"), nil
}

// Sniff guesses the extension for input that has no name, such as a pipe.
func Sniff(b []byte) string {
	head := strings.TrimSpace(string(b[:min(len(b), sniffLen)]))
	lower := strings.ToLower(head)
	switch {
	case bytes.IndexByte(b[:min(len(b), sniffLen)], 0) >= 0:
		return ".bin"
	case strings.HasPrefix(head, "diff --git") || strings.HasPrefix(head, "--- ") && strings.Contains(head, "\n+++ "):
		return ".diff"
	case strings.HasPrefix(lower, "<!doctype html") || strings.HasPrefix(lower, "<html"):
		return ".html"
	case strings.HasPrefix(lower, "<?xml"):
		return ".xml"
	case strings.HasPrefix(head, "{") || strings.HasPrefix(head, "["):
		if json.Valid(b) {
			return ".json"
		}
		if first, _, _ := strings.Cut(head, "\n"); json.Valid([]byte(first)) {
			return ".jsonl"
		}
	}
	return ".md"
}
