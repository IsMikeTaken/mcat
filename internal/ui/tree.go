package ui

import (
	"path"
	"path/filepath"
	"slices"
	"strings"

	btree "charm.land/bubbles/v2/tree"
	"charm.land/lipgloss/v2"

	"github.com/IsMikeTaken/mcat/internal/doc"
)

// node is a file or folder in the files pane. Paths are relative to the browsed directory, with forward slashes.
type node struct {
	name, path string
	dir, open  bool
	depth      int
	parent     *node
	children   []*node
	widget     *btree.Node
}

// buildTree turns relative file paths into a tree: folders first, then files, alphabetical; every folder starts closed.
func buildTree(paths []string) *node {
	root := &node{dir: true, open: true, depth: -1}
	childrenByParent := map[*node]map[string]*node{}
	for _, relPath := range paths {
		parent := root
		parts := strings.Split(relPath, "/")
		for depth, part := range parts {
			byName := childrenByParent[parent]
			if byName == nil {
				byName = map[string]*node{}
				childrenByParent[parent] = byName
			}
			next := byName[part]
			if next == nil {
				next = &node{
					name:   part,
					path:   path.Join(parts[:depth+1]...),
					dir:    depth < len(parts)-1,
					depth:  depth,
					parent: parent,
				}
				parent.children = append(parent.children, next)
				byName[part] = next
			}
			parent = next
		}
	}
	root.sort()
	return root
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

// openTo opens the folders above p so it shows in the tree.
func (n *node) openTo(p string) bool {
	for _, c := range n.children {
		if c.dir && strings.HasPrefix(p, c.path+"/") {
			opened := !c.open
			c.open = true
			if opened && c.widget != nil {
				c.widget.Open()
			}
			return c.openTo(p) || opened
		}
	}
	return false
}

// width is the widest label in the tree with every folder open, so the sidebar doesn't jump as folders toggle.
func (n *node) width() int {
	w := 0
	for _, c := range n.children {
		w = max(w, 2*c.depth+2+lipgloss.Width(c.name)+1, c.width())
	}
	return w
}

// label is the row's text: folders muted with a disclosure mark, files in the text colour, other files muted.
func (n *node) label() string {
	guides := make([]string, n.depth)
	for branch := n; branch.depth > 0; branch = branch.parent {
		siblings := branch.parent.children
		last := siblings[len(siblings)-1] == branch
		switch {
		case branch == n && last:
			guides[branch.depth-1] = "╰─"
		case branch == n:
			guides[branch.depth-1] = "├─"
		case last:
			guides[branch.depth-1] = "  "
		default:
			guides[branch.depth-1] = "│ "
		}
	}
	indent := styles.Faint.Wrap(strings.Join(guides, ""))
	switch {
	case !n.dir && doc.IsMarkdown(n.name):
		return indent + "  " + styles.Text.Wrap(n.name)
	case !n.dir:
		return indent + "  " + styles.Muted.Wrap(n.name)
	case n.open:
		return indent + styles.Faint.Wrap("▾ ") + styles.Pane.Folder.Wrap(n.name+"/")
	default:
		return indent + styles.Faint.Wrap("▸ ") + styles.Pane.Folder.Wrap(n.name+"/")
	}
}

// fileTree keeps filesystem identity on the Bubbles nodes. Offset zero is the
// synthetic project root; the sidebar presents only its descendants.
type fileTree struct {
	model               *btree.Model
	rows                []*node
	mark, height, width int
}

func (n *node) String() string { return n.name }
func (n *node) makeWidget() *btree.Node {
	n.widget = btree.Root(n)
	for _, ch := range n.children {
		n.widget.Child(ch.makeWidget())
	}
	if n.dir && !n.open {
		n.widget.Close()
	}
	return n.widget
}
func (f *fileTree) refresh(root *node) {
	if f.model == nil {
		model := btree.New(root.makeWidget(), 40, 8)
		model.SetShowHelp(false)
		model.SetScrollOff(0)
		f.model = &model
	} else {
		f.model.SetNodes(root.widget)
	}
	nodes := f.model.AllNodes()
	f.rows = f.rows[:0]
	for _, item := range nodes[1:] {
		f.rows = append(f.rows, item.GivenValue().(*node))
	}
	if f.model.YOffset() == 0 && len(f.rows) > 0 {
		f.selectItem(0)
	}
}
func (f *fileTree) count() int { return len(f.rows) }
func (f *fileTree) cur() int {
	if f.model == nil {
		return 0
	}
	return max(0, f.model.YOffset()-1)
}
func (f *fileTree) selectItem(i int) {
	if f.model != nil {
		f.model.SetYOffset(max(1, i+1))
	}
}
func (f *fileTree) top() int {
	if f.model == nil {
		return 0
	}
	return min(max(f.model.ViewportYOffset()-1, f.cur()-max(f.height, 1)+1, 0), max(0, len(f.rows)-f.height))
}
func (f *fileTree) at(y int) int {
	i := f.top() + y
	if y < 0 || y >= f.height || i >= f.count() {
		return -1
	}
	return i
}
func (f *fileTree) resize(w, h int) {
	if f.model != nil && w > 0 && h > 0 && (w != f.width || h != f.height) {
		f.width, f.height = w, h
		f.model.SetSize(w, h)
	}
}
func (f *fileTree) page(d int) { f.selectItem(min(max(0, f.cur()+d*max(f.height, 1)), len(f.rows)-1)) }
func (f *fileTree) view(h, w int, focused bool, hover int) []string {
	out := make([]string, h)
	for i := range out {
		index := f.at(i)
		if index < 0 {
			out[i] = pad("", w)
			continue
		}
		out[i] = sidebarRow(f.rows[index].label(), w, index, f.cur(), f.mark, hover, focused)
	}
	return out
}

// refreshTree rebuilds the visible rows after a folder toggles or the open file changes.
func (m *model) refreshTree() {
	if m.tree == nil {
		return
	}
	m.files.refresh(m.tree)
	m.rows = m.files.rows
	m.markOpenFile()
}

func (m *model) markOpenFile() {
	m.files.mark = -1
	for i, n := range m.rows {
		if n.path == m.docRel {
			m.files.mark = i
			break
		}
	}
}

// activate opens a file row or toggles a folder row.
func (m *model) activate(i int) {
	n := m.rows[i]
	if n.dir {
		m.files.model.ToggleCurrentNode()
		n.open = n.widget.IsOpen()
		m.refreshTree()
		return
	}
	path := filepath.Join(m.root, filepath.FromSlash(n.path))
	if m.fg != nil && m.fg.key.path == path || m.fg == nil && m.doc != nil && path == m.doc.Path {
		return
	}
	m.open(path, how{remember: true, fromTree: true})
}

// collapse closes the folder under the cursor, or moves to the folder the cursor is in.
func (m *model) collapse() {
	n := m.rows[m.files.cur()]
	if n.dir && n.open {
		m.files.model.CloseCurrentNode()
		n.open = false
		m.refreshTree()
		return
	}
	for i, r := range m.rows {
		if r == n.parent {
			m.files.selectItem(i)
		}
	}
}
