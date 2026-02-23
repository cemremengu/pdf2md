package pdf2md

import (
	"bytes"
	"encoding/hex"
	"strconv"
	"unicode/utf16"
)

func parseCMap(b []byte) map[int][]rune {
	toks := cmapTokens(b)
	out := map[int][]rune{}

	for i := 0; i < len(toks); i++ {
		switch toks[i] {
		case "beginbfchar":
			parseCMapBFChar(out, toks, i)
		case "beginbfrange":
			parseCMapBFRange(out, toks, i)
		}
	}

	return out
}

func parseCMapBFChar(out map[int][]rune, toks []string, i int) {
	if i == 0 {
		return
	}
	n, err := strconv.Atoi(toks[i-1])
	if err != nil || n <= 0 {
		return
	}
	for j := 0; j < n && i+2 < len(toks); j++ {
		src := toks[i+1+j*2]
		dst := toks[i+2+j*2]
		code, ok := parseHexCode(src)
		if !ok {
			continue
		}
		runes, ok := parseHexUnicode(dst)
		if !ok {
			continue
		}
		if code >= 0 && code <= 0xFF {
			out[code] = runes
		}
	}
}

func parseCMapBFRange(out map[int][]rune, toks []string, i int) {
	if i == 0 {
		return
	}
	n, err := strconv.Atoi(toks[i-1])
	if err != nil || n <= 0 {
		return
	}
	k := i + 1
	for j := 0; j < n && k < len(toks); j++ {
		if k+2 >= len(toks) {
			break
		}
		startCode, ok1 := parseHexCode(toks[k])
		endCode, ok2 := parseHexCode(toks[k+1])
		if !ok1 || !ok2 {
			break
		}
		dstTok := toks[k+2]
		k += 3

		if dstTok == "[" {
			parseCMapBFRangeArray(out, toks, &k, startCode)
			continue
		}

		base, ok := parseHexUnicode(dstTok)
		if !ok || len(base) == 0 {
			continue
		}
		r0 := base[0]
		for c := startCode; c <= endCode; c++ {
			if c < 0 || c > 0xFF {
				continue
			}
			out[c] = []rune{r0 + rune(c-startCode)}
		}
	}
}

func parseCMapBFRangeArray(out map[int][]rune, toks []string, k *int, startCode int) {
	cur := startCode
	for *k < len(toks) && toks[*k] != "]" {
		r, ok := parseHexUnicode(toks[*k])
		if ok && cur >= 0 && cur <= 0xFF {
			out[cur] = r
		}
		cur++
		*k += 1
	}
	if *k < len(toks) && toks[*k] == "]" {
		*k += 1
	}
}

func cmapTokens(b []byte) []string {
	var toks []string
	i := 0
	for i < len(b) {
		ch := b[i]
		if ch == '%' {
			for i < len(b) && b[i] != '\n' && b[i] != '\r' {
				i++
			}
			continue
		}
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == '\f' || ch == 0 {
			i++
			continue
		}
		if ch == '<' {
			// hex string token
			j := bytes.IndexByte(b[i:], '>')
			if j < 0 {
				break
			}
			j = i + j
			toks = append(toks, string(b[i:j+1]))
			i = j + 1
			continue
		}
		if ch == '[' || ch == ']' {
			toks = append(toks, string(ch))
			i++
			continue
		}
		// word
		start := i
		for i < len(b) {
			c := b[i]
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == 0 || c == '<' || c == '[' || c == ']' || c == '%' {
				break
			}
			i++
		}
		if start < i {
			toks = append(toks, string(b[start:i]))
		}
	}
	return toks
}

func parseHexCode(tok string) (int, bool) {
	if len(tok) < 3 || tok[0] != '<' || tok[len(tok)-1] != '>' {
		return 0, false
	}
	h := tok[1 : len(tok)-1]
	if len(h)%2 == 1 {
		h += "0"
	}
	b, err := hex.DecodeString(h)
	if err != nil || len(b) == 0 {
		return 0, false
	}
	code := 0
	for _, by := range b {
		code = (code << 8) | int(by)
	}
	return code, true
}

func parseHexUnicode(tok string) ([]rune, bool) {
	if len(tok) < 3 || tok[0] != '<' || tok[len(tok)-1] != '>' {
		return nil, false
	}
	h := tok[1 : len(tok)-1]
	if len(h)%2 == 1 {
		h += "0"
	}
	b, err := hex.DecodeString(h)
	if err != nil || len(b) == 0 {
		return nil, false
	}
	return decodeUTF16BE(b), true
}

func decodeUTF16BE(b []byte) []rune {
	if len(b)%2 == 1 {
		b = b[:len(b)-1]
	}
	u16 := make([]uint16, 0, len(b)/2)
	for i := 0; i < len(b); i += 2 {
		u16 = append(u16, uint16(b[i])<<8|uint16(b[i+1]))
	}
	// Handle surrogate pairs.
	var out []rune
	for i := 0; i < len(u16); i++ {
		r := rune(u16[i])
		if utf16.IsSurrogate(r) && i+1 < len(u16) {
			r2 := rune(u16[i+1])
			out = append(out, utf16.DecodeRune(r, r2))
			i++
			continue
		}
		out = append(out, r)
	}
	return out
}
