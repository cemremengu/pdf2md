package pdf2md

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestConvert_Golden(t *testing.T) {
	pdfs, err := filepath.Glob("testdata/inputs/*.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if len(pdfs) == 0 {
		t.Fatal("no PDFs found in testdata/inputs")
	}
	sort.Strings(pdfs)

	for _, pdfPath := range pdfs {
		t.Run(filepath.Base(pdfPath), func(t *testing.T) {
			pdfBytes, err := os.ReadFile(pdfPath)
			if err != nil {
				t.Fatal(err)
			}
			base := strings.TrimSuffix(filepath.Base(pdfPath), filepath.Ext(pdfPath))
			wantPath := filepath.Join("testdata", "expected_outputs", base+".md")
			want, err := os.ReadFile(wantPath)
			if err != nil {
				t.Fatal(err)
			}

			got, err := Convert(pdfBytes)
			if err != nil {
				t.Fatal(err)
			}

			if bytes.Equal(got, want) {
				return
			}

			gotTmp := filepath.Join(os.TempDir(), "pdf2md_got_"+base+".md")
			wantTmp := filepath.Join(os.TempDir(), "pdf2md_want_"+base+".md")
			_ = os.WriteFile(gotTmp, got, 0o600)
			_ = os.WriteFile(wantTmp, want, 0o600)

			// Find first differing byte to make iteration fast.
			n := len(got)
			if len(want) < n {
				n = len(want)
			}
			i := 0
			for i < n && got[i] == want[i] {
				i++
			}
			t.Fatalf(
				"output mismatch: len(got)=%d len(want)=%d first_diff=%d got_byte=%#02x want_byte=%#02x (wrote %s and %s)",
				len(got), len(want), i, bAt(got, i), bAt(want, i), gotTmp, wantTmp,
			)
		})
	}
}

func bAt(b []byte, i int) byte {
	if i < 0 || i >= len(b) {
		return 0
	}
	return b[i]
}
