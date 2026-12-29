package gitview

import (
	"cmp"
	"slices"
	"strings"
	"sync"
)

// changeTree arranges changed files by directory. A file's key is its path; a
// directory's is its path with a trailing slash, so the two never collide. A
// directory with a single subdirectory and no files merges into one row, as
// in VS Code's compact folders. Staged and unstaged files group under a row
// of their area, whose key prefixes theirs (fileKey).
type changeTree struct {
	roots []string
	nodes map[string]*changeNode
}

type changeNode struct {
	// name is the row's label: a file's name or a directory's path below
	// its parent row.
	name string
	// children is nil for a file and lists a directory's rows otherwise.
	children []string
	file     FileChange
	// area is set on the row grouping an area's files.
	area Area
	// dirIdx is a build-time index into changeTreeScratch (0 = root).
	dirIdx int32
}

type changeTreeScratch struct {
	dirs     []*changeNode
	head     []int32
	tail     []int32
	count    []int32
	edgeKey  []string
	edgeNext []int32
}

var changeTreeScratchPool = sync.Pool{
	New: func() any { return &changeTreeScratch{} },
}

func getChangeTreeScratch() *changeTreeScratch {
	sc := changeTreeScratchPool.Get().(*changeTreeScratch)
	sc.dirs = append(sc.dirs[:0], nil)
	sc.head = append(sc.head[:0], -1)
	sc.tail = append(sc.tail[:0], -1)
	sc.count = append(sc.count[:0], 0)
	sc.edgeKey = sc.edgeKey[:0]
	sc.edgeNext = sc.edgeNext[:0]
	return sc
}

func putChangeTreeScratch(sc *changeTreeScratch) {
	const maxItems = 1 << 15
	if cap(sc.dirs) > maxItems {
		sc.dirs = nil
	} else {
		clear(sc.dirs)
		sc.dirs = sc.dirs[:0]
	}
	if cap(sc.head) > maxItems {
		sc.head = nil
	}
	if cap(sc.tail) > maxItems {
		sc.tail = nil
	}
	if cap(sc.count) > maxItems {
		sc.count = nil
	}
	if cap(sc.edgeKey) > maxItems {
		sc.edgeKey = nil
	} else {
		clear(sc.edgeKey)
		sc.edgeKey = sc.edgeKey[:0]
	}
	if cap(sc.edgeNext) > maxItems {
		sc.edgeNext = nil
	}
	changeTreeScratchPool.Put(sc)
}

func (sc *changeTreeScratch) addDir(n *changeNode) int32 {
	id := int32(len(sc.dirs))
	n.dirIdx = id
	sc.dirs = append(sc.dirs, n)
	sc.head = append(sc.head, -1)
	sc.tail = append(sc.tail, -1)
	sc.count = append(sc.count, 0)
	return id
}

func (sc *changeTreeScratch) addChild(parentID int32, key string) {
	edgeID := int32(len(sc.edgeKey))
	sc.edgeKey = append(sc.edgeKey, key)
	sc.edgeNext = append(sc.edgeNext, -1)
	if sc.head[parentID] < 0 {
		sc.head[parentID] = edgeID
	} else {
		sc.edgeNext[sc.tail[parentID]] = edgeID
	}
	sc.tail[parentID] = edgeID
	sc.count[parentID]++
}

// areaKeys are the keys of the rows grouping each area's files, which end
// in a slash like a directory's but start with a byte no path does.
var areaKeys = [3]string{AreaStaged: "\x00staged/", AreaUnstaged: "\x00unstaged/"}

// fileKey is the tree key of a file's row.
func fileKey(f FileChange) string {
	prefix := areaKeys[f.Area]
	if prefix == "" {
		return f.Path
	}
	return prefix + f.Path
}

// buildFileKeySlab packs all area-prefixed keys into a single string backing so
// building a changeTree does 1 string allocation instead of one per file.
func buildFileKeySlab(files []FileChange) string {
	total := 0
	for i := range files {
		if prefix := areaKeys[files[i].Area]; prefix != "" {
			total += len(prefix) + len(files[i].Path)
		}
	}
	if total == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(total)
	for i := range files {
		if prefix := areaKeys[files[i].Area]; prefix != "" {
			b.WriteString(prefix)
			b.WriteString(files[i].Path)
		}
	}
	return b.String()
}

func newChangeTree(files []FileChange) changeTree {
	if len(files) == 0 {
		return changeTree{nodes: map[string]*changeNode{}}
	}
	t := changeTree{nodes: make(map[string]*changeNode, len(files)+len(files)/2+4)}
	fileSlab := make([]changeNode, len(files))
	keySlab := buildFileKeySlab(files)
	keyOff := 0
	dirSlab := make([]changeNode, max(16, len(files)/3))
	allocDir := func() *changeNode {
		if len(dirSlab) == 0 {
			dirSlab = make([]changeNode, 64)
		}
		n := &dirSlab[0]
		dirSlab = dirSlab[1:]
		return n
	}
	sc := getChangeTreeScratch()
	defer putChangeTreeScratch(sc)

	for idx, f := range files {
		parent := areaKeys[f.Area]
		var parentID int32
		if parent != "" {
			parentNode := t.nodes[parent]
			if parentNode == nil {
				parentNode = allocDir()
				parentNode.area = f.Area
				sc.addDir(parentNode)
				t.nodes[parent] = parentNode
				sc.addChild(0, parent)
			}
			parentID = parentNode.dirIdx
		}
		var key string
		if parent == "" {
			key = f.Path
		} else {
			klen := len(parent) + len(f.Path)
			key = keySlab[keyOff : keyOff+klen]
			keyOff += klen
		}
		for i := len(parent); i < len(key); i++ {
			if key[i] != '/' {
				continue
			}
			dir := key[:i+1]
			dn := t.nodes[dir]
			if dn == nil {
				dn = allocDir()
				dn.name = key[len(parent):i]
				sc.addDir(dn)
				t.nodes[dir] = dn
				sc.addChild(parentID, dir)
			}
			parent = dir
			parentID = dn.dirIdx
		}
		fn := &fileSlab[idx]
		fn.name = key[len(parent):]
		fn.file = f
		t.nodes[key] = fn
		sc.addChild(parentID, key)
	}
	// Pack every directory's children slice into one contiguous slab.
	childSlab := make([]string, len(sc.edgeKey))
	off := 0
	if nRoot := int(sc.count[0]); nRoot > 0 {
		roots := childSlab[off : off+nRoot : off+nRoot]
		k := 0
		for e := sc.head[0]; e >= 0; e = sc.edgeNext[e] {
			roots[k] = sc.edgeKey[e]
			k++
		}
		t.roots = roots
		off += nRoot
	}
	for id := 1; id < len(sc.dirs); id++ {
		cnt := int(sc.count[id])
		if cnt == 0 {
			sc.dirs[id].children = []string{}
			continue
		}
		ch := childSlab[off : off+cnt : off+cnt]
		k := 0
		for e := sc.head[id]; e >= 0; e = sc.edgeNext[e] {
			ch[k] = sc.edgeKey[e]
			k++
		}
		sc.dirs[id].children = ch
		off += cnt
	}
	if len(t.roots) > 0 && t.nodes[t.roots[0]].area != AreaAll {
		// The staged files come last, above the commit's message.
		slices.SortFunc(t.roots, func(a, b string) int { return cmp.Compare(t.nodes[b].area, t.nodes[a].area) })
		for _, key := range t.roots {
			n := t.nodes[key]
			n.children = t.compact(n.children)
		}
		return t
	}
	t.roots = t.compact(t.roots)
	return t
}

// newFlatChangeTree lists changed files directly under their area (or root
// for AreaAll) with their full relative path as their name, without folders.
func newFlatChangeTree(files []FileChange) changeTree {
	if len(files) == 0 {
		return changeTree{nodes: map[string]*changeNode{}}
	}
	t := changeTree{nodes: make(map[string]*changeNode, len(files)+2)}
	fileSlab := make([]changeNode, len(files))
	keySlab := buildFileKeySlab(files)
	keyOff := 0
	for idx, f := range files {
		parent := areaKeys[f.Area]
		var parentNode *changeNode
		if parent != "" {
			parentNode = t.nodes[parent]
			if parentNode == nil {
				parentNode = &changeNode{children: make([]string, 0, len(files)), area: f.Area}
				t.nodes[parent] = parentNode
				t.roots = append(t.roots, parent)
			}
		}
		var key string
		if parent == "" {
			key = f.Path
		} else {
			klen := len(parent) + len(f.Path)
			key = keySlab[keyOff : keyOff+klen]
			keyOff += klen
		}
		fn := &fileSlab[idx]
		fn.name = f.Path
		fn.file = f
		t.nodes[key] = fn
		if parentNode == nil {
			t.roots = append(t.roots, key)
		} else {
			parentNode.children = append(parentNode.children, key)
		}
	}
	if len(t.roots) > 0 && t.nodes[t.roots[0]].area != AreaAll {
		slices.SortFunc(t.roots, func(a, b string) int { return cmp.Compare(t.nodes[b].area, t.nodes[a].area) })
		for _, key := range t.roots {
			n := t.nodes[key]
			slices.SortFunc(n.children, func(a, b string) int { return cmp.Compare(t.nodes[a].name, t.nodes[b].name) })
		}
		return t
	}
	slices.SortFunc(t.roots, func(a, b string) int { return cmp.Compare(t.nodes[a].name, t.nodes[b].name) })
	return t
}

// compact merges single-directory chains and sorts directories before files.
func (t changeTree) compact(keys []string) []string {
	for i, key := range keys {
		n := t.nodes[key]
		if n.children == nil {
			continue
		}
		if len(n.children) == 1 && t.nodes[n.children[0]].children != nil {
			startOff := len(key) - 1 - len(n.name)
			for len(n.children) == 1 && t.nodes[n.children[0]].children != nil {
				child := n.children[0]
				c := t.nodes[child]
				delete(t.nodes, key)
				key, n = child, c
			}
			n.name = key[startOff : len(key)-1]
		}
		keys[i] = key
		n.children = t.compact(n.children)
	}
	if len(keys) <= 1 {
		return keys
	}
	slices.SortFunc(keys, func(a, b string) int {
		na, nb := t.nodes[a], t.nodes[b]
		da, db := na.children != nil, nb.children != nil
		if da != db {
			if da {
				return -1
			}
			return 1
		}
		return cmp.Compare(na.name, nb.name)
	})
	return keys
}

// children returns a directory's rows, or nil for a file.
func (t changeTree) children(key string) []string {
	if n := t.nodes[key]; n != nil {
		return n.children
	}
	return nil
}

// directories lists every directory row's key.
func (t changeTree) directories() []string {
	var keys []string
	for key, n := range t.nodes {
		if n.children != nil {
			keys = append(keys, key)
		}
	}
	return keys
}

// ancestors lists the directory rows containing path, outermost first.
func (t changeTree) ancestors(path string) []string {
	var keys []string
	for i := range len(path) {
		if path[i] == '/' {
			if n := t.nodes[path[:i+1]]; n != nil && n.children != nil {
				keys = append(keys, path[:i+1])
			}
		}
	}
	return keys
}

// row returns key's index among the rows open shows from roots, or -1 when
// hidden.
func (t changeTree) row(roots []string, key string, open func(string) bool) int {
	index := 0
	var walk func([]string) bool
	walk = func(keys []string) bool {
		for _, k := range keys {
			if k == key {
				return true
			}
			index++
			if n := t.nodes[k]; n.children != nil && open(k) && walk(n.children) {
				return true
			}
		}
		return false
	}
	if walk(roots) {
		return index
	}
	return -1
}
