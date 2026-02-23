# pdf2md

`pdf2md` is a small Go library that converts a PDF into Markdown optimized for LLM consumption.

It includes a minimal, built-in PDF parser and text extractor (no third-party PDF dependencies).

This library was created entirely with AI using `gpt-5.2 high`.

The tests are based on golden files which are PDFs obtained from arxiv.org, converted to Markdown using `PyMuPDF4LLM`.

## Install

```bash
go get github.com/cemremengu/pdf2md@latest
```

## CLI

Install:

```bash
go install github.com/cemremengu/pdf2md/cmd/pdf2md@latest
```

Build from source:

```bash
go build -o pdf2md ./cmd/pdf2md
```

Usage:

```bash
pdf2md input.pdf > output.md
pdf2md -o output.md input.pdf
cat input.pdf | pdf2md - > output.md
```

## Usage

```go
package main

import (
	"log"
	"os"

	"github.com/cemremengu/pdf2md"
)

func main() {
	pdfBytes, err := os.ReadFile("input.pdf")
	if err != nil {
		log.Fatal(err)
	}

	mdBytes, err := pdf2md.Convert(pdfBytes)
	if err != nil {
		log.Fatal(err)
	}

	if err := os.WriteFile("output.md", mdBytes, 0o644); err != nil {
		log.Fatal(err)
	}
}
```

## Notes / limitations

- The CLI lives in `cmd/pdf2md`.
- `Convert` works on text-based PDFs; scanned/image-only PDFs will typically produce empty output.
- PDF layout is complex; expect imperfect spacing/formatting on many real-world documents.

## Development

```bash
go test ./...
```
