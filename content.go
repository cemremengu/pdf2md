package pdf2md

import (
	"errors"
	"math"
	"strconv"

	"github.com/cemremengu/pdf2md/internal/pdf"
)

type matrix struct {
	a, b, c, d, e, f float64
}

func identityMatrix() matrix { return matrix{a: 1, d: 1} }

func mul(m1, m2 matrix) matrix {
	return matrix{
		// PDF affine matrix multiplication (a b c d e f):
		// [a c e]   [a c e]
		// [b d f] * [b d f]
		// [0 0 1]   [0 0 1]
		a: m1.a*m2.a + m1.c*m2.b,
		b: m1.b*m2.a + m1.d*m2.b,
		c: m1.a*m2.c + m1.c*m2.d,
		d: m1.b*m2.c + m1.d*m2.d,
		e: m1.a*m2.e + m1.c*m2.f + m1.e,
		f: m1.b*m2.e + m1.d*m2.f + m1.f,
	}
}

func translate(tx, ty float64) matrix { return matrix{a: 1, d: 1, e: tx, f: ty} }

type graphicsState struct {
	ctm matrix
}

type textState struct {
	inTextObject bool

	font     *pdfFont
	fontSize float64

	charSpacing        float64
	wordSpacing        float64
	horizontalScaling  float64 // percent
	leading            float64
	textMatrix         matrix
	textLineMatrix     matrix
	lastTextRenderInit bool
}

type contentState struct {
	fontDict pdf.Dict
	xobjDict pdf.Dict

	extractor *extractor

	gsStack []graphicsState
	gs      graphicsState

	ts textState

	seq int
}

func newContentState(fonts pdf.Dict, xobjs pdf.Dict, ex *extractor) *contentState {
	cs := &contentState{
		fontDict:  fonts,
		xobjDict:  xobjs,
		extractor: ex,
		gs:        graphicsState{ctm: identityMatrix()},
	}
	cs.ts.horizontalScaling = 100
	cs.ts.textMatrix = identityMatrix()
	cs.ts.textLineMatrix = identityMatrix()
	return cs
}

func (cs *contentState) parseStream(glyphs *[]glyph, b []byte) error {
	t := newContentTokenizer(b)
	var operands []token

	for {
		tok, ok := t.next()
		if !ok {
			return nil
		}
		if tok.kind != tokOperator {
			operands = append(operands, tok)
			continue
		}

		if h := contentOpHandlers[tok.s]; h != nil {
			if err := h(cs, glyphs, operands); err != nil {
				return err
			}
		}

		operands = operands[:0]
	}
}

type contentOpHandler func(cs *contentState, glyphs *[]glyph, operands []token) error

var contentOpHandlers = map[string]contentOpHandler{
	"q":  opq,
	"Q":  opQ,
	"cm": opcm,
	"BT": opBT,
	"ET": opET,

	"Tf": opTf,
	"Tc": opTc,
	"Tw": opTw,
	"Tz": opTz,
	"TL": opTL,

	"Td": opTd,
	"TD": opTD,
	"T*": opTStar,
	"Tm": opTm,

	"Tj": opTj,
	"TJ": opTJ,
	"'":  opQuote,
	"\"": opDoubleQuote,

	"Do": opDo,
}

func opq(cs *contentState, _ *[]glyph, _ []token) error {
	cs.gsStack = append(cs.gsStack, cs.gs)
	return nil
}

func opQ(cs *contentState, _ *[]glyph, _ []token) error {
	if n := len(cs.gsStack); n > 0 {
		cs.gs = cs.gsStack[n-1]
		cs.gsStack = cs.gsStack[:n-1]
	}
	return nil
}

func opcm(cs *contentState, _ *[]glyph, operands []token) error {
	if len(operands) < 6 {
		return nil
	}
	m, err := matrixFromNumbers(operands[len(operands)-6:])
	if err != nil {
		return nil
	}
	cs.gs.ctm = mul(m, cs.gs.ctm)
	return nil
}

func opBT(cs *contentState, _ *[]glyph, _ []token) error {
	cs.ts.inTextObject = true
	cs.ts.textMatrix = identityMatrix()
	cs.ts.textLineMatrix = identityMatrix()
	cs.ts.lastTextRenderInit = false
	return nil
}

func opET(cs *contentState, _ *[]glyph, _ []token) error {
	cs.ts.inTextObject = false
	cs.ts.lastTextRenderInit = false
	return nil
}

func opTf(cs *contentState, _ *[]glyph, operands []token) error {
	if len(operands) < 2 {
		return nil
	}
	name := operands[len(operands)-2]
	size := operands[len(operands)-1]
	if name.kind == tokName {
		if ref, ok := cs.fontDict[name.s].(pdf.Ref); ok {
			if f, err := cs.extractor.loadFont(ref); err == nil {
				cs.ts.font = f
			}
		}
	}
	if size.kind == tokNumber {
		cs.ts.fontSize = size.f
	}
	return nil
}

func opTc(cs *contentState, _ *[]glyph, operands []token) error {
	if len(operands) >= 1 && operands[len(operands)-1].kind == tokNumber {
		cs.ts.charSpacing = operands[len(operands)-1].f
	}
	return nil
}

func opTw(cs *contentState, _ *[]glyph, operands []token) error {
	if len(operands) >= 1 && operands[len(operands)-1].kind == tokNumber {
		cs.ts.wordSpacing = operands[len(operands)-1].f
	}
	return nil
}

func opTz(cs *contentState, _ *[]glyph, operands []token) error {
	if len(operands) >= 1 && operands[len(operands)-1].kind == tokNumber {
		cs.ts.horizontalScaling = operands[len(operands)-1].f
	}
	return nil
}

func opTL(cs *contentState, _ *[]glyph, operands []token) error {
	if len(operands) >= 1 && operands[len(operands)-1].kind == tokNumber {
		cs.ts.leading = operands[len(operands)-1].f
	}
	return nil
}

func opTd(cs *contentState, _ *[]glyph, operands []token) error {
	if len(operands) < 2 {
		return nil
	}
	tx, ty, ok := twoNumbers(operands[len(operands)-2:])
	if ok {
		cs.textMove(tx, ty)
	}
	return nil
}

func opTD(cs *contentState, _ *[]glyph, operands []token) error {
	if len(operands) < 2 {
		return nil
	}
	tx, ty, ok := twoNumbers(operands[len(operands)-2:])
	if ok {
		cs.ts.leading = -ty
		cs.textMove(tx, ty)
	}
	return nil
}

func opTStar(cs *contentState, _ *[]glyph, _ []token) error {
	cs.textMove(0, -cs.ts.leading)
	return nil
}

func opTm(cs *contentState, _ *[]glyph, operands []token) error {
	if len(operands) < 6 {
		return nil
	}
	m, err := matrixFromNumbers(operands[len(operands)-6:])
	if err != nil {
		return nil
	}
	cs.ts.textMatrix = m
	cs.ts.textLineMatrix = m
	return nil
}

func opTj(cs *contentState, glyphs *[]glyph, operands []token) error {
	if len(operands) < 1 || !cs.ts.inTextObject {
		return nil
	}
	arg := operands[len(operands)-1]
	if arg.kind != tokString {
		return nil
	}
	return cs.collectString(glyphs, arg.b)
}

func opTJ(cs *contentState, glyphs *[]glyph, operands []token) error {
	if len(operands) < 1 || !cs.ts.inTextObject {
		return nil
	}
	arg := operands[len(operands)-1]
	if arg.kind != tokArray {
		return nil
	}
	for _, it := range arg.arr {
		switch it.kind {
		case tokString:
			if err := cs.collectString(glyphs, it.b); err != nil {
				return err
			}
		case tokNumber:
			// adjustment: translate by -tj/1000 * fontSize * (hscale/100)
			adj := -it.f / 1000.0 * cs.ts.fontSize * (cs.ts.horizontalScaling / 100.0)
			cs.ts.textMatrix = mul(cs.ts.textMatrix, translate(adj, 0))
		case tokName, tokArray, tokOperator:
			// ignore
		}
	}
	return nil
}

func opQuote(cs *contentState, glyphs *[]glyph, operands []token) error {
	// move to next line and show text
	cs.textMove(0, -cs.ts.leading)
	if len(operands) >= 1 && operands[len(operands)-1].kind == tokString {
		return cs.collectString(glyphs, operands[len(operands)-1].b)
	}
	return nil
}

func opDoubleQuote(cs *contentState, glyphs *[]glyph, operands []token) error {
	// aw ac string
	if len(operands) < 3 {
		return nil
	}
	aw := operands[len(operands)-3]
	ac := operands[len(operands)-2]
	str := operands[len(operands)-1]
	if aw.kind == tokNumber {
		cs.ts.wordSpacing = aw.f
	}
	if ac.kind == tokNumber {
		cs.ts.charSpacing = ac.f
	}
	cs.textMove(0, -cs.ts.leading)
	if str.kind == tokString {
		return cs.collectString(glyphs, str.b)
	}
	return nil
}

func opDo(_ *contentState, _ *[]glyph, _ []token) error {
	// ignore XObjects for now
	return nil
}

func (cs *contentState) textMove(tx, ty float64) {
	// Tlm = Tlm * translate(tx, ty); Tm = Tlm
	cs.ts.textLineMatrix = mul(cs.ts.textLineMatrix, translate(tx, ty))
	cs.ts.textMatrix = cs.ts.textLineMatrix
}

func (cs *contentState) currentXY() (x, y float64) {
	// We approximate the render origin by applying the current text matrix to the CTM.
	m := mul(cs.ts.textMatrix, cs.gs.ctm)
	return m.e, m.f
}

func (cs *contentState) collectString(glyphs *[]glyph, s []byte) error {
	if cs.ts.font == nil {
		return nil
	}
	for _, code := range s {
		x, y := cs.currentXY()

		combined := mul(cs.ts.textMatrix, cs.gs.ctm)
		xScale := math.Hypot(combined.a, combined.b)
		yScale := math.Hypot(combined.c, combined.d)

		w := fontWidth(cs.ts.font, code)
		space := code == 0x20
		tx := (w/1000.0)*cs.ts.fontSize + cs.ts.charSpacing
		if space {
			tx += cs.ts.wordSpacing
		}
		tx *= cs.ts.horizontalScaling / 100.0

		runes := decodeCodeRunes(cs.ts.font, code)
		if len(runes) == 0 {
			runes = []rune{'?'}
		}
		advUser := math.Abs(tx) * xScale
		hUser := math.Abs(cs.ts.fontSize) * yScale
		for ri, r := range runes {
			g := glyph{x: x, y: y, r: r, seq: cs.seq}
			if ri == 0 {
				g.adv = advUser
				g.h = hUser
			}
			*glyphs = append(*glyphs, g)
			cs.seq++
		}

		cs.ts.textMatrix = mul(cs.ts.textMatrix, translate(tx, 0))
	}
	return nil
}

func decodeCodeRunes(f *pdfFont, code byte) []rune {
	if f != nil {
		if r, ok := f.toUnicode[int(code)]; ok && len(r) > 0 {
			return r
		}
	}
	return []rune{decodeWin1252Byte(code)}
}

func decodeWin1252Byte(b byte) rune {
	if b <= 0x7F {
		return rune(b)
	}
	switch b {
	case 0x80:
		return 0x20AC
	case 0x82:
		return 0x201A
	case 0x83:
		return 0x0192
	case 0x84:
		return 0x201E
	case 0x85:
		return 0x2026
	case 0x86:
		return 0x2020
	case 0x87:
		return 0x2021
	case 0x88:
		return 0x02C6
	case 0x89:
		return 0x2030
	case 0x8A:
		return 0x0160
	case 0x8B:
		return 0x2039
	case 0x8C:
		return 0x0152
	case 0x8E:
		return 0x017D
	case 0x91:
		return 0x2018
	case 0x92:
		return 0x2019
	case 0x93:
		return 0x201C
	case 0x94:
		return 0x201D
	case 0x95:
		return 0x2022
	case 0x96:
		return 0x2013
	case 0x97:
		return 0x2014
	case 0x98:
		return 0x02DC
	case 0x99:
		return 0x2122
	case 0x9A:
		return 0x0161
	case 0x9B:
		return 0x203A
	case 0x9C:
		return 0x0153
	case 0x9E:
		return 0x017E
	case 0x9F:
		return 0x0178
	default:
		return rune(b)
	}
}

func matrixFromNumbers(nums []token) (matrix, error) {
	if len(nums) != 6 {
		return matrix{}, errors.New("need 6 numbers")
	}
	var v [6]float64
	for i := 0; i < 6; i++ {
		if nums[i].kind != tokNumber {
			return matrix{}, errors.New("not number")
		}
		v[i] = nums[i].f
	}
	return matrix{a: v[0], b: v[1], c: v[2], d: v[3], e: v[4], f: v[5]}, nil
}

func twoNumbers(nums []token) (float64, float64, bool) {
	if len(nums) != 2 {
		return 0, 0, false
	}
	if nums[0].kind != tokNumber || nums[1].kind != tokNumber {
		return 0, 0, false
	}
	return nums[0].f, nums[1].f, true
}

// --- Tokenizer ---

type tokKind int

const (
	tokNumber tokKind = iota
	tokName
	tokString
	tokArray
	tokOperator
)

type token struct {
	kind tokKind
	s    string
	f    float64
	b    []byte
	arr  []token
}

type contentTokenizer struct {
	b []byte
	i int
}

func newContentTokenizer(b []byte) *contentTokenizer { return &contentTokenizer{b: b} }

func (t *contentTokenizer) skipWS() {
	for t.i < len(t.b) {
		ch := t.b[t.i]
		if ch == '%' {
			for t.i < len(t.b) && t.b[t.i] != '\n' && t.b[t.i] != '\r' {
				t.i++
			}
			continue
		}
		if ch == 0 || ch == 9 || ch == 10 || ch == 12 || ch == 13 || ch == 32 {
			t.i++
			continue
		}
		break
	}
}

func (t *contentTokenizer) next() (token, bool) {
	t.skipWS()
	if t.i >= len(t.b) {
		return token{}, false
	}
	ch := t.b[t.i]

	switch ch {
	case '/':
		t.i++
		start := t.i
		for t.i < len(t.b) && !isDelimByte(t.b[t.i]) {
			t.i++
		}
		return token{kind: tokName, s: string(t.b[start:t.i])}, true
	case '(':
		s, ok := t.readLiteralString()
		if !ok {
			return token{}, false
		}
		return token{kind: tokString, b: s}, true
	case '[':
		arr, ok := t.readArray()
		if !ok {
			return token{}, false
		}
		return token{kind: tokArray, arr: arr}, true
	default:
		// number or operator
		start := t.i
		for t.i < len(t.b) && !isDelimByte(t.b[t.i]) {
			t.i++
		}
		word := t.b[start:t.i]
		if len(word) == 0 {
			return token{}, false
		}
		if isLikelyNumber(word) {
			f, err := strconv.ParseFloat(string(word), 64)
			if err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				return token{kind: tokNumber, f: f}, true
			}
		}
		return token{kind: tokOperator, s: string(word)}, true
	}
}

func isLikelyNumber(b []byte) bool {
	for i, ch := range b {
		if (ch >= '0' && ch <= '9') || ch == '.' || ch == '-' || ch == '+' {
			continue
		}
		if (ch == 'e' || ch == 'E') && i > 0 {
			continue
		}
		return false
	}
	return true
}

func isDelimByte(ch byte) bool {
	switch ch {
	case 0, 9, 10, 12, 13, 32, '[', ']', '(', ')', '<', '>', '{', '}', '/', '%':
		return true
	default:
		return false
	}
}

func (t *contentTokenizer) readLiteralString() ([]byte, bool) {
	if t.b[t.i] != '(' {
		return nil, false
	}
	t.i++
	depth := 1
	var out []byte
	for t.i < len(t.b) {
		ch := t.b[t.i]
		t.i++
		switch ch {
		case '\\':
			if t.i >= len(t.b) {
				return nil, false
			}
			esc := t.b[t.i]
			t.i++
			switch esc {
			case 'n':
				out = append(out, '\n')
			case 'r':
				out = append(out, '\r')
			case 't':
				out = append(out, '\t')
			case 'b':
				out = append(out, '\b')
			case 'f':
				out = append(out, '\f')
			case '\\', '(', ')':
				out = append(out, esc)
			default:
				if esc >= '0' && esc <= '7' {
					val := int(esc - '0')
					for j := 0; j < 2 && t.i < len(t.b); j++ {
						p := t.b[t.i]
						if p < '0' || p > '7' {
							break
						}
						t.i++
						val = (val << 3) | int(p-'0')
					}
					out = append(out, byte(val&0xFF))
				} else {
					out = append(out, esc)
				}
			}
		case '(':
			depth++
			out = append(out, ch)
		case ')':
			depth--
			if depth == 0 {
				return out, true
			}
			out = append(out, ch)
		default:
			out = append(out, ch)
		}
	}
	return nil, false
}

func (t *contentTokenizer) readArray() ([]token, bool) {
	if t.b[t.i] != '[' {
		return nil, false
	}
	t.i++
	var arr []token
	for {
		t.skipWS()
		if t.i >= len(t.b) {
			return nil, false
		}
		if t.b[t.i] == ']' {
			t.i++
			return arr, true
		}
		it, ok := t.next()
		if !ok {
			return nil, false
		}
		arr = append(arr, it)
	}
}
