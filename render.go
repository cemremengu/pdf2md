package pdf2md

import (
	"bytes"
	"math"
	"sort"
)

type glyph struct {
	x, y float64
	adv  float64
	h    float64 // approximate font height in user units
	r    rune
	seq  int
}

type line struct {
	y      float64
	h      float64
	startX float64
	glyphs []glyph
}

func renderPage(out *bytes.Buffer, glyphs []glyph) {
	if len(glyphs) == 0 {
		return
	}

	sort.SliceStable(glyphs, func(i, j int) bool {
		if glyphs[i].y != glyphs[j].y {
			return glyphs[i].y > glyphs[j].y
		}
		if glyphs[i].x != glyphs[j].x {
			return glyphs[i].x < glyphs[j].x
		}
		return glyphs[i].seq < glyphs[j].seq
	})

	lines := groupLines(glyphs)
	if len(lines) == 0 {
		return
	}

	xSplit, colLeftX, colRightX, hasCols := computeColumnSplitX(lines)

	for i := 0; i < len(lines); i++ {
		if i > 0 {
			dy := lines[i-1].y - lines[i].y
			blank := blankLinesForGap(dy, lines[i-1].h, lines[i].h)
			for j := 0; j < blank+1; j++ {
				out.WriteString("\n")
			}
		}

		renderLine(out, lines[i].glyphs, lines[i].h, lines[i].startX, xSplit, colLeftX, colRightX, hasCols)
	}
}

func groupLines(glyphs []glyph) []line {
	// Group by Y with tolerance, then sort within each line by X.
	const yTol = 0.7
	var lines []line
	cur := line{y: glyphs[0].y}
	for _, g := range glyphs {
		if math.Abs(g.y-cur.y) > yTol {
			sort.SliceStable(cur.glyphs, func(i, j int) bool {
				if cur.glyphs[i].x != cur.glyphs[j].x {
					return cur.glyphs[i].x < cur.glyphs[j].x
				}
				return cur.glyphs[i].seq < cur.glyphs[j].seq
			})
			cur.h = estimateLineHeight(cur.glyphs)
			cur.startX = minNonSpaceX(cur.glyphs)
			lines = append(lines, cur)
			cur = line{y: g.y}
		}
		cur.glyphs = append(cur.glyphs, g)
	}
	if len(cur.glyphs) > 0 {
		sort.SliceStable(cur.glyphs, func(i, j int) bool {
			if cur.glyphs[i].x != cur.glyphs[j].x {
				return cur.glyphs[i].x < cur.glyphs[j].x
			}
			return cur.glyphs[i].seq < cur.glyphs[j].seq
		})
		cur.h = estimateLineHeight(cur.glyphs)
		cur.startX = minNonSpaceX(cur.glyphs)
		lines = append(lines, cur)
	}
	return lines
}

func blankLinesForGap(dy, hPrev, hCur float64) int {
	// 0 => regular newline already written by caller
	// 1 => add one blank line (two \n)
	// 2 => add two blank lines (three \n)
	h := math.Max(1, math.Min(hPrev, hCur))
	nd := dy / h
	if nd > 3.6 {
		return 2
	}
	if nd > 1.75 {
		return 1
	}
	return 0
}

func renderLine(out *bytes.Buffer, glyphs []glyph, h float64, startX float64, xSplit float64, colLeftX float64, colRightX float64, hasCols bool) {
	if len(glyphs) == 0 {
		return
	}

	spaceUnit := estimateSpaceUnit(glyphs)
	if spaceUnit <= 0 {
		spaceUnit = 4
	}
	if h <= 0 {
		h = spaceUnit * 2
	}
	// Smaller fonts tend to require denser spacing to match the expected output.
	scale := h / 18.0
	if scale < 0.5 {
		scale = 0.5
	}
	if scale > 1.0 {
		scale = 1.0
	}
	spaceUnit *= scale

	segments := [][]glyph{glyphs}
	if hasCols && h > 0 && h <= 14 {
		// Only split if the line seems to be part of a column flow (starts near a column margin).
		if math.Abs(startX-colLeftX) <= 35 || math.Abs(startX-colRightX) <= 35 {
			if segs, ok := splitByXSplit(glyphs, xSplit); ok {
				segments = segs
			}
		}
	}
	for si, seg := range segments {
		if si > 0 {
			out.WriteString("\n")
		}
		renderSegment(out, seg, spaceUnit)
	}
}

func estimateSpaceUnit(glyphs []glyph) float64 {
	// Prefer explicit space glyph advances.
	var sum float64
	var n int
	for _, g := range glyphs {
		if g.r == ' ' && g.adv > 0 {
			sum += g.adv
			n++
		}
	}
	if n > 0 {
		return sum / float64(n)
	}
	// Fallback: median of advances.
	var advs []float64
	for _, g := range glyphs {
		if g.adv > 0 && g.adv < 40 {
			advs = append(advs, g.adv)
		}
	}
	if len(advs) == 0 {
		return 0
	}
	sort.Float64s(advs)
	return advs[len(advs)/2]
}

func estimateLineHeight(glyphs []glyph) float64 {
	var hs []float64
	for _, g := range glyphs {
		if g.h > 0 && g.h < 120 {
			hs = append(hs, g.h)
		}
	}
	if len(hs) == 0 {
		return 0
	}
	sort.Float64s(hs)
	return hs[len(hs)/2]
}

func computeColumnSplitX(lines []line) (float64, float64, float64, bool) {
	// Build an X histogram for "body-ish" glyphs to locate the gutter (low density region).
	const (
		binW      = 5.0
		maxX      = 600.0
		minNeeded = 2000
	)
	bins := make([]int, int(maxX/binW)+1)
	total := 0
	for _, ln := range lines {
		if ln.h <= 0 || ln.h > 14 {
			continue
		}
		for _, g := range ln.glyphs {
			if g.r == ' ' {
				continue
			}
			if g.x < 0 || g.x > maxX {
				continue
			}
			idx := int(g.x / binW)
			if idx >= 0 && idx < len(bins) {
				bins[idx]++
				total++
			}
		}
	}
	if total < minNeeded {
		return 0, 0, 0, false
	}
	mid := len(bins) / 2
	leftPeak, rightPeak := 0, 0
	leftAt, rightAt := 0, mid
	for i := 0; i < mid; i++ {
		if bins[i] > leftPeak {
			leftPeak = bins[i]
			leftAt = i
		}
	}
	for i := mid; i < len(bins); i++ {
		if bins[i] > rightPeak {
			rightPeak = bins[i]
			rightAt = i
		}
	}
	if leftPeak == 0 || rightPeak == 0 || rightAt-leftAt < 10 {
		return 0, 0, 0, false
	}
	minCount := int(^uint(0) >> 1)
	minAt := (leftAt + rightAt) / 2
	for i := leftAt + 1; i < rightAt; i++ {
		if bins[i] < minCount {
			minCount = bins[i]
			minAt = i
		}
	}
	// Require a valley.
	if minCount > int(0.25*float64(min(leftPeak, rightPeak))) {
		return 0, 0, 0, false
	}
	leftX := (float64(leftAt) + 0.5) * binW
	rightX := (float64(rightAt) + 0.5) * binW
	splitX := (float64(minAt) + 0.5) * binW
	return splitX, leftX, rightX, true
}

func splitByXSplit(glyphs []glyph, xSplit float64) ([][]glyph, bool) {
	if xSplit <= 0 {
		return nil, false
	}
	var left, right []glyph
	for _, g := range glyphs {
		if g.x < xSplit {
			left = append(left, g)
		} else {
			right = append(right, g)
		}
	}
	if nonSpaceCountRunes(left) < 3 || nonSpaceCountRunes(right) < 3 {
		return nil, false
	}
	return [][]glyph{left, right}, true
}

func nonSpaceCountRunes(glyphs []glyph) int {
	n := 0
	for _, g := range glyphs {
		if g.r != ' ' {
			n++
		}
	}
	return n
}

func minNonSpaceX(glyphs []glyph) float64 {
	min := 0.0
	for _, g := range glyphs {
		if g.r == ' ' {
			continue
		}
		if min == 0 || g.x < min {
			min = g.x
		}
	}
	return min
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func renderSegment(out *bytes.Buffer, glyphs []glyph, spaceUnit float64) {
	if len(glyphs) == 0 {
		return
	}
	var lineBuf bytes.Buffer
	writeRune(&lineBuf, glyphs[0].r)
	prev := glyphs[0]
	for i := 1; i < len(glyphs); i++ {
		g := glyphs[i]
		dx := g.x - prev.x
		extra := dx - prev.adv
		if extra < 0 {
			extra = 0
		}
		spaces := int(math.Round(extra / spaceUnit))
		if spaces < 0 {
			spaces = 0
		}
		if spaces > 4 {
			spaces = 4
		}
		for s := 0; s < spaces; s++ {
			lineBuf.WriteByte(' ')
		}
		writeRune(&lineBuf, g.r)
		prev = g
	}
	trimTrailingSpaces(&lineBuf)
	out.Write(lineBuf.Bytes())
}

func trimTrailingSpaces(buf *bytes.Buffer) {
	b := buf.Bytes()
	i := len(b)
	for i > 0 && b[i-1] == ' ' {
		i--
	}
	if i != len(b) {
		buf.Truncate(i)
	}
}

func writeRune(buf *bytes.Buffer, r rune) {
	buf.Write(encodeWin1252Rune(r))
}
