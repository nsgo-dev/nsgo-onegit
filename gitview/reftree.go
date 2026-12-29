package gitview

import (
	"cmp"
	"crypto/sha256"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type refTreeScratch struct {
	dirs     []*refNode
	head     []int32
	tail     []int32
	count    []int32
	edgeNode []*refNode
	edgeNext []int32
}

var refTreeScratchPool = sync.Pool{
	New: func() any { return &refTreeScratch{} },
}

func getRefTreeScratch(root *refNode) *refTreeScratch {
	sc := refTreeScratchPool.Get().(*refTreeScratch)
	sc.dirs = append(sc.dirs[:0], root)
	sc.head = append(sc.head[:0], -1)
	sc.tail = append(sc.tail[:0], -1)
	sc.count = append(sc.count[:0], 0)
	sc.edgeNode = sc.edgeNode[:0]
	sc.edgeNext = sc.edgeNext[:0]
	return sc
}

func putRefTreeScratch(sc *refTreeScratch) {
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
	if cap(sc.edgeNode) > maxItems {
		sc.edgeNode = nil
	} else {
		clear(sc.edgeNode)
		sc.edgeNode = sc.edgeNode[:0]
	}
	if cap(sc.edgeNext) > maxItems {
		sc.edgeNext = nil
	}
	refTreeScratchPool.Put(sc)
}

func (sc *refTreeScratch) addFolder(n *refNode) int32 {
	id := int32(len(sc.dirs))
	sc.dirs = append(sc.dirs, n)
	sc.head = append(sc.head, -1)
	sc.tail = append(sc.tail, -1)
	sc.count = append(sc.count, 0)
	return id
}

func (sc *refTreeScratch) addChild(parentID int32, child *refNode) {
	edgeID := int32(len(sc.edgeNode))
	sc.edgeNode = append(sc.edgeNode, child)
	sc.edgeNext = append(sc.edgeNext, -1)
	if sc.head[parentID] < 0 {
		sc.head[parentID] = edgeID
	} else {
		sc.edgeNext[sc.tail[parentID]] = edgeID
	}
	sc.tail[parentID] = edgeID
	sc.count[parentID]++
}

var filterRefsStackPool = sync.Pool{
	New: func() any { s := make([]*refNode, 0, 64); return &s },
}

// refTrees arrange the refs pane's branches, remote branches and tags by the
// folders of their names.
type refTrees struct {
	branches, remotes, tags []*refNode
	// leavesKey caches the serialized leaf signature used by View.refsKey.
	leavesKey string
}

func newRefTrees(refs Refs, branchSortDate, remoteBranchSortDate, tagSortDate bool) refTrees {
	trees := refTrees{
		branches: newRefTree(refs.Branches, branchSortDate),
		remotes:  newRefTree(refs.Remotes, remoteBranchSortDate),
		tags:     newRefTree(refs.Tags, tagSortDate),
	}
	trees.leavesKey = buildRefTreesLeavesKey(trees.branches, trees.remotes, trees.tags)
	return trees
}

func buildRefTreesLeavesKey(branches, remotes, tags []*refNode) string {
	h := sha256.New()
	var buf [2048]byte
	pos := 0
	flush := func() {
		if pos > 0 {
			h.Write(buf[:pos])
			pos = 0
		}
	}
	writeByte := func(c byte) {
		if pos == len(buf) {
			flush()
		}
		buf[pos] = c
		pos++
	}
	writeStr := func(s string) {
		if len(s) == 0 {
			return
		}
		if pos+len(s) <= len(buf) {
			pos += copy(buf[pos:], s)
			return
		}
		flush()
		if len(s) >= len(buf) {
			h.Write([]byte(s))
			return
		}
		pos = copy(buf[:], s)
	}
	var numBuf [24]byte
	var walk func(nodes []*refNode)
	walk = func(nodes []*refNode) {
		for _, n := range nodes {
			if n.children != nil {
				walk(n.children)
				continue
			}
			writeStr(n.path)
			writeByte(' ')
			writeStr(n.hash)
			writeByte(' ')
			writeStr(n.upstream.Remote)
			writeByte('\x01')
			writeStr(n.upstream.Branch)
			writeByte(' ')
			digits := strconv.AppendInt(numBuf[:0], int64(n.ahead), 10)
			if pos+len(digits) > len(buf) {
				flush()
			}
			pos += copy(buf[pos:], digits)
			writeByte(',')
			digits = strconv.AppendInt(numBuf[:0], int64(n.behind), 10)
			if pos+len(digits) > len(buf) {
				flush()
			}
			pos += copy(buf[pos:], digits)
			writeByte('\n')
		}
	}
	walk(branches)
	writeByte(0)
	walk(remotes)
	writeByte(0)
	walk(tags)
	writeByte(0)
	flush()
	var sum [sha256.Size]byte
	h.Sum(sum[:0])
	return string(sum[:])
}

// refNode is a ref, or a folder of refs when children is not nil. path is
// the ref's name or the folder's prefix without its trailing slash, and name
// its last part. upstream is the remote branch a local branch tracks.
type refNode struct {
	name, path, hash string
	upstream         RemoteBranch
	ahead, behind    int
	date             time.Time
	children         []*refNode
}

// newRefTree arranges refs by the slash-separated folders of their names,
// each level listing folders before refs. A remote's name becomes the folder
// of its branches.
func newRefTree(refs []Ref, sortByDate bool) []*refNode {
	if len(refs) == 0 {
		return []*refNode{}
	}
	var root refNode
	folders := make(map[string]int32, max(8, len(refs)/4))
	folders[""] = 0
	leafSlab := make([]refNode, len(refs))
	folderSlab := make([]refNode, 16)
	allocFolder := func() *refNode {
		if len(folderSlab) == 0 {
			folderSlab = make([]refNode, 16)
		}
		n := &folderSlab[0]
		folderSlab = folderSlab[1:]
		return n
	}
	sc := getRefTreeScratch(&root)
	defer putRefTreeScratch(sc)

	for idx, ref := range refs {
		var parentID int32
		lastSlash := -1
		for i := range len(ref.Name) {
			if ref.Name[i] != '/' {
				continue
			}
			path := ref.Name[:i]
			folderID, exists := folders[path]
			var folder *refNode
			if !exists {
				folder = allocFolder()
				folder.name = ref.Name[lastSlash+1 : i]
				folder.path = path
				folderID = sc.addFolder(folder)
				folders[path] = folderID
				sc.addChild(parentID, folder)
			} else {
				folder = sc.dirs[folderID]
			}
			if ref.Date.After(folder.date) {
				folder.date = ref.Date
			}
			parentID = folderID
			lastSlash = i
		}
		leaf := &leafSlab[idx]
		leaf.name = ref.Name[lastSlash+1:]
		leaf.path = ref.Name
		leaf.hash = ref.Hash
		leaf.upstream = ref.Upstream
		leaf.ahead = ref.Ahead
		leaf.behind = ref.Behind
		leaf.date = ref.Date
		sc.addChild(parentID, leaf)
	}
	childSlab := make([]*refNode, len(sc.edgeNode))
	off := 0
	for id, folder := range sc.dirs {
		cnt := int(sc.count[id])
		if cnt == 0 {
			folder.children = []*refNode{}
			continue
		}
		ch := childSlab[off : off+cnt : off+cnt]
		k := 0
		for e := sc.head[id]; e >= 0; e = sc.edgeNext[e] {
			ch[k] = sc.edgeNode[e]
			k++
		}
		if cnt > 1 {
			sortRefChildren(ch, sortByDate)
		}
		folder.children = ch
		off += cnt
	}
	return root.children
}

// sortRefChildren lists folders before refs, sorted either by latest commit
// date (newest first) or by name.
func sortRefChildren(nodes []*refNode, sortByDate bool) {
	slices.SortStableFunc(nodes, func(a, b *refNode) int {
		if fa, fb := a.children != nil, b.children != nil; fa != fb {
			if fa {
				return -1
			}
			return 1
		}
		if sortByDate && !a.date.Equal(b.date) {
			if a.date.After(b.date) {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.name, b.name)
	})
}

// addRefFolder adds a folder for path to nodes, with its parents, unless
// they exist, so a remote without fetched branches still has a row.
func addRefFolder(nodes []*refNode, path string) []*refNode {
	return addRefFolderSorted(nodes, path, false)
}

func addRefFolderSorted(nodes []*refNode, path string, sortByDate bool) []*refNode {
	if path == "" {
		return nodes
	}
	current, prefix := &nodes, ""
	for _, part := range strings.Split(path, "/") {
		if prefix == "" {
			prefix = part
		} else {
			prefix += "/" + part
		}
		var folder *refNode
		for _, n := range *current {
			if n.path == prefix && n.children != nil {
				folder = n
				break
			}
		}
		if folder == nil {
			folder = &refNode{name: part, path: prefix, children: []*refNode{}}
			*current = append(*current, folder)
			sortRefChildren(*current, sortByDate)
		}
		current = &folder.children
	}
	return nodes
}

// filterRefs keeps the refs whose name contains query, ignoring case, and
// the folders leading to them. An empty query keeps every ref.
func filterRefs(nodes []*refNode, query string) []*refNode {
	query = strings.ToLower(query)
	if query == "" {
		return nodes
	}
	stackPtr := filterRefsStackPool.Get().(*[]*refNode)
	state := filterRefsState{
		lowerQuery: query,
		asciiQuery: isASCII(query),
		stack:      (*stackPtr)[:0],
	}
	out := state.filter(nodes)
	if cap(state.stack) <= 1<<14 {
		clear(state.stack)
		*stackPtr = state.stack[:0]
		filterRefsStackPool.Put(stackPtr)
	}
	return out
}

type filterRefsState struct {
	lowerQuery string
	asciiQuery bool
	stack      []*refNode
	folderSlab []refNode
	ptrSlab    []*refNode
}

func (st *filterRefsState) allocFolder(src *refNode, children []*refNode) *refNode {
	if len(st.folderSlab) == 0 {
		st.folderSlab = make([]refNode, 12)
	}
	f := &st.folderSlab[0]
	st.folderSlab = st.folderSlab[1:]
	*f = *src
	f.children = children
	return f
}

func (st *filterRefsState) allocSlice(items []*refNode) []*refNode {
	n := len(items)
	if len(st.ptrSlab) < n {
		st.ptrSlab = make([]*refNode, max(32, n))
	}
	out := st.ptrSlab[:n:n]
	copy(out, items)
	st.ptrSlab = st.ptrSlab[n:]
	return out
}

func (st *filterRefsState) filter(nodes []*refNode) []*refNode {
	mark := len(st.stack)
	for _, n := range nodes {
		if n.children == nil {
			if containsFoldPrepared(n.path, st.lowerQuery, st.asciiQuery) {
				st.stack = append(st.stack, n)
			}
			continue
		}
		if children := st.filter(n.children); len(children) > 0 {
			st.stack = append(st.stack, st.allocFolder(n, children))
		}
	}
	if len(st.stack) == mark {
		return nil
	}
	kept := st.allocSlice(st.stack[mark:])
	st.stack = st.stack[:mark]
	return kept
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

// containsFoldPrepared reports whether strings.ToLower(s) contains lowerQuery
// (already lowercased), avoiding allocations for ASCII strings.
func containsFoldPrepared(s, lowerQuery string, asciiQuery bool) bool {
	n := len(lowerQuery)
	if n == 0 {
		return true
	}
	if !asciiQuery {
		return strings.Contains(strings.ToLower(s), lowerQuery)
	}
	if len(s) < n {
		if !isASCII(s) {
			return strings.Contains(strings.ToLower(s), lowerQuery)
		}
		return false
	}
	q0 := lowerQuery[0]
	limit := len(s) - n
	if q0 >= 'a' && q0 <= 'z' {
		for i := 0; i <= limit; i++ {
			c := s[i]
			if c >= 0x80 {
				return strings.Contains(strings.ToLower(s), lowerQuery)
			}
			if (c | 0x20) == q0 {
				match := true
				for j := 1; j < n; j++ {
					sc := s[i+j]
					if sc >= 0x80 {
						return strings.Contains(strings.ToLower(s), lowerQuery)
					}
					if sc >= 'A' && sc <= 'Z' {
						sc += 'a' - 'A'
					}
					if sc != lowerQuery[j] {
						match = false
						break
					}
				}
				if match {
					return true
				}
			}
		}
	} else {
		for i := 0; i <= limit; i++ {
			c := s[i]
			if c >= 0x80 {
				return strings.Contains(strings.ToLower(s), lowerQuery)
			}
			if c == q0 {
				match := true
				for j := 1; j < n; j++ {
					sc := s[i+j]
					if sc >= 0x80 {
						return strings.Contains(strings.ToLower(s), lowerQuery)
					}
					if sc >= 'A' && sc <= 'Z' {
						sc += 'a' - 'A'
					}
					if sc != lowerQuery[j] {
						match = false
						break
					}
				}
				if match {
					return true
				}
			}
		}
	}
	for i := limit + 1; i < len(s); i++ {
		if s[i] >= 0x80 {
			return strings.Contains(strings.ToLower(s), lowerQuery)
		}
	}
	return false
}
