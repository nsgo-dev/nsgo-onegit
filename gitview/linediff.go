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
	hashes  []uint64
	table   []int32
	linesA  [][]byte
	linesB  [][]byte
	norm    [][]byte
	normBuf []byte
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

// internDiffLines assigns exact int32 equivalence IDs to lines in a and b
// using stdlib hash/maphash and collision-verified bytes.Equal lookups.
// Because Myers diff only ever compares a[x] against b[y], lines in b that do
// not appear in a receive -1 and never match any idA[x] >= 0.
func internDiffLines(sc *myersScratch, a, b [][]byte) (idA, idB []int32) {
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

	for j, line := range b {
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
	}
	return idA, idB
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
	// Trim any remaining equal boundary lines (e.g., when a single line had no leading '\n').
	leadEq := 0
	for leadEq < len(midA) && leadEq < len(midB) && bytes.Equal(midA[leadEq], midB[leadEq]) {
		leadEq++
	}
	tailEq := 0
	for tailEq < len(midA)-leadEq && tailEq < len(midB)-leadEq &&
		bytes.Equal(midA[len(midA)-1-tailEq], midB[len(midB)-1-tailEq]) {
		tailEq++
	}
	workA := midA[leadEq : len(midA)-tailEq]
	workB := midB[leadEq : len(midB)-tailEq]
	if len(workA) == 0 || len(workB) == 0 {
		return before
	}
	// Strip whitespace into a single pooled buffer without per-token append calls.
	midBytes := 0
	for _, l := range workA {
		midBytes += len(l)
	}
	for _, l := range workB {
		midBytes += len(l)
	}
	totalNorm := len(workA) + len(workB)
	if cap(sc.norm) < totalNorm {
		sc.norm = make([][]byte, totalNorm)
	} else {
		sc.norm = sc.norm[:totalNorm]
	}
	normA, normB := sc.norm[:len(workA)], sc.norm[len(workA):]
	if cap(sc.normBuf) < midBytes {
		sc.normBuf = make([]byte, midBytes)
	} else {
		sc.normBuf = sc.normBuf[:midBytes]
	}
	normBuf := sc.normBuf
	offNorm := 0
	for i, l := range workA {
		w := stripWhitespaceInto(normBuf[offNorm:], l)
		normA[i] = normBuf[offNorm : offNorm+w]
		offNorm += w
	}
	for i, l := range workB {
		w := stripWhitespaceInto(normBuf[offNorm:], l)
		normB[i] = normBuf[offNorm : offNorm+w]
		offNorm += w
	}
	atA, atB := 0, 0
	changed := false
	for _, h := range lineHunksWithScratch(sc, normA, normB) {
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
	if n >= 16 && m >= 16 {
		idA, idB := internDiffLines(sc, a, b)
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
				for uint(x) < uint(len(idA)) && uint(y) < uint(len(idB)) && idA[x] == idB[y] {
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
	if n >= 16 && m >= 16 {
		idA, idB := internDiffLines(sc, a, b)
	searchID:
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
				for uint(x) < uint(len(idA)) && uint(y) < uint(len(idB)) && idA[x] == idB[y] {
					x, y = x+1, y+1
				}
				v[off+k] = int32(x)
				if x >= n && y >= m {
					break searchID
				}
			}
		}
	} else {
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
	hunks := make([]lineHunk, 0, min(max(d/2, 4), 128))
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
