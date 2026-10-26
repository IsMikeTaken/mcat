package main

import (
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"mark2/internal/doc"
)

// node is a file or folder in the files pane. Paths are relative to the browsed directory, with forward slashes.
type node struct {
	name, path string
	dir, open  bool
	depth      int
	parent     *node
	children   []*node
}

// buildTree turns relative file paths into a tree: folders first, then files, alphabetical; every folder starts closed.
func buildTree(paths []string) *node {
	root := &node{dir: true, open: true, depth: -1}
	for _, p := range paths {
		cur := root
		parts := strings.Split(p, "/")
		for i, part := range parts {
			next := cur.child(part)
			if next == nil {
				next = &node{name: part, path: path.Join(parts[:i+1]...), dir: i < len(parts)-1, depth: i, parent: cur}
				cur.children = append(cur.children, next)
			}
			cur = next
		}
	}
	root.sort()
	return root
}

func (n *node) child(name string) *node {
	for _, c := range n.children {
		if c.name == name {
			return c
		}
	}
	return nil
}

func (n *node) sort() {
	slices.SortStableFunc(n.children, func(a, b *node) int {
		if a.dir != b.dir { // folders first
			if a.dir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
	for _, c := range n.children {
		c.sort()
	}
}

// visible appends the rows on screen: every node whose folders above it are open.
func (n *node) visible(out []*node) []*node {
	for _, c := range n.children {
		out = append(out, c)
		if c.dir && c.open {
			out = c.visible(out)
		}
	}
	return out
}

// openTo opens the folders above p so it shows in the tree.
func (n *node) openTo(p string) {
	for _, c := range n.children {
		if c.dir && strings.HasPrefix(p, c.path+"/") {
			c.open = true
			c.openTo(p)
		}
	}
}

// width is the widest label in the tree with every folder open, so the sidebar doesn't jump as folders toggle.
func (n *node) width() int {
	w := 0
	for _, c := range n.children {
		w = max(w, 2*c.depth+2+utf8.RuneCountInString(c.name)+1, c.width())
	}
	return w
}

// label is the row's text: folders muted with a disclosure mark, files in the text colour, other files muted.
func (n *node) label() string {
	indent := strings.Repeat("  ", n.depth)
	switch {
	case !n.dir && doc.IsMarkdown(n.name):
		return indent + "  " + styles.Text.Wrap(n.name)
	case !n.dir:
		return indent + "  " + styles.Muted.Wrap(n.name)
	case n.open:
		return indent + styles.Faint.Wrap("▾ ") + styles.Muted.Wrap(n.name+"/")
	default:
		return indent + styles.Faint.Wrap("▸ ") + styles.Muted.Wrap(n.name+"/")
	}
}
