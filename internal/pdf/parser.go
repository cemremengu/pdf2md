package pdf

import (
	"errors"
)

type parser struct {
	l   *lexer
	doc *Document
}

func (p *parser) parseValue() (Object, error) {
	p.l.skipWS()
	if p.l.eof() {
		return nil, errors.New("pdf: unexpected eof")
	}

	switch ch := p.l.peek(); ch {
	case '/':
		return p.l.readName()
	case '(':
		return p.l.readLiteralString()
	case '[':
		return p.parseArray()
	case '<':
		// dict or hex string
		if p.l.i+1 < len(p.l.b) && p.l.b[p.l.i+1] == '<' {
			return p.parseDict()
		}
		return p.l.readHexString()
	default:
		w := p.l.readWord()
		if len(w) == 0 {
			return nil, errors.New("pdf: expected token")
		}
		switch string(w) {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "null":
			return nil, nil
		default:
			// number, or something like "R" handled by caller
			p.l.i -= len(w)
			return p.l.readNumber()
		}
	}
}

func (p *parser) parseArray() (Array, error) {
	if p.l.next() != '[' {
		return nil, errors.New("pdf: expected array")
	}
	var arr Array
	for {
		p.l.skipWS()
		if p.l.eof() {
			return nil, errors.New("pdf: unterminated array")
		}
		if p.l.peek() == ']' {
			p.l.i++
			return arr, nil
		}
		// indirect ref lookahead: <int> <int> R
		start := p.l.i
		v1, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		p.l.skipWS()
		mid := p.l.i
		v2, err2 := p.parseValue()
		if err2 == nil {
			p.l.skipWS()
			if p.l.matchWord("R") {
				i1, ok1 := v1.(int64)
				i2, ok2 := v2.(int64)
				if ok1 && ok2 {
					arr = append(arr, Ref{Obj: int(i1), Gen: int(i2)})
					continue
				}
			}
		}
		// not a ref: rewind and parse as a single value, then continue parsing the rest.
		p.l.i = start
		v, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		arr = append(arr, v)
		// If we had consumed a second value unsuccessfully, keep it for next loop.
		p.l.i = mid
	}
}

func (p *parser) parseDict() (Dict, error) {
	// assumes '<<'
	if p.l.next() != '<' {
		return nil, errors.New("pdf: expected dict")
	}
	if p.l.next() != '<' {
		return nil, errors.New("pdf: expected dict")
	}
	d := Dict{}
	for {
		p.l.skipWS()
		if p.l.eof() {
			return nil, errors.New("pdf: unterminated dict")
		}
		// end?
		if p.l.peek() == '>' && p.l.i+1 < len(p.l.b) && p.l.b[p.l.i+1] == '>' {
			p.l.i += 2
			return d, nil
		}
		if p.l.peek() != '/' {
			return nil, errors.New("pdf: expected name in dict")
		}
		k, err := p.l.readName()
		if err != nil {
			return nil, err
		}

		// handle indirect ref: <int> <int> R
		p.l.skipWS()
		start := p.l.i
		v1, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		p.l.skipWS()
		v2, err2 := p.parseValue()
		if err2 == nil {
			p.l.skipWS()
			if p.l.matchWord("R") {
				i1, ok1 := v1.(int64)
				i2, ok2 := v2.(int64)
				if ok1 && ok2 {
					d[string(k)] = Ref{Obj: int(i1), Gen: int(i2)}
					continue
				}
			}
		}
		// not a ref, rewind and parse actual single value
		p.l.i = start
		v, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		d[string(k)] = v
	}
}
