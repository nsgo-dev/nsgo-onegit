package gitview

import (
	"bytes"
	"hash/maphash"
	"slices"
	"sync"
	"unicode"
	"unicode/utf8"
)

var diffHashSeed = maphash.MakeSeed()

// myersScratch holds reusable buffers for line splitting, whitespace
// normalization, line-ID interning, and Myers diff tracing.
type myersScratch struct {
	v       []int32
	trace   []int32
	marks   []bool
	idA     []int32
	idB     []int32
	seenInB []bool
	compA   []int32
	compB   []int32
	origA   []int32
	origB   []int32
	offA    []int32
	hashes  []uint64
	table   []int32
	linesA  [][]byte
	linesB  [][]byte
	norm    [][]byte
	normBuf []byte
	lineBuf []byte
}

var myersScratchPool = sync.Pool{
	New: func() any {
		return &myersScratch{}
	},
}

func getMyersScratch() *myersScratch {
	return myersScratchPool.Get().(*myersScratch)
}

func putMyersScratch(sc *myersScratch) {
	// Drop oversized slices so rare huge files do not stay pinned in the pool.
	const maxInts = 1 << 18
	const maxLines = 1 << 15
	const maxBytes = 2 << 20
	if cap(sc.v) > maxInts {
		sc.v = nil
	}
	if cap(sc.trace) > maxInts {
		sc.trace = nil
	}
	if cap(sc.marks) > maxInts {
		sc.marks = nil
	}
	if cap(sc.idA) > maxLines {
		sc.idA = nil
	}
	if cap(sc.idB) > maxLines {
		sc.idB = nil
	}
	if cap(sc.seenInB) > maxLines {
		sc.seenInB = nil
	}
	if cap(sc.compA) > maxLines {
		sc.compA = nil
	}
	if cap(sc.compB) > maxLines {
		sc.compB = nil
	}
	if cap(sc.origA) > maxLines {
		sc.origA = nil
	}
	if cap(sc.origB) > maxLines {
		sc.origB = nil
	}
	if cap(sc.offA) > maxLines {
		sc.offA = nil
	}
	if cap(sc.hashes) > maxLines {
		sc.hashes = nil
	}
	if cap(sc.table) > maxInts {
		sc.table = nil
	}
	if cap(sc.linesA) > maxLines {
		sc.linesA = nil
	} else {
		clear(sc.linesA)
		sc.linesA = sc.linesA[:0]
	}
	if cap(sc.linesB) > maxLines {
		sc.linesB = nil
	} else {
		clear(sc.linesB)
		sc.linesB = sc.linesB[:0]
	}
	if cap(sc.norm) > maxLines*2 {
		sc.norm = nil
	} else {
		clear(sc.norm)
		sc.norm = sc.norm[:0]
	}
	if cap(sc.normBuf) > maxBytes {
		sc.normBuf = nil
	} else {
		sc.normBuf = sc.normBuf[:0]
	}
	if cap(sc.lineBuf) > 1<<16 {
		sc.lineBuf = nil
	} else {
		sc.lineBuf = sc.lineBuf[:0]
	}
	myersScratchPool.Put(sc)
}

// appendSplitLines splits data on '\n' into dst, matching bytes.Split(data, []byte("\n")).
func appendSplitLines(dst [][]byte, data []byte) [][]byte {
	est := len(data)/48 + 16
	if cap(dst) < est {
		dst = slices.Grow(dst[:0], est)
	} else {
		dst = dst[:0]
	}
	rem := data
	for {
		if nl := bytes.IndexByte(rem, '\n'); nl >= 0 {
			dst = append(dst, rem[:nl])
			rem = rem[nl+1:]
		} else {
			dst = append(dst, rem)
			break
		}
	}
	return dst
}

// appendSplitLinesOffsets splits data on '\n' into dst and records each line's
// starting byte offset within data into offs.
func appendSplitLinesOffsets(dst [][]byte, offs []int32, data []byte) ([][]byte, []int32) {
	est := len(data)/48 + 16
	if cap(dst) < est {
		dst = slices.Grow(dst[:0], est)
	} else {
		dst = dst[:0]
	}
	if cap(offs) < est {
		offs = slices.Grow(offs[:0], est)
	} else {
		offs = offs[:0]
	}
	pos := 0
	for {
		offs = append(offs, int32(pos))
		if nl := bytes.IndexByte(data[pos:], '\n'); nl >= 0 {
			dst = append(dst, data[pos:pos+nl])
			pos += nl + 1
		} else {
			dst = append(dst, data[pos:])
			break
		}
	}
	return dst, offs
}

// internDiffLines assigns exact int32 equivalence IDs to lines in a and b
// using stdlib hash/maphash and collision-verified bytes.Equal lookups.
// Because Myers diff only ever compares a[x] against b[y], lines in b that do
// not appear in a receive -1 and never match any idA[x] >= 0.
// seenInB[id] records whether equivalence class id from a appears in b.
func internDiffLines(sc *myersScratch, a, b [][]byte) (idA, idB []int32, seenInB []bool) {
	n, m := len(a), len(b)
	if cap(sc.idA) < n {
		sc.idA = make([]int32, n)
	} else {
		sc.idA = sc.idA[:n]
	}
	if cap(sc.idB) < m {
		sc.idB = make([]int32, m)
	} else {
		sc.idB = sc.idB[:m]
	}
	if cap(sc.seenInB) < n {
		sc.seenInB = make([]bool, n)
	} else {
		sc.seenInB = sc.seenInB[:n]
		clear(sc.seenInB)
	}
	if cap(sc.hashes) < n {
		sc.hashes = make([]uint64, n)
	} else {
		sc.hashes = sc.hashes[:n]
	}
	tableSize := 16
	for tableSize < n*2 {
		tableSize <<= 1
	}
	if cap(sc.table) < tableSize {
		sc.table = make([]int32, tableSize)
	} else {
		sc.table = sc.table[:tableSize]
		clear(sc.table)
	}
	mask := uint64(tableSize - 1)
	table := sc.table
	hashes := sc.hashes
	idA = sc.idA
	idB = sc.idB
	seenInB = sc.seenInB
	seed := diffHashSeed

	for i, line := range a {
		h := maphash.Bytes(seed, line)
		hashes[i] = h
		slot := h & mask
		for {
			entry := table[slot]
			if entry == 0 {
				table[slot] = int32(i + 1)
				idA[i] = int32(i)
				break
			}
			idx := int(entry - 1)
			if hashes[idx] == h && bytes.Equal(a[idx], line) {
				idA[i] = int32(idx)
				break
			}
			slot = (slot + 1) & mask
		}
	}

	// Delta-aligned fast path: most lines in b match a[j-delta] verbatim,
	// skipping maphash.Bytes and hash-table probing while remaining exact.
	delta := 0
	for j, line := range b {
		if i := j - delta; uint(i) < uint(n) && bytes.Equal(a[i], line) {
			id := idA[i]
			idB[j] = id
			seenInB[id] = true
			continue
		}
		h := maphash.Bytes(seed, line)
		slot := h & mask
		found := int32(-1)
		for {
			entry := table[slot]
			if entry == 0 {
				break
			}
			idx := int(entry - 1)
			if hashes[idx] == h && bytes.Equal(a[idx], line) {
				found = int32(idx)
				break
			}
			slot = (slot + 1) & mask
		}
		idB[j] = found
		if found >= 0 {
			seenInB[found] = true
			if j+1 < m && int(found)+1 < n && bytes.Equal(a[found+1], b[j+1]) {
				delta = j - int(found)
			}
		}
	}
	return idA, idB, seenInB
}

// internDiffLinesIgnoreWS assigns exact whitespace-ignored int32 equivalence
// IDs to lines in a and b. Only lines of a (and lines of b that do not match
// a[j-delta] verbatim) are whitespace-stripped and hashed.
func internDiffLinesIgnoreWS(sc *myersScratch, a, b [][]byte) (idA, idB []int32, seenInB []bool) {
	n, m := len(a), len(b)
	midBytes := 0
	for _, l := range a {
		midBytes += len(l)
	}
	if cap(sc.norm) < n {
		sc.norm = make([][]byte, n)
	} else {
		sc.norm = sc.norm[:n]
	}
	normA := sc.norm
	if cap(sc.normBuf) < midBytes {
		sc.normBuf = make([]byte, midBytes)
	} else {
		sc.normBuf = sc.normBuf[:midBytes]
	}
	normBuf := sc.normBuf
	offNorm := 0
	for i, l := range a {
		w := stripWhitespaceInto(normBuf[offNorm:], l)
		normA[i] = normBuf[offNorm : offNorm+w]
		offNorm += w
	}

	if cap(sc.idA) < n {
		sc.idA = make([]int32, n)
	} else {
		sc.idA = sc.idA[:n]
	}
	if cap(sc.idB) < m {
		sc.idB = make([]int32, m)
	} else {
		sc.idB = sc.idB[:m]
	}
	if cap(sc.seenInB) < n {
		sc.seenInB = make([]bool, n)
	} else {
		sc.seenInB = sc.seenInB[:n]
		clear(sc.seenInB)
	}
	if cap(sc.hashes) < n {
		sc.hashes = make([]uint64, n)
	} else {
		sc.hashes = sc.hashes[:n]
	}
	tableSize := 16
	for tableSize < n*2 {
		tableSize <<= 1
	}
	if cap(sc.table) < tableSize {
		sc.table = make([]int32, tableSize)
	} else {
		sc.table = sc.table[:tableSize]
		clear(sc.table)
	}
	mask := uint64(tableSize - 1)
	table := sc.table
	hashes := sc.hashes
	idA = sc.idA
	idB = sc.idB
	seenInB = sc.seenInB
	seed := diffHashSeed

	for i, line := range normA {
		h := maphash.Bytes(seed, line)
		hashes[i] = h
		slot := h & mask
		for {
			entry := table[slot]
			if entry == 0 {
				table[slot] = int32(i + 1)
				idA[i] = int32(i)
				break
			}
			idx := int(entry - 1)
			if hashes[idx] == h && bytes.Equal(normA[idx], line) {
				idA[i] = int32(idx)
				break
			}
			slot = (slot + 1) & mask
		}
	}

	delta := 0
	for j, line := range b {
		if i := j - delta; uint(i) < uint(n) && bytes.Equal(a[i], line) {
			id := idA[i]
			idB[j] = id
			seenInB[id] = true
			continue
		}
		if cap(sc.lineBuf) < len(line) {
			sc.lineBuf = make([]byte, max(len(line), 256))
		}
		w := stripWhitespaceInto(sc.lineBuf[:len(line)], line)
		norm := sc.lineBuf[:w]
		h := maphash.Bytes(seed, norm)
		slot := h & mask
		found := int32(-1)
		for {
			entry := table[slot]
			if entry == 0 {
				break
			}
			idx := int(entry - 1)
			if hashes[idx] == h && bytes.Equal(normA[idx], norm) {
				found = int32(idx)
				break
			}
			slot = (slot + 1) & mask
		}
		idB[j] = found
		if found >= 0 {
			seenInB[found] = true
			if j+1 < m && int(found)+1 < n && bytes.Equal(a[found+1], b[j+1]) {
				delta = j - int(found)
			}
		}
	}
	return idA, idB, seenInB
}

// equalIgnoreWhitespace reports whether a and b are identical after removing
// all Unicode whitespace, matching bytes.Equal(stripWhitespace(a), stripWhitespace(b))
// without allocating.
func equalIgnoreWhitespace(a, b []byte) bool {
	if bytes.Equal(a, b) {
		return true
	}
	ia, ib := 0, 0
	na, nb := len(a), len(b)
	for {
		for ia < na {
			c := a[ia]
			if c > ' ' && c < utf8.RuneSelf {
				break
			}
			if c == ' ' || (c >= '\t' && c <= '\r') {
				ia++
				continue
			}
			if c >= utf8.RuneSelf {
				r, sz := utf8.DecodeRune(a[ia:])
				if unicode.IsSpace(r) {
					ia += sz
					continue
				}
			}
			break
		}
		for ib < nb {
			c := b[ib]
			if c > ' ' && c < utf8.RuneSelf {
				break
			}
			if c == ' ' || (c >= '\t' && c <= '\r') {
				ib++
				continue
			}
			if c >= utf8.RuneSelf {
				r, sz := utf8.DecodeRune(b[ib:])
				if unicode.IsSpace(r) {
					ib += sz
					continue
				}
			}
			break
		}
		if ia == na || ib == nb {
			return ia == na && ib == nb
		}
		ca, cb := a[ia], b[ib]
		if ca < utf8.RuneSelf && cb < utf8.RuneSelf {
			if ca != cb {
				return false
			}
			ia++
			ib++
			continue
		}
		ra, sa := utf8.DecodeRune(a[ia:])
		rb, sb := utf8.DecodeRune(b[ib:])
		if ra != rb {
			return false
		}
		ia += sa
		ib += sb
	}
}

// ignoreWhitespaceBefore aligns lines of before that match after when
// whitespace is ignored, so a diff between the returned bytes and after
// hides whitespace-only changes while keeping exact 1:1 line numbers.
func ignoreWhitespaceBefore(before, after []byte) []byte {
	if len(before) == 0 || len(after) == 0 || bytes.Equal(before, after) {
		return before
	}
	// Trim identical full lines at the start and end before splitting.
	minLen := min(len(before), len(after))
	diffPos := 0
	for diffPos < minLen && before[diffPos] == after[diffPos] {
		diffPos++
	}
	prefixBytes := 0
	if diffPos > 0 {
		if nl := bytes.LastIndexByte(before[:diffPos], '\n'); nl >= 0 {
			prefixBytes = nl + 1
		}
	}
	remBefore := before[prefixBytes:]
	remAfter := after[prefixBytes:]
	minLen = min(len(remBefore), len(remAfter))
	suf := 0
	for suf < minLen && remBefore[len(remBefore)-1-suf] == remAfter[len(remAfter)-1-suf] {
		suf++
	}
	suffixStartA := len(remBefore)
	suffixStartB := len(remAfter)
	if suf > 0 {
		tail := remBefore[len(remBefore)-suf:]
		if nl := bytes.IndexByte(tail, '\n'); nl >= 0 {
			keep := suf - nl // includes the leading '\n' before identical suffix lines
			suffixStartA = len(remBefore) - keep
			suffixStartB = len(remAfter) - keep
		}
	}
	midBefore := remBefore[:suffixStartA]
	midAfter := remAfter[:suffixStartB]

	sc := getMyersScratch()
	defer putMyersScratch(sc)

	sc.linesA = appendSplitLines(sc.linesA, midBefore)
	sc.linesB = appendSplitLines(sc.linesB, midAfter)
	midA := sc.linesA
	midB := sc.linesB
	// Trim leading and trailing lines that are equal or whitespace-equal
	// without allocating normalized buffers for them.
	changed := false
	leadEq := 0
	for leadEq < len(midA) && leadEq < len(midB) {
		if bytes.Equal(midA[leadEq], midB[leadEq]) {
			leadEq++
			continue
		}
		if equalIgnoreWhitespace(midA[leadEq], midB[leadEq]) {
			midA[leadEq] = midB[leadEq]
			changed = true
			leadEq++
			continue
		}
		break
	}
	tailEq := 0
	for tailEq < len(midA)-leadEq && tailEq < len(midB)-leadEq {
		ia := len(midA) - 1 - tailEq
		ib := len(midB) - 1 - tailEq
		if bytes.Equal(midA[ia], midB[ib]) {
			tailEq++
			continue
		}
		if equalIgnoreWhitespace(midA[ia], midB[ib]) {
			midA[ia] = midB[ib]
			changed = true
			tailEq++
			continue
		}
		break
	}
	workA := midA[leadEq : len(midA)-tailEq]
	workB := midB[leadEq : len(midB)-tailEq]
	if len(workA) > 0 && len(workB) > 0 {
		idA, idB, seenInB := internDiffLinesIgnoreWS(sc, workA, workB)
		atA, atB := 0, 0
		for _, h := range lineHunksFromIDs(sc, idA, idB, seenInB, 0) {
			for atA < h.OldStart && atB < h.NewStart {
				if !bytes.Equal(workA[atA], workB[atB]) {
					workA[atA] = workB[atB]
					changed = true
				}
				atA++
				atB++
			}
			atA, atB = h.OldEnd, h.NewEnd
		}
		for atA < len(workA) && atB < len(workB) {
			if !bytes.Equal(workA[atA], workB[atB]) {
				workA[atA] = workB[atB]
				changed = true
			}
			atA++
			atB++
		}
	}
	if !changed {
		return before
	}
	// Reassemble prefix + modified middle lines + suffix in a single allocation.
	total := prefixBytes + (len(remBefore) - suffixStartA)
	if len(midA) > 0 {
		total += len(midA) - 1
		for _, l := range midA {
			total += len(l)
		}
	}
	out := make([]byte, total)
	off := 0
	if prefixBytes > 0 {
		off += copy(out[off:], before[:prefixBytes])
	}
	for i, l := range midA {
		if i > 0 {
			out[off] = '\n'
			off++
		}
		off += copy(out[off:], l)
	}
	if suffixStartA < len(remBefore) {
		copy(out[off:], remBefore[suffixStartA:])
	}
	return out
}

func joinLines(lines [][]byte) []byte {
	if len(lines) == 0 {
		return nil
	}
	total := len(lines) - 1
	for _, l := range lines {
		total += len(l)
	}
	out := make([]byte, total)
	pos := 0
	for i, l := range lines {
		if i > 0 {
			out[pos] = '\n'
			pos++
		}
		pos += copy(out[pos:], l)
	}
	return out
}

// stripWhitespaceInto copies line with all Unicode whitespace removed into
// dst (which must have len(dst) >= len(line)) and returns the written length.
func stripWhitespaceInto(dst, line []byte) int {
	if len(line) == 0 {
		return 0
	}
	out := dst[:len(line)]
	w := 0
	for i := 0; i < len(line); i++ {
		b := line[i]
		if b > ' ' && b < utf8.RuneSelf {
			out[w] = b
			w++
			continue
		}
		if b == ' ' || (b >= '\t' && b <= '\r') {
			continue
		}
		if b >= utf8.RuneSelf {
			return copy(out, stripWhitespaceUnicode(line))
		}
		out[w] = b
		w++
	}
	return w
}

// stripWhitespace removes all Unicode whitespace characters from line.
func stripWhitespace(line []byte) []byte {
	for i, b := range line {
		if b >= utf8.RuneSelf {
			return stripWhitespaceUnicode(line)
		}
		if b == ' ' || b == '\t' || b == '\r' || b == '\n' || b == '\v' || b == '\f' {
			out := make([]byte, i, len(line)-1)
			copy(out, line[:i])
			for j := i + 1; j < len(line); j++ {
				c := line[j]
				if c >= utf8.RuneSelf {
					return stripWhitespaceUnicode(line)
				}
				if c != ' ' && c != '\t' && c != '\r' && c != '\n' && c != '\v' && c != '\f' {
					out = append(out, c)
				}
			}
			return out
		}
	}
	return line
}

func stripWhitespaceUnicode(line []byte) []byte {
	return bytes.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, line)
}

// lineStats counts the lines a shortest edit from before to after adds and
// deletes, splitting both on \n as Git's line counts do.
func lineStats(before, after []byte) (added, deleted int) {
	if len(before) == 0 {
		return countSplitLines(after), 0
	}
	if len(after) == 0 {
		return 0, countSplitLines(before)
	}
	b1 := bytes.TrimSuffix(before, []byte("\n"))
	b2 := bytes.TrimSuffix(after, []byte("\n"))
	if bytes.Equal(b1, b2) {
		return 0, 0
	}
	// Trim identical full lines at the start and end before allocating line slices.
	minLen := min(len(b1), len(b2))
	diffPos := 0
	for diffPos < minLen && b1[diffPos] == b2[diffPos] {
		diffPos++
	}
	if diffPos > 0 {
		if nl := bytes.LastIndexByte(b1[:diffPos], '\n'); nl >= 0 {
			b1 = b1[nl+1:]
			b2 = b2[nl+1:]
		}
	}
	minLen = min(len(b1), len(b2))
	suf := 0
	for suf < minLen && b1[len(b1)-1-suf] == b2[len(b2)-1-suf] {
		suf++
	}
	if suf > 0 {
		tail := b1[len(b1)-suf:]
		if nl := bytes.IndexByte(tail, '\n'); nl >= 0 {
			cut := suf - nl
			b1 = b1[:len(b1)-cut]
			b2 = b2[:len(b2)-cut]
		}
	}
	sc := getMyersScratch()
	defer putMyersScratch(sc)

	sc.linesA = appendSplitLines(sc.linesA, b1)
	sc.linesB = appendSplitLines(sc.linesB, b2)
	a, b := sc.linesA, sc.linesB
	for len(a) > 0 && len(b) > 0 && bytes.Equal(a[0], b[0]) {
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && bytes.Equal(a[len(a)-1], b[len(b)-1]) {
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	d := editDistanceWithScratch(sc, a, b)
	// d = deleted + added and len(b)-len(a) = added - deleted.
	added = (d + len(b) - len(a)) / 2
	return added, d - added
}

func countSplitLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	trimmed := bytes.TrimSuffix(data, []byte("\n"))
	return bytes.Count(trimmed, []byte("\n")) + 1
}

func splitLines(data []byte) [][]byte {
	if len(data) == 0 {
		return nil
	}
	return bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
}

func ensureMyersV32(buf []int32, oldOff, newOff, d int) []int32 {
	need := 2*newOff + 1
	if cap(buf) < need {
		nv := make([]int32, need)
		if d > 0 {
			copy(nv[newOff-d:newOff+d+1], buf[oldOff-d:oldOff+d+1])
		}
		return nv
	}
	nv := buf[:need]
	if d > 0 {
		copy(nv[newOff-d:newOff+d+1], buf[oldOff-d:oldOff+d+1])
	}
	return nv
}

// editDistance is the fewest lines deleted from a and added to b that turn
// one into the other, by Myers' algorithm.
func editDistance(a, b [][]byte) int {
	sc := getMyersScratch()
	defer putMyersScratch(sc)
	return editDistanceWithScratch(sc, a, b)
}

func editDistanceWithScratch(sc *myersScratch, a, b [][]byte) int {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return n + m
	}
	if n >= 16 && m >= 16 {
		idA, idB, seenInB := internDiffLines(sc, a, b)
		return editDistanceFromIDs(sc, idA, idB, seenInB)
	}
	maxD := n + m
	off := min(maxD+1, 64)
	need := 2*off + 1
	if cap(sc.v) < need {
		sc.v = make([]int32, need)
	} else {
		sc.v = sc.v[:need]
		clear(sc.v)
	}
	v := sc.v
	for d := 0; d <= maxD; d++ {
		if d+1 >= off {
			newOff := min(maxD+1, off*2)
			v = ensureMyersV32(v, off, newOff, d)
			sc.v = v
			off = newOff
		}
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || k != d && v[off+k-1] < v[off+k+1] {
				x = int(v[off+k+1])
			} else {
				x = int(v[off+k-1]) + 1
			}
			y := x - k
			for x < n && y < m && bytes.Equal(a[x], b[y]) {
				x, y = x+1, y+1
			}
			v[off+k] = int32(x)
			if x >= n && y >= m {
				return d
			}
		}
	}
	return maxD
}

// editDistanceFromIDs computes the exact shortest edit distance between idA and
// idB after eliminating lines that never appear on the opposite side (which
// cannot belong to any common subsequence) and trimming common ends.
func editDistanceFromIDs(sc *myersScratch, idA, idB []int32, seenInB []bool) int {
	n, m := len(idA), len(idB)
	compA := sc.compA[:0]
	if cap(compA) < n {
		compA = make([]int32, 0, n)
	}
	for _, id := range idA {
		if seenInB[id] {
			compA = append(compA, id)
		}
	}
	sc.compA = compA

	compB := sc.compB[:0]
	if cap(compB) < m {
		compB = make([]int32, 0, m)
	}
	for _, id := range idB {
		if id >= 0 {
			compB = append(compB, id)
		}
	}
	sc.compB = compB

	dropped := (n - len(compA)) + (m - len(compB))
	p := 0
	for p < len(compA) && p < len(compB) && compA[p] == compB[p] {
		p++
	}
	compA, compB = compA[p:], compB[p:]
	s := 0
	for s < len(compA) && s < len(compB) && compA[len(compA)-1-s] == compB[len(compB)-1-s] {
		s++
	}
	coreA := compA[:len(compA)-s]
	coreB := compB[:len(compB)-s]
	cn, cm := len(coreA), len(coreB)
	if cn == 0 || cm == 0 {
		return dropped + cn + cm
	}
	maxD := cn + cm
	off := min(maxD+1, 64)
	need := 2*off + 1
	if cap(sc.v) < need {
		sc.v = make([]int32, need)
	} else {
		sc.v = sc.v[:need]
		clear(sc.v)
	}
	v := sc.v
	for d := 0; d <= maxD; d++ {
		if d+1 >= off {
			newOff := min(maxD+1, off*2)
			v = ensureMyersV32(v, off, newOff, d)
			sc.v = v
			off = newOff
		}
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || k != d && v[off+k-1] < v[off+k+1] {
				x = int(v[off+k+1])
			} else {
				x = int(v[off+k-1]) + 1
			}
			y := x - k
			for uint(x) < uint(len(coreA)) && uint(y) < uint(len(coreB)) && coreA[x] == coreB[y] {
				x, y = x+1, y+1
			}
			v[off+k] = int32(x)
			if x >= cn && y >= cm {
				return dropped + d
			}
		}
	}
	return dropped + maxD
}

// lineHunk is a run of changed lines: lines OldStart to OldEnd of the old
// text, from 0 and excluded at the end, give way to NewStart to NewEnd of
// the new one.
type lineHunk struct{ OldStart, OldEnd, NewStart, NewEnd int }

// maxEditLines bounds the edit lineHunks traces; a larger edit is one hunk.
const maxEditLines = 20000

// lineHunks lists the runs of lines a shortest edit from a to b changes, by
// Myers' algorithm, packing only active same-parity diagonals into int32
// trace storage with pooled frontier and line-equivalence buffers.
func lineHunks(a, b [][]byte) []lineHunk {
	sc := getMyersScratch()
	defer putMyersScratch(sc)
	return lineHunksWithScratch(sc, a, b)
}

func lineHunksWithScratch(sc *myersScratch, a, b [][]byte) []lineHunk {
	origN, origM := len(a), len(b)
	prefix := 0
	for prefix < origN && prefix < origM && bytes.Equal(a[prefix], b[prefix]) {
		prefix++
	}
	a, b = a[prefix:], b[prefix:]
	n, m := len(a), len(b)
	suffix := 0
	for suffix < n && suffix < m && bytes.Equal(a[n-1-suffix], b[m-1-suffix]) {
		suffix++
	}
	a, b = a[:n-suffix], b[:m-suffix]
	n, m = len(a), len(b)
	if n == 0 && m == 0 {
		return nil
	}
	if n == 0 || m == 0 {
		return []lineHunk{{OldStart: prefix, OldEnd: prefix + n, NewStart: prefix, NewEnd: prefix + m}}
	}
	if n >= 16 && m >= 16 {
		idA, idB, seenInB := internDiffLines(sc, a, b)
		return lineHunksFromIDs(sc, idA, idB, seenInB, prefix)
	}
	maxD := min(n+m, maxEditLines)
	off := min(maxD+1, 64)
	needV := 2*off + 1
	if cap(sc.v) < needV {
		sc.v = make([]int32, needV)
	} else {
		sc.v = sc.v[:needV]
		clear(sc.v)
	}
	v := sc.v
	// Store only the d active diagonals from step d-1 (k = -(d-1), ..., d-1
	// step 2) in a pooled flat int32 buffer starting at index (d-1)*d/2.
	initD := min(maxD+1, 64)
	initTrace := initD * (initD + 1) / 2
	if cap(sc.trace) < initTrace {
		sc.trace = make([]int32, 0, initTrace)
	} else {
		sc.trace = sc.trace[:0]
	}
	trace := sc.trace
	d := 0
searchBytes:
	for ; d <= n+m; d++ {
		if d > maxEditLines {
			sc.trace = trace
			return []lineHunk{{OldStart: prefix, OldEnd: prefix + n, NewStart: prefix, NewEnd: prefix + m}}
		}
		if d+1 >= off {
			newOff := min(maxD+1, off*2)
			v = ensureMyersV32(v, off, newOff, d)
			sc.v = v
			off = newOff
		}
		if d > 0 {
			base := len(trace)
			trace = slices.Grow(trace, d)[:base+d]
			dst := trace[base : base+d]
			idx := 0
			for k := -(d - 1); k <= d-1; k += 2 {
				dst[idx] = v[off+k]
				idx++
			}
		}
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || k != d && v[off+k-1] < v[off+k+1] {
				x = int(v[off+k+1])
			} else {
				x = int(v[off+k-1]) + 1
			}
			y := x - k
			for x < n && y < m && bytes.Equal(a[x], b[y]) {
				x, y = x+1, y+1
			}
			v[off+k] = int32(x)
			if x >= n && y >= m {
				break searchBytes
			}
		}
	}
	sc.trace = trace
	// Walk the trace back, marking the lines each step deletes or adds.
	if cap(sc.marks) < n+m {
		sc.marks = make([]bool, n+m)
	} else {
		sc.marks = sc.marks[:n+m]
		clear(sc.marks)
	}
	deleted, added := sc.marks[:n], sc.marks[n:]
	editD := d
	x, y := n, m
	for ; d > 0; d-- {
		prev := trace[(d-1)*d/2 : d*(d+1)/2]
		k := x - y
		var pk, px int
		if k == -d {
			pk = k + 1
			px = int(prev[0])
		} else if k == d {
			pk = k - 1
			px = int(prev[d-1])
		} else {
			leftIdx := (k + d - 2) / 2
			if prev[leftIdx] < prev[leftIdx+1] {
				pk = k + 1
				px = int(prev[leftIdx+1])
			} else {
				pk = k - 1
				px = int(prev[leftIdx])
			}
		}
		py := px - pk
		for x > px && y > py {
			x, y = x-1, y-1
		}
		if x == px {
			added[py] = true
		} else {
			deleted[px] = true
		}
		x, y = px, py
	}
	return buildLineHunks(deleted, added, prefix, editD)
}

// lineHunksFromIDs computes exact shortest-edit line hunks for interned line
// IDs. Lines that never appear on the opposite side cannot participate in any
// common subsequence and are marked changed upfront, shrinking Myers to only
// the remaining ambiguous core.
func lineHunksFromIDs(sc *myersScratch, idA, idB []int32, seenInB []bool, prefix int) []lineHunk {
	n, m := len(idA), len(idB)
	if cap(sc.marks) < n+m {
		sc.marks = make([]bool, n+m)
	} else {
		sc.marks = sc.marks[:n+m]
		clear(sc.marks)
	}
	deleted, added := sc.marks[:n], sc.marks[n:]

	compA, origA := sc.compA[:0], sc.origA[:0]
	if cap(compA) < n {
		compA = make([]int32, 0, n)
	}
	if cap(origA) < n {
		origA = make([]int32, 0, n)
	}
	for i, id := range idA {
		if seenInB[id] {
			compA = append(compA, id)
			origA = append(origA, int32(i))
		} else {
			deleted[i] = true
		}
	}
	sc.compA, sc.origA = compA, origA

	compB, origB := sc.compB[:0], sc.origB[:0]
	if cap(compB) < m {
		compB = make([]int32, 0, m)
	}
	if cap(origB) < m {
		origB = make([]int32, 0, m)
	}
	for j, id := range idB {
		if id >= 0 {
			compB = append(compB, id)
			origB = append(origB, int32(j))
		} else {
			added[j] = true
		}
	}
	sc.compB, sc.origB = compB, origB

	dropped := (n - len(compA)) + (m - len(compB))
	p := 0
	for p < len(compA) && p < len(compB) && compA[p] == compB[p] {
		p++
	}
	s := 0
	remA, remB := len(compA)-p, len(compB)-p
	for s < remA && s < remB && compA[len(compA)-1-s] == compB[len(compB)-1-s] {
		s++
	}
	coreA := compA[p : len(compA)-s]
	coreB := compB[p : len(compB)-s]
	coreOrigA := origA[p : len(origA)-s]
	coreOrigB := origB[p : len(origB)-s]
	cn, cm := len(coreA), len(coreB)

	editD := dropped
	if cn == 0 {
		for _, idx := range coreOrigB {
			added[idx] = true
		}
		editD += cm
	} else if cm == 0 {
		for _, idx := range coreOrigA {
			deleted[idx] = true
		}
		editD += cn
	} else {
		maxD := min(cn+cm, maxEditLines)
		off := min(maxD+1, 64)
		needV := 2*off + 1
		if cap(sc.v) < needV {
			sc.v = make([]int32, needV)
		} else {
			sc.v = sc.v[:needV]
			clear(sc.v)
		}
		v := sc.v
		initD := min(maxD+1, 64)
		initTrace := initD * (initD + 1) / 2
		if cap(sc.trace) < initTrace {
			sc.trace = make([]int32, 0, initTrace)
		} else {
			sc.trace = sc.trace[:0]
		}
		trace := sc.trace
		d := 0
	searchCore:
		for ; d <= cn+cm; d++ {
			if d > maxEditLines {
				sc.trace = trace
				return []lineHunk{{OldStart: prefix, OldEnd: prefix + n, NewStart: prefix, NewEnd: prefix + m}}
			}
			if d+1 >= off {
				newOff := min(maxD+1, off*2)
				v = ensureMyersV32(v, off, newOff, d)
				sc.v = v
				off = newOff
			}
			if d > 0 {
				base := len(trace)
				trace = slices.Grow(trace, d)[:base+d]
				dst := trace[base : base+d]
				idx := 0
				for k := -(d - 1); k <= d-1; k += 2 {
					dst[idx] = v[off+k]
					idx++
				}
			}
			for k := -d; k <= d; k += 2 {
				var x int
				if k == -d || k != d && v[off+k-1] < v[off+k+1] {
					x = int(v[off+k+1])
				} else {
					x = int(v[off+k-1]) + 1
				}
				y := x - k
				for uint(x) < uint(len(coreA)) && uint(y) < uint(len(coreB)) && coreA[x] == coreB[y] {
					x, y = x+1, y+1
				}
				v[off+k] = int32(x)
				if x >= cn && y >= cm {
					break searchCore
				}
			}
		}
		sc.trace = trace
		editD += d
		x, y := cn, cm
		for ; d > 0; d-- {
			prev := trace[(d-1)*d/2 : d*(d+1)/2]
			k := x - y
			var pk, px int
			if k == -d {
				pk = k + 1
				px = int(prev[0])
			} else if k == d {
				pk = k - 1
				px = int(prev[d-1])
			} else {
				leftIdx := (k + d - 2) / 2
				if prev[leftIdx] < prev[leftIdx+1] {
					pk = k + 1
					px = int(prev[leftIdx+1])
				} else {
					pk = k - 1
					px = int(prev[leftIdx])
				}
			}
			py := px - pk
			for x > px && y > py {
				x, y = x-1, y-1
			}
			if x == px {
				added[coreOrigB[py]] = true
			} else {
				deleted[coreOrigA[px]] = true
			}
			x, y = px, py
		}
	}
	return buildLineHunks(deleted, added, prefix, editD)
}

func buildLineHunks(deleted, added []bool, prefix, editD int) []lineHunk {
	n, m := len(deleted), len(added)
	hunks := make([]lineHunk, 0, min(max(editD/2, 4), 256))
	i, j := 0, 0
	for i < n || j < m {
		if i < n && j < m && !deleted[i] && !added[j] {
			i, j = i+1, j+1
			continue
		}
		h := lineHunk{OldStart: prefix + i, NewStart: prefix + j}
		for i < n && deleted[i] {
			i++
		}
		for j < m && added[j] {
			j++
		}
		h.OldEnd, h.NewEnd = prefix+i, prefix+j
		hunks = append(hunks, h)
	}
	return hunks
}
