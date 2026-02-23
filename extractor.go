package pdf2md

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/cemremengu/pdf2md/internal/pdf"
)

type extractor struct {
	doc *pdf.Document

	fontCache map[int]*pdfFont
}

type pdfFont struct {
	toUnicode map[int][]rune // code -> unicode runes
	widths    [256]float64   // 1000-unit glyph widths
}

func newExtractor(doc *pdf.Document) *extractor {
	return &extractor{
		doc:       doc,
		fontCache: map[int]*pdfFont{},
	}
}

func (e *extractor) extractPage(out *bytes.Buffer, page pdf.Dict) error {
	res, err := e.pageResources(page)
	if err != nil {
		return err
	}
	fonts, _ := e.resolveDict(res["Font"])
	xobjs, _ := e.resolveDict(res["XObject"])

	contentsObj, ok := page["Contents"]
	if !ok {
		return errors.New("pdf2md: page missing Contents")
	}
	streams, err := e.pageContentStreams(contentsObj)
	if err != nil {
		return err
	}

	st := newContentState(fonts, xobjs, e)
	var glyphs []glyph
	for _, s := range streams {
		if err := st.parseStream(&glyphs, s); err != nil {
			return err
		}
	}
	renderPage(out, glyphs)
	return nil
}

func (e *extractor) pageResources(page pdf.Dict) (pdf.Dict, error) {
	// Page resources are inheritable through Parent.
	cur := page
	for {
		if r, ok := e.resolveDict(cur["Resources"]); ok {
			return r, nil
		}
		parentRef, ok := cur["Parent"].(pdf.Ref)
		if !ok {
			break
		}
		obj, err := e.doc.Get(parentRef)
		if err != nil {
			return nil, err
		}
		d, ok := obj.(pdf.Dict)
		if !ok {
			break
		}
		cur = d
	}
	return nil, errors.New("pdf2md: page resources not found")
}

func (e *extractor) pageContentStreams(contents pdf.Object) ([][]byte, error) {
	var refs []pdf.Ref
	switch v := contents.(type) {
	case pdf.Ref:
		refs = []pdf.Ref{v}
	case pdf.Array:
		for _, it := range v {
			if r, ok := it.(pdf.Ref); ok {
				refs = append(refs, r)
			}
		}
	default:
		return nil, fmt.Errorf("pdf2md: unsupported Contents type %T", contents)
	}

	var streams [][]byte
	for _, r := range refs {
		obj, err := e.doc.Get(r)
		if err != nil {
			return nil, err
		}
		s, ok := obj.(pdf.Stream)
		if !ok {
			return nil, fmt.Errorf("pdf2md: contents %v is not a stream", r)
		}
		streams = append(streams, s.Data)
	}
	return streams, nil
}

func (e *extractor) loadFont(ref pdf.Ref) (*pdfFont, error) {
	if f, ok := e.fontCache[ref.Obj]; ok {
		return f, nil
	}
	obj, err := e.doc.Get(ref)
	if err != nil {
		return nil, err
	}
	d, ok := obj.(pdf.Dict)
	if !ok {
		return nil, fmt.Errorf("pdf2md: font %v not a dict", ref)
	}

	f := &pdfFont{
		toUnicode: map[int][]rune{},
	}

	// widths
	first, _ := d["FirstChar"].(int64)
	widthsArr, _ := d["Widths"].(pdf.Array)
	for i := 0; i < len(widthsArr); i++ {
		code := int(first) + i
		if code < 0 || code > 255 {
			continue
		}
		switch w := widthsArr[i].(type) {
		case int64:
			f.widths[code] = float64(w)
		case float64:
			f.widths[code] = w
		}
	}

	// ToUnicode CMap (preferred).
	if tu, ok := d["ToUnicode"].(pdf.Ref); ok {
		m, err := e.parseToUnicode(tu)
		if err == nil {
			f.toUnicode = m
		}
	}

	e.fontCache[ref.Obj] = f
	return f, nil
}

func (e *extractor) resolveDict(obj pdf.Object) (pdf.Dict, bool) {
	switch v := obj.(type) {
	case pdf.Dict:
		return v, true
	case pdf.Ref:
		o, err := e.doc.Get(v)
		if err != nil {
			return nil, false
		}
		d, ok := o.(pdf.Dict)
		return d, ok
	default:
		return nil, false
	}
}

func (e *extractor) parseToUnicode(ref pdf.Ref) (map[int][]rune, error) {
	obj, err := e.doc.Get(ref)
	if err != nil {
		return nil, err
	}
	s, ok := obj.(pdf.Stream)
	if !ok {
		return nil, fmt.Errorf("pdf2md: ToUnicode %v not a stream", ref)
	}
	return parseCMap(s.Data), nil
}

func fontWidth(f *pdfFont, code byte) float64 {
	w := f.widths[code]
	if w == 0 {
		// Reasonable default
		return 500
	}
	return w
}
