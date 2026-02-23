package pdf2md

// encodeWin1252Rune encodes a small subset of Unicode to Windows-1252 bytes.
// The golden output for this repository is Windows-1252 / "unknown-8bit", not UTF-8.
func encodeWin1252Rune(r rune) []byte {
	if r <= 0x7F {
		return []byte{byte(r)}
	}
	switch r {
	case 0x201C: // “
		return []byte{0x93}
	case 0x201D: // ”
		return []byte{0x94}
	case 0x2014: // —
		return []byte{0x97}
	default:
		if r >= 0xA0 && r <= 0xFF {
			return []byte{byte(r)}
		}
		return []byte{'?'}
	}
}
