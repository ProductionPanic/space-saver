package media

import (
	"bytes"
	"io"
	"os"
)

// Some video extensions are also used by code and other files: .ts is
// TypeScript, .mod is go.mod (and tracker music), .vob/.tod rarely clash but
// are cheap to check. For these the first bytes decide.
var sniffExts = set(".ts", ".mts", ".m2ts", ".mod", ".tod", ".vob", ".mpg", ".mpeg")

func looksLikeVideo(path, ext string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 400)
	n, _ := io.ReadFull(f, b)
	return isVideoHeader(b[:n], ext)
}

func isVideoHeader(b []byte, ext string) bool {
	switch ext {
	case ".ts", ".mts", ".m2ts":
		// MPEG transport stream: sync byte 0x47 every 188 bytes, or every
		// 192 bytes with a 4-byte timestamp first (Blu-ray / AVCHD .m2ts).
		if len(b) >= 189 && b[0] == 0x47 && b[188] == 0x47 {
			return true
		}
		return len(b) >= 197 && b[4] == 0x47 && b[196] == 0x47
	default:
		// MPEG program stream (.mod/.tod camcorders, .vob, .mpg): pack header.
		// .mpg may also start straight with a video sequence header.
		return bytes.HasPrefix(b, []byte{0, 0, 1, 0xBA}) || bytes.HasPrefix(b, []byte{0, 0, 1, 0xB3})
	}
}
