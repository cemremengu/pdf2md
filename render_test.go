package pdf2md

import (
	"bytes"
	"testing"
)

func TestRenderPage_UsesLFNewlines(t *testing.T) {
	var out bytes.Buffer
	renderPage(&out, []glyph{
		{x: 10, y: 100, adv: 10, h: 18, r: 'H', seq: 0},
		{x: 20, y: 100, adv: 10, h: 18, r: 'i', seq: 1},
		{x: 10, y: 90, adv: 10, h: 18, r: 'B', seq: 2},
		{x: 20, y: 90, adv: 10, h: 18, r: 'y', seq: 3},
		{x: 30, y: 90, adv: 10, h: 18, r: 'e', seq: 4},
	})

	got := out.Bytes()
	if bytes.Contains(got, []byte{'\r'}) {
		t.Fatalf("expected LF-only output, found carriage return")
	}
	if string(got) != "Hi\nBye" {
		t.Fatalf("unexpected render output: %q", string(got))
	}
}
