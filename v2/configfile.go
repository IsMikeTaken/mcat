package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// localConfig is a project's own config, read from the working directory on top of the global one.
const localConfig = ".mark.yaml"

// configFiles lists the config files to read, global first: a later file overrides an earlier one.
// future: Windows/macOS — os.UserConfigDir gives %AppData% and ~/Library/Application Support; untested there.
func configFiles() []string {
	files := []string{configPath()}
	if _, err := os.Stat(localConfig); err == nil {
		files = append(files, localConfig)
	}
	return files
}

// configTarget is the file a remembered setting is written to: the local config when there is one,
// otherwise the global one.
func configTarget() string {
	if _, err := os.Stat(localConfig); err == nil {
		return localConfig
	}
	return configPath()
}

// setConfig writes value under keys (["theme", "name"]) in the YAML file at path, leaving everything else
// in the file as it was, comments included. A missing file, or missing keys, are created. The write is
// atomic: a save that fails leaves the old file untouched.
func setConfig(path string, keys []string, value any) error {
	if path == "" {
		return errors.New("no config file")
	}
	var doc yaml.Node
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return fmt.Errorf("%s: %w", path, err)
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
			return fmt.Errorf("%s: %s is not a section", path, strings.Join(keys[:i], "."))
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
		return err
	}
	v.HeadComment, v.LineComment, v.FootComment = node.HeadComment, node.LineComment, node.FootComment
	*node = v

	return writeYAML(path, &doc)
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
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return err
	}
	return writeAtomic(path, out.Bytes())
}

// writeAtomic replaces path with b through a temporary file in the same folder, so a reader never sees
// half a file and a failed write keeps the old one. The file keeps its permissions, or gets 0644.
// future: Windows — rename can't replace a file another process has open; retry or fall back there.
func writeAtomic(path string, b []byte) error {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // a symlinked config (a dotfiles repo) keeps its link: the file it points to is replaced
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	mode := fs.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(dir, ".mark-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // a no-op once renamed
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

// ConfigSavedMsg reports a remembered setting written to the config, or why it couldn't be.
type ConfigSavedMsg struct {
	what, path string
	err        error
}

// tildePath shortens a path under the home folder for messages.
func tildePath(p string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home+string(filepath.Separator)) {
		return "~" + p[len(home):]
	}
	return p
}
