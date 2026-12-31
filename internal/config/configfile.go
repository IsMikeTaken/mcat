package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Local is a project's own config, read from the working directory on top of the global one.
const Local = ".mcat.yaml"

// Files lists the config files to read, global first: a later file overrides an earlier one.
// future: Windows/macOS — os.UserConfigDir gives %AppData% and ~/Library/Application Support; untested there.
func Files() []string {
	files := []string{Path()}
	if _, err := os.Stat(Local); err == nil {
		files = append(files, Local)
	}
	return files
}

// Target is the file a remembered setting is written to: the local config when there is one,
// otherwise the global one.
func Target() string {
	if _, err := os.Stat(Local); err == nil {
		return Local
	}
	return Path()
}

// Set writes value under keys (["theme", "name"]) in the YAML file at path, leaving everything else
// in the file as it was, comments included. A missing file, or missing keys, are created. The write is
// atomic: a save that fails leaves the old file untouched.
func Set(path string, keys []string, value any) error {
	return Apply([]Edit{{path, keys, value}}, nil)
}

// Edit sets one YAML value in a file.
type Edit struct {
	Path  string
	Keys  []string
	Value any
}

// Apply stages and validates all edits before replacing any file. On a replacement
// error it restores the files it had already written.
func Apply(edits []Edit, validate func(load func(...string) (Settings, []string)) error) error {
	type staged struct {
		path           string
		original, next []byte
		existed        bool
	}
	index := make(map[string]*staged)
	var files []*staged
	for _, edit := range edits {
		if edit.Path == "" {
			return errors.New("no config file")
		}
		path := resolvedPath(edit.Path)
		f := index[path]
		if f == nil {
			b, err := os.ReadFile(path)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			f = &staged{path: path, original: b, next: b, existed: err == nil}
			index[path] = f
			files = append(files, f)
		}
		b, err := editYAML(path, f.next, edit.Keys, edit.Value)
		if err != nil {
			return err
		}
		f.next = b
	}
	if validate != nil {
		stagedFiles := make(map[string][]byte, len(files))
		for _, f := range files {
			stagedFiles[f.path] = f.next
		}
		if err := validate(func(paths ...string) (Settings, []string) { return load(stagedFiles, paths) }); err != nil {
			return err
		}
	}
	rollback := func(written []*staged, err error) error {
		for _, f := range slices.Backward(written) {
			var undo error
			if f.existed {
				undo = WriteAtomic(f.path, f.original)
			} else {
				undo = os.Remove(f.path)
			}
			if undo != nil {
				err = errors.Join(err, fmt.Errorf("restore %s: %w", f.path, undo))
			}
		}
		return err
	}
	for i, f := range files {
		if err := WriteAtomic(f.path, f.next); err != nil {
			return rollback(files[:i], err)
		}
	}
	return nil
}

func resolvedPath(path string) string {
	absolute, err := filepath.Abs(path)
	if err == nil {
		path = absolute
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	var tail []string
	cur := path
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return path
		}
		tail = append(tail, filepath.Base(cur))
		if resolved, err := filepath.EvalSymlinks(parent); err == nil {
			for _, t := range slices.Backward(tail) {
				resolved = filepath.Join(resolved, t)
			}
			return resolved
		}
		cur = parent
	}
}

func editYAML(path string, b []byte, keys []string, value any) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if doc.Kind == 0 { // an empty file, or one with only comments
		doc = yaml.Node{Kind: yaml.DocumentNode, HeadComment: doc.HeadComment, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	node := doc.Content[0]
	for i, k := range keys {
		if node.Kind == yaml.ScalarNode && node.Tag == "!!null" { // `theme:` with nothing under it yet
			node.Kind, node.Tag, node.Value = yaml.MappingNode, "", ""
		}
		if node.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s: %s is not a section", path, strings.Join(keys[:i], "."))
		}
		next := (*yaml.Node)(nil)
		for j := 0; j+1 < len(node.Content); j += 2 {
			if node.Content[j].Value == k {
				next = node.Content[j+1]
			}
		}
		if next == nil {
			next = &yaml.Node{Kind: yaml.MappingNode}
			node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: k}, next)
		}
		node = next
	}
	var v yaml.Node
	if err := v.Encode(value); err != nil {
		return nil, err
	}
	v.HeadComment, v.LineComment, v.FootComment = node.HeadComment, node.LineComment, node.FootComment
	*node = v

	return encodeYAML(&doc)
}

// unsetConfig removes keys (["theme", "name"], ["themes", "neon"]) from the YAML file at path, leaving
// everything else as it was. A section left empty goes too (an empty `themes:` in a local file would
// hide the global file's themes). Comments above what is removed move to the key after it, since they
// usually describe the section. Nothing to remove is no error.
func unsetConfig(path string, keys []string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if doc.Kind == 0 {
		return nil
	}
	// drop removes keys under node; it reports whether it removed anything and the comments to carry on
	var drop func(node *yaml.Node, keys []string) (bool, string)
	drop = func(node *yaml.Node, keys []string) (bool, string) {
		if node.Kind != yaml.MappingNode {
			return false, ""
		}
		j := 0
		for j+1 < len(node.Content) && node.Content[j].Value != keys[0] {
			j += 2
		}
		if j+1 >= len(node.Content) {
			return false, ""
		}
		carry := node.Content[j].HeadComment
		if len(keys) > 1 {
			removed, inner := drop(node.Content[j+1], keys[1:])
			if !removed {
				return false, ""
			}
			if len(node.Content[j+1].Content) > 0 { // the section keeps other keys
				return true, inner
			}
			carry = strings.TrimSpace(carry + "\n" + inner)
		}
		node.Content = append(node.Content[:j], node.Content[j+2:]...)
		if j < len(node.Content) && carry != "" {
			node.Content[j].HeadComment = strings.TrimSpace(carry + "\n" + node.Content[j].HeadComment)
			carry = ""
		}
		return true, carry
	}
	removed, carry := drop(doc.Content[0], keys)
	if !removed {
		return nil
	}
	if carry != "" {
		doc.FootComment = strings.TrimSpace(doc.FootComment + "\n" + carry)
	}
	return writeYAML(path, &doc)
}

// writeYAML encodes doc the way the config is written (two-space indent) and replaces path with it.
func writeYAML(path string, doc *yaml.Node) error {
	b, err := encodeYAML(doc)
	if err != nil {
		return err
	}
	return WriteAtomic(path, b)
}

func encodeYAML(doc *yaml.Node) ([]byte, error) {
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// WriteAtomic replaces path with b through a temporary file in the same folder, so a reader never sees
// half a file and a failed write keeps the old one. The file keeps its permissions, or gets 0644.
// On Windows it fails when another process has the file open.
func WriteAtomic(path string, b []byte) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target // a symlinked config (a dotfiles repo) keeps its link: the file it points to is replaced
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(dir, ".mcat-*.yaml")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // a no-op once renamed
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil { // on disk before the rename, so a crash can't leave an empty file
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// TildePath shortens a path under the home folder for messages.
func TildePath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}
