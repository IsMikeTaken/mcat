package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Rule is how the files matching a pattern are read, one entry under files:.
type Rule struct {
	// Match is a glob. Without a slash it is matched against the file's name, with one against the end of
	// its path (or all of it, when it starts with a slash).
	Match       string `yaml:"match"`
	As          string `yaml:"as,omitempty"`   // the format to read it as
	View        string `yaml:"view,omitempty"` // rendered or source
	LineNumbers *bool  `yaml:"line_numbers,omitempty"`
	MaxWidth    *int   `yaml:"max_width,omitempty"` // 0 for no limit
	Delimiter   string `yaml:"delimiter,omitempty"` // a table's separator
	Header      *bool  `yaml:"header,omitempty"`    // false: a table's first row is data
}

// Matches reports whether the rule is for file.
func (r Rule) Matches(file string) bool {
	if abs, err := filepath.Abs(file); err == nil {
		file = abs
	}
	name := filepath.ToSlash(file)
	switch {
	case !strings.Contains(r.Match, "/"):
		name = path.Base(name)
	case !path.IsAbs(r.Match):
		parts := strings.Split(name, "/")
		name = strings.Join(parts[max(len(parts)-strings.Count(r.Match, "/")-1, 0):], "/")
	}
	ok, _ := path.Match(r.Match, name)
	return ok
}

// MatchFile is a pattern for exactly this path: glob characters in it are escaped.
func MatchFile(file string) string {
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(filepath.ToSlash(file))
}

// SetRule changes the files: entry for match in the config at path, adding it if there is none. The rest of
// the file, the other entries and their comments stay as they were written.
func SetRule(path, match string, change func(*Rule)) error {
	path = resolvedPath(path)
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var root yaml.Node
	if err := yaml.Unmarshal(b, &root); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if root.Kind == 0 { // an empty file, or one with only comments
		root = yaml.Node{Kind: yaml.DocumentNode, HeadComment: root.HeadComment, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	top := root.Content[0]
	if top.Kind != yaml.MappingNode {
		return fmt.Errorf("%s: not a set of settings", path)
	}
	var list *yaml.Node
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == "files" {
			list = top.Content[i+1]
		}
	}
	switch {
	case list == nil:
		list = &yaml.Node{Kind: yaml.SequenceNode}
		top.Content = append(top.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "files"}, list)
	case list.Kind == yaml.ScalarNode && list.Tag == "!!null": // `files:` with nothing under it yet
		list.Kind, list.Tag, list.Value = yaml.SequenceNode, "", ""
	case list.Kind != yaml.SequenceNode:
		return fmt.Errorf("%s: files is not a list", path)
	}
	list.Style = 0 // an empty `[]` becomes a block once it holds something
	rule, at := Rule{Match: match}, -1
	for i, entry := range list.Content {
		var r Rule
		if entry.Decode(&r) == nil && r.Match == match {
			rule, at = r, i
		}
	}
	change(&rule)
	var node yaml.Node
	if err := node.Encode(rule); err != nil {
		return err
	}
	if at < 0 {
		list.Content = append(list.Content, &node)
	} else {
		old := list.Content[at]
		node.HeadComment, node.FootComment = old.HeadComment, old.FootComment
		list.Content[at] = &node
	}
	out, err := encodeYAML(&root)
	if err != nil {
		return err
	}
	return WriteAtomic(path, out)
}
