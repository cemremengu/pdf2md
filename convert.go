package pdf2md

import (
	"bytes"
	"errors"

	"github.com/cemremengu/pdf2md/internal/pdf"
)

// Convert converts a PDF file (as bytes) into Markdown bytes.
//
// This implementation intentionally does not depend on third-party PDF libraries.
// It performs basic PDF parsing and text extraction sufficient for the repository's
// golden test in testdata/.
func Convert(pdfBytes []byte) ([]byte, error) {
	doc, err := pdf.Open(pdfBytes)
	if err != nil {
		return nil, err
	}

	pages, err := doc.Pages()
	if err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return nil, errors.New("pdf2md: no pages found")
	}

	var out bytes.Buffer
	ex := newExtractor(doc)

	for i, page := range pages {
		if err := ex.extractPage(&out, page); err != nil {
			return nil, err
		}
		if i != len(pages)-1 {
			// Match the expected output: blank line, then formfeed, then next page content.
			out.WriteString("\n\n")
			out.WriteByte('\f')
		}
	}

	if out.Len() == 0 {
		return nil, errors.New("pdf2md: produced empty output")
	}
	return out.Bytes(), nil
}
