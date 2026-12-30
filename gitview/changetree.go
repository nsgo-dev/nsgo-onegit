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

type changeChild struct {
	key  string
	node *changeNode
}

type changeTreeScratch struct {
	dirs     []*changeNode
	head     []int32
	tail     []int32
	count    []int32
	edgeKey  []string
	edgeNode []*changeNode
	edgeNext []int32
	entries  []changeChild
	dirOff   []int32
	dirLen   []int32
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
	sc.edgeNode = sc.edgeNode[:0]
	sc.edgeNext = sc.edgeNext[:0]
	sc.entries = sc.entries[:0]
	sc.dirOff = sc.dirOff[:0]
	sc.dirLen = sc.dirLen[:0]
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
	if cap(sc.edgeNode) > maxItems {
		sc.edgeNode = nil
	} else {
		clear(sc.edgeNode)
		sc.edgeNode = sc.edgeNode[:0]
	}
	if cap(sc.edgeNext) > maxItems {
		sc.edgeNext = nil
	}
	if cap(sc.entries) > maxItems {
		sc.entries = nil
	} else {
		clear(sc.entries)
		sc.entries = sc.entries[:0]
	}
	if cap(sc.dirOff) > maxItems {
		sc.dirOff = nil
	}
	if cap(sc.dirLen) > maxItems {
		sc.dirLen = nil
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

func (sc *changeTreeScratch) addChild(parentID int32, key string, node *changeNode) {
	edgeID := int32(len(sc.edgeKey))
	sc.edgeKey = append(sc.edgeKey, key)
	sc.edgeNode = append(sc.edgeNode, node)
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

	var areaIDs [3]int32
	areaIDs[AreaStaged] = -1
	areaIDs[AreaUnstaged] = -1
	lastDir := ""
	var lastDirID int32 = -1

	for idx, f := range files {
		parent := areaKeys[f.Area]
		var parentID int32
		if parent != "" {
			id := areaIDs[f.Area]
			if id < 0 {
				parentNode := allocDir()
				parentNode.area = f.Area
				id = sc.addDir(parentNode)
				areaIDs[f.Area] = id
				t.nodes[parent] = parentNode
				sc.addChild(0, parent, parentNode)
			}
			parentID = id
		}
		var key string
		if parent == "" {
			key = f.Path
		} else {
			klen := len(parent) + len(f.Path)
			key = keySlab[keyOff : keyOff+klen]
			keyOff += klen
		}
		// Fast path for sorted file lists: reuse the previous file's parent
		// directory when key sits directly under it.
		if lastDirID >= 0 && len(key) > len(lastDir) && strings.HasPrefix(key, lastDir) {
			tail := key[len(lastDir):]
			if strings.IndexByte(tail, '/') < 0 {
				fn := &fileSlab[idx]
				fn.name = tail
				fn.file = f
				t.nodes[key] = fn
				sc.addChild(lastDirID, key, fn)
				continue
			}
		}
		// Fast path for unsorted file lists: check the immediate parent
		// directory before walking every ancestor prefix from the top.
		if lastSlash := strings.LastIndexByte(key, '/'); lastSlash >= len(parent) {
			dir := key[:lastSlash+1]
			if dn := t.nodes[dir]; dn != nil {
				lastDir = dir
				lastDirID = dn.dirIdx
				fn := &fileSlab[idx]
				fn.name = key[lastSlash+1:]
				fn.file = f
				t.nodes[key] = fn
				sc.addChild(dn.dirIdx, key, fn)
				continue
			}
		}
		pos := len(parent)
		for {
			slash := strings.IndexByte(key[pos:], '/')
			if slash < 0 {
				break
			}
			i := pos + slash
			dir := key[:i+1]
			dn := t.nodes[dir]
			if dn == nil {
				dn = allocDir()
				dn.name = key[pos:i]
				sc.addDir(dn)
				t.nodes[dir] = dn
				sc.addChild(parentID, dir, dn)
			}
			parent = dir
			parentID = dn.dirIdx
			pos = i + 1
		}
		if pos > len(areaKeys[f.Area]) {
			lastDir = key[:pos]
			lastDirID = parentID
		}
		fn := &fileSlab[idx]
		fn.name = key[pos:]
		fn.file = f
		t.nodes[key] = fn
		sc.addChild(parentID, key, fn)
	}
	// Flatten each directory's linked edges into contiguous changeChild slices
	// in sc.entries so compacting and sorting need zero map lookups.
	numEdges := len(sc.edgeKey)
	if cap(sc.entries) < numEdges {
		sc.entries = make([]changeChild, numEdges)
	} else {
		sc.entries = sc.entries[:numEdges]
	}
	numDirs := len(sc.dirs)
	if cap(sc.dirOff) < numDirs {
		sc.dirOff = make([]int32, numDirs)
		sc.dirLen = make([]int32, numDirs)
	} else {
		sc.dirOff = sc.dirOff[:numDirs]
		sc.dirLen = sc.dirLen[:numDirs]
	}
	off := 0
	for id := 0; id < numDirs; id++ {
		cnt := int(sc.count[id])
		sc.dirOff[id] = int32(off)
		sc.dirLen[id] = int32(cnt)
		k := off
		for e := sc.head[id]; e >= 0; e = sc.edgeNext[e] {
			sc.entries[k] = changeChild{key: sc.edgeKey[e], node: sc.edgeNode[e]}
			k++
		}
		off += cnt
	}
	// Pack final compacted children keys into one contiguous slab.
	childSlab := make([]string, numEdges)
	slabOff := 0
	var compactDir func(dirID int32) []string
	compactDir = func(dirID int32) []string {
		o := int(sc.dirOff[dirID])
		n := int(sc.dirLen[dirID])
		if n == 0 {
			return []string{}
		}
		slice := sc.entries[o : o+n]
		for i := range slice {
			key, nd := slice[i].key, slice[i].node
			if nd.dirIdx == 0 {
				continue
			}
			// Merge single-directory chains without map lookups.
			curID := nd.dirIdx
			if sc.dirLen[curID] == 1 {
				first := sc.entries[sc.dirOff[curID]]
				if first.node.dirIdx != 0 {
					startOff := len(key) - 1 - len(nd.name)
					for sc.dirLen[curID] == 1 {
						next := sc.entries[sc.dirOff[curID]]
						if next.node.dirIdx == 0 {
							break
						}
						delete(t.nodes, key)
						key, nd = next.key, next.node
						curID = nd.dirIdx
					}
					nd.name = key[startOff : len(key)-1]
					slice[i] = changeChild{key: key, node: nd}
				}
			}
			nd.children = compactDir(curID)
		}
		if n > 1 {
			slices.SortFunc(slice, func(a, b changeChild) int {
				da, db := a.node.dirIdx != 0, b.node.dirIdx != 0
				if da != db {
					if da {
						return -1
					}
					return 1
				}
				return cmp.Compare(a.node.name, b.node.name)
			})
		}
		out := childSlab[slabOff : slabOff+n : slabOff+n]
		for i, c := range slice {
			out[i] = c.key
		}
		slabOff += n
		return out
	}

	rootSlice := sc.entries[sc.dirOff[0] : sc.dirOff[0]+sc.dirLen[0]]
	if len(rootSlice) > 0 && rootSlice[0].node.area != AreaAll {
		// The staged files come last, above the commit's message.
		slices.SortFunc(rootSlice, func(a, b changeChild) int { return cmp.Compare(b.node.area, a.node.area) })
		roots := childSlab[slabOff : slabOff+len(rootSlice) : slabOff+len(rootSlice)]
		slabOff += len(rootSlice)
		for i, c := range rootSlice {
			roots[i] = c.key
			c.node.children = compactDir(c.node.dirIdx)
		}
		t.roots = roots
		return t
	}
	t.roots = compactDir(0)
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
			// All keys under an area share the same fixed area prefix, so
			// lexicographic order on key equals lexicographic order on name.
			slices.Sort(n.children)
		}
		return t
	}
	slices.Sort(t.roots)
	return t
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
