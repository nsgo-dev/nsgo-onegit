package gitview

import (
	"cmp"
	"crypto/sha256"
	"slices"
	"strconv"
	"strings"
	"time"
)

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
	root := &refNode{children: make([]*refNode, 0, min(len(refs), 16))}
	folders := make(map[string]*refNode, max(8, len(refs)/4))
	folders[""] = root
	leafSlab := make([]refNode, len(refs))
	var folderSlab []refNode
	allocFolder := func() *refNode {
		if len(folderSlab) == 0 {
			folderSlab = make([]refNode, 32)
		}
		n := &folderSlab[0]
		folderSlab = folderSlab[1:]
		return n
	}
	for idx, ref := range refs {
		parent := root
		lastSlash := -1
		for i := range len(ref.Name) {
			if ref.Name[i] != '/' {
				continue
			}
			path := ref.Name[:i]
			folder := folders[path]
			if folder == nil {
				folder = allocFolder()
				folder.name = ref.Name[lastSlash+1 : i]
				folder.path = path
				folder.children = make([]*refNode, 0, 4)
				folders[path] = folder
				parent.children = append(parent.children, folder)
			}
			if ref.Date.After(folder.date) {
				folder.date = ref.Date
			}
			parent = folder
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
		parent.children = append(parent.children, leaf)
	}
	for _, folder := range folders {
		if len(folder.children) > 1 {
			sortRefChildren(folder.children, sortByDate)
		}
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
	return filterRefsLower(nodes, query, isASCII(query))
}

func filterRefsLower(nodes []*refNode, lowerQuery string, asciiQuery bool) []*refNode {
	var kept []*refNode
	for _, n := range nodes {
		if n.children == nil {
			if containsFoldPrepared(n.path, lowerQuery, asciiQuery) {
				kept = append(kept, n)
			}
			continue
		}
		if children := filterRefsLower(n.children, lowerQuery, asciiQuery); len(children) > 0 {
			folder := *n
			folder.children = children
			kept = append(kept, &folder)
		}
	}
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
	q0Upper := q0
	if q0 >= 'a' && q0 <= 'z' {
		q0Upper = q0 - ('a' - 'A')
	}
	limit := len(s) - n
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			return strings.Contains(strings.ToLower(s), lowerQuery)
		}
		if i <= limit && (c == q0 || c == q0Upper) {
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
	return false
}
