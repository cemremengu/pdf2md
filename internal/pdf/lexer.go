package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"unicode"
)

type lexer struct {
	b []byte
	i int
}

func newLexer(b []byte, i int) *lexer {
	return &lexer{b: b, i: i}
}

func (l *lexer) eof() bool { return l.i >= len(l.b) }

func (l *lexer) peek() byte {
	if l.eof() {
		return 0
	}
	return l.b[l.i]
}

func (l *lexer) next() byte {
	if l.eof() {
		return 0
	}
	ch := l.b[l.i]
	l.i++
	return ch
}

func isWhite(ch byte) bool {
	switch ch {
	case 0x00, 0x09, 0x0A, 0x0C, 0x0D, 0x20:
		return true
	default:
		return false
	}
}

func (l *lexer) skipWS() {
	for !l.eof() {
		ch := l.peek()
		if isWhite(ch) {
			l.i++
			continue
		}
		if ch == '%' { // comment
			for !l.eof() {
				c := l.next()
				if c == '\n' || c == '\r' {
					break
				}
			}
			continue
		}
		break
	}
}

func isDelim(ch byte) bool {
	switch ch {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	default:
		return isWhite(ch)
	}
}

func (l *lexer) readWord() []byte {
	l.skipWS()
	start := l.i
	for !l.eof() && !isDelim(l.peek()) {
		l.i++
	}
	return l.b[start:l.i]
}

func (l *lexer) readName() (Name, error) {
	// assumes leading '/'
	if l.next() != '/' {
		return "", errors.New("pdf: expected name")
	}
	start := l.i
	for !l.eof() && !isDelim(l.peek()) {
		l.i++
	}
	return Name(l.b[start:l.i]), nil
}

func (l *lexer) readNumber() (Object, error) {
	w := l.readWord()
	if len(w) == 0 {
		return nil, errors.New("pdf: expected number")
	}
	// int or real
	if bytes.IndexByte(w, '.') >= 0 || bytes.IndexByte(w, 'e') >= 0 || bytes.IndexByte(w, 'E') >= 0 {
		f, err := strconv.ParseFloat(string(w), 64)
		if err != nil {
			return nil, fmt.Errorf("pdf: invalid real %q: %w", w, err)
		}
		return f, nil
	}
	i, err := strconv.ParseInt(string(w), 10, 64)
	if err != nil {
		return nil, fmt.Errorf("pdf: invalid int %q: %w", w, err)
	}
	return i, nil
}

func (l *lexer) readHexString() (String, error) {
	// assumes leading '<' and not '<<'
	if l.next() != '<' {
		return nil, errors.New("pdf: expected hex string")
	}
	var hex []byte
	for !l.eof() {
		ch := l.next()
		if ch == '>' {
			break
		}
		if isWhite(ch) {
			continue
		}
		hex = append(hex, ch)
	}
	// odd length => pad with 0
	if len(hex)%2 == 1 {
		hex = append(hex, '0')
	}
	out := make([]byte, len(hex)/2)
	for i := 0; i < len(out); i++ {
		n1 := fromHex(hex[2*i])
		n2 := fromHex(hex[2*i+1])
		if n1 < 0 || n2 < 0 {
			return nil, errors.New("pdf: invalid hex string")
		}
		out[i] = byte((n1 << 4) | n2)
	}
	return String(out), nil
}

func fromHex(ch byte) int {
	switch {
	case ch >= '0' && ch <= '9':
		return int(ch - '0')
	case ch >= 'a' && ch <= 'f':
		return int(ch-'a') + 10
	case ch >= 'A' && ch <= 'F':
		return int(ch-'A') + 10
	default:
		return -1
	}
}

func (l *lexer) readLiteralString() (String, error) {
	// assumes leading '('
	if l.next() != '(' {
		return nil, errors.New("pdf: expected literal string")
	}
	var out []byte
	depth := 1
	for !l.eof() {
		ch := l.next()
		switch ch {
		case '\\':
			if l.eof() {
				return nil, errors.New("pdf: unterminated escape")
			}
			esc := l.next()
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
			case '\n':
				// line continuation
			case '\r':
				// consume optional \n
				if !l.eof() && l.peek() == '\n' {
					l.i++
				}
			default:
				// octal escape?
				if esc >= '0' && esc <= '7' {
					val := int(esc - '0')
					for j := 0; j < 2 && !l.eof(); j++ {
						p := l.peek()
						if p < '0' || p > '7' {
							break
						}
						l.i++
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
				return String(out), nil
			}
			out = append(out, ch)
		default:
			// pass through as raw
			out = append(out, ch)
		}
	}
	return nil, errors.New("pdf: unterminated string")
}

func (l *lexer) matchWord(w string) bool {
	l.skipWS()
	if l.i+len(w) > len(l.b) {
		return false
	}
	if !bytes.Equal(l.b[l.i:l.i+len(w)], []byte(w)) {
		return false
	}
	// word boundary
	if l.i+len(w) < len(l.b) && !isDelim(l.b[l.i+len(w)]) && !unicode.IsSpace(rune(l.b[l.i+len(w)])) {
		return false
	}
	l.i += len(w)
	return true
}
