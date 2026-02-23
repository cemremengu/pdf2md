package pdf

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"strconv"
)

type Document struct {
	b       []byte
	offsets map[int]int // obj -> offset
	trailer Dict

	cache map[int]Object
}

func Open(b []byte) (*Document, error) {
	offsets, trailer, err := parseXrefAndTrailer(b)
	if err != nil {
		return nil, err
	}
	return &Document{
		b:       b,
		offsets: offsets,
		trailer: trailer,
		cache:   map[int]Object{},
	}, nil
}

func (d *Document) Root() (Dict, error) {
	rootRef, ok := d.trailer["Root"].(Ref)
	if !ok {
		return nil, errors.New("pdf: trailer missing Root")
	}
	obj, err := d.Get(rootRef)
	if err != nil {
		return nil, err
	}
	root, ok := obj.(Dict)
	if !ok {
		return nil, errors.New("pdf: Root is not a dict")
	}
	return root, nil
}

func (d *Document) Pages() ([]Dict, error) {
	root, err := d.Root()
	if err != nil {
		return nil, err
	}
	pagesRef, ok := root["Pages"].(Ref)
	if !ok {
		return nil, errors.New("pdf: catalog missing Pages")
	}
	pagesObj, err := d.Get(pagesRef)
	if err != nil {
		return nil, err
	}
	pagesDict, ok := pagesObj.(Dict)
	if !ok {
		return nil, errors.New("pdf: Pages is not a dict")
	}
	return d.collectPages(pagesDict)
}

func (d *Document) collectPages(pages Dict) ([]Dict, error) {
	t, _ := pages["Type"].(Name)
	if t == "Page" {
		return []Dict{pages}, nil
	}
	kidsArr, ok := pages["Kids"].(Array)
	if !ok {
		return nil, errors.New("pdf: Pages missing Kids")
	}
	var out []Dict
	for _, kid := range kidsArr {
		ref, ok := kid.(Ref)
		if !ok {
			continue
		}
		obj, err := d.Get(ref)
		if err != nil {
			return nil, err
		}
		dict, ok := obj.(Dict)
		if !ok {
			continue
		}
		pp, err := d.collectPages(dict)
		if err != nil {
			return nil, err
		}
		out = append(out, pp...)
	}
	return out, nil
}

func (d *Document) Get(ref Ref) (Object, error) {
	if v, ok := d.cache[ref.Obj]; ok {
		return v, nil
	}
	off, ok := d.offsets[ref.Obj]
	if !ok {
		return nil, fmt.Errorf("pdf: missing xref for obj %d", ref.Obj)
	}
	p := &parser{l: newLexer(d.b, off), doc: d}

	// "<obj> <gen> obj"
	p.l.skipWS()
	on, err := p.l.readNumber()
	if err != nil {
		return nil, err
	}
	gn, err := p.l.readNumber()
	if err != nil {
		return nil, err
	}
	if !p.l.matchWord("obj") {
		return nil, fmt.Errorf("pdf: expected obj keyword at %d", off)
	}
	_ = on
	_ = gn

	val, err := p.parseValue()
	if err != nil {
		return nil, err
	}

	// stream?
	p.l.skipWS()
	if dict, ok := val.(Dict); ok && p.l.matchWord("stream") {
		// stream marker is followed by EOL; consume optional \r\n or \n
		if !p.l.eof() && p.l.peek() == '\r' {
			p.l.i++
			if !p.l.eof() && p.l.peek() == '\n' {
				p.l.i++
			}
		} else if !p.l.eof() && p.l.peek() == '\n' {
			p.l.i++
		}

		raw, err := d.readStreamBytes(dict, p.l.i)
		if err != nil {
			return nil, err
		}
		val = Stream{Dict: dict, Data: raw}
	}

	d.cache[ref.Obj] = val
	return val, nil
}

func (d *Document) readStreamBytes(dict Dict, streamStart int) ([]byte, error) {
	lengthObj, ok := dict["Length"]
	if !ok {
		return nil, errors.New("pdf: stream missing Length")
	}
	length, err := d.resolveInt(lengthObj)
	if err != nil {
		return nil, err
	}
	if streamStart+length > len(d.b) {
		return nil, errors.New("pdf: stream length out of range")
	}
	raw := d.b[streamStart : streamStart+length]

	decoded, err := decodeStream(dict, raw)
	if err != nil {
		return nil, err
	}
	return decoded, nil
}

func (d *Document) resolveInt(obj Object) (int, error) {
	switch v := obj.(type) {
	case int64:
		return int(v), nil
	case float64:
		return int(v), nil
	case Ref:
		o, err := d.Get(v)
		if err != nil {
			return 0, err
		}
		return d.resolveInt(o)
	default:
		return 0, fmt.Errorf("pdf: expected int, got %T", obj)
	}
}

func decodeStream(dict Dict, raw []byte) ([]byte, error) {
	filter := dict["Filter"]
	if filter == nil {
		return raw, nil
	}
	var filters []Name
	switch v := filter.(type) {
	case Name:
		filters = []Name{v}
	case Array:
		for _, it := range v {
			if n, ok := it.(Name); ok {
				filters = append(filters, n)
			}
		}
	default:
		return nil, fmt.Errorf("pdf: unsupported Filter type %T", filter)
	}

	data := raw
	for _, f := range filters {
		switch f {
		case "FlateDecode":
			r, err := zlib.NewReader(bytes.NewReader(data))
			if err != nil {
				return nil, err
			}
			dec, err := io.ReadAll(r)
			_ = r.Close()
			if err != nil {
				return nil, err
			}
			data = dec
		default:
			return nil, fmt.Errorf("pdf: unsupported stream filter %s", f)
		}
	}
	return data, nil
}

func parseXrefAndTrailer(b []byte) (map[int]int, Dict, error) {
	ix := bytes.LastIndex(b, []byte("startxref"))
	if ix < 0 {
		return nil, nil, errors.New("pdf: startxref not found")
	}
	s := b[ix+len("startxref"):]
	s = bytes.TrimLeft(s, " \t\r\n")
	nEnd := 0
	for nEnd < len(s) && s[nEnd] >= '0' && s[nEnd] <= '9' {
		nEnd++
	}
	if nEnd == 0 {
		return nil, nil, errors.New("pdf: invalid startxref")
	}
	xrefOff, err := strconv.Atoi(string(s[:nEnd]))
	if err != nil {
		return nil, nil, err
	}
	if xrefOff < 0 || xrefOff >= len(b) {
		return nil, nil, errors.New("pdf: xref offset out of range")
	}

	var (
		allOffsets    = map[int]int{}
		newestTrailer Dict
	)
	off := xrefOff
	for {
		offsets, trailer, err := parseXrefTableAt(b, off)
		if err != nil {
			return nil, nil, err
		}
		if newestTrailer == nil {
			newestTrailer = trailer
		}
		for obj, o := range offsets {
			// Newer xref tables override older ones.
			if _, exists := allOffsets[obj]; !exists {
				allOffsets[obj] = o
			}
		}
		// Follow Prev for incremental updates.
		prevAny, ok := trailer["Prev"]
		if !ok {
			break
		}
		var prev int
		switch v := prevAny.(type) {
		case int64:
			prev = int(v)
		case float64:
			prev = int(v)
		default:
			prev = 0
		}
		if prev <= 0 || prev >= len(b) {
			break
		}
		off = prev
	}

	if newestTrailer == nil {
		return nil, nil, errors.New("pdf: missing trailer")
	}
	return allOffsets, newestTrailer, nil
}

func parseXrefTableAt(b []byte, xrefOff int) (map[int]int, Dict, error) {
	if xrefOff < 0 || xrefOff >= len(b) {
		return nil, nil, errors.New("pdf: xref offset out of range")
	}
	l := newLexer(b, xrefOff)
	if !l.matchWord("xref") {
		return nil, nil, errors.New("pdf: xref keyword not found")
	}

	offsets := map[int]int{}
	for {
		l.skipWS()
		if l.eof() {
			return nil, nil, errors.New("pdf: unexpected eof in xref")
		}
		if bytes.HasPrefix(b[l.i:], []byte("trailer")) {
			break
		}
		startObjAny, err := l.readNumber()
		if err != nil {
			return nil, nil, err
		}
		countAny, err := l.readNumber()
		if err != nil {
			return nil, nil, err
		}
		startObj, ok1 := startObjAny.(int64)
		count, ok2 := countAny.(int64)
		if !ok1 || !ok2 {
			return nil, nil, errors.New("pdf: invalid xref subsection header")
		}
		for i := int64(0); i < count; i++ {
			l.skipWS()
			lineStart := l.i
			for !l.eof() {
				c := l.next()
				if c == '\n' {
					break
				}
				if c == '\r' {
					if !l.eof() && l.peek() == '\n' {
						l.i++
					}
					break
				}
			}
			lineBytes := bytes.TrimSpace(b[lineStart:l.i])
			fields := bytes.Fields(lineBytes)
			if len(fields) < 3 {
				continue
			}
			off, _ := strconv.Atoi(string(fields[0]))
			use := fields[2]
			if len(use) > 0 && use[0] == 'n' {
				objNum := int(startObj + i)
				offsets[objNum] = off
			}
		}
	}

	if !l.matchWord("trailer") {
		return nil, nil, errors.New("pdf: missing trailer")
	}
	p := &parser{l: l}
	val, err := p.parseValue()
	if err != nil {
		return nil, nil, err
	}
	trailer, ok := val.(Dict)
	if !ok {
		return nil, nil, errors.New("pdf: trailer is not a dict")
	}
	return offsets, trailer, nil
}
