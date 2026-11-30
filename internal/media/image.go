package media

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"

	"golang.org/x/image/draw"

	"github.com/ProductionPanic/space-saver/internal/core"
)

// compressJPEG re-encodes a JPEG, optionally downscaling it, and copies the
// original metadata segments (EXIF incl. orientation and date, XMP, ICC color
// profile, IPTC) into the new file.
func compressJPEG(path string, p Preset) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, core.Skip("not a real JPEG")
	}
	meta := metadataSegments(data)
	// Motion photos (Samsung / Google Pixel) hide a video after the image;
	// re-encoding would silently drop it.
	if bytes.Contains(meta, []byte("MotionPhoto")) || bytes.Contains(meta, []byte("MicroVideo")) {
		return nil, core.Skip("motion photo (contains a video)")
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, core.Skip("can't decode: %v", err)
	}
	if _, ok := img.(*image.CMYK); ok {
		return nil, core.Skip("CMYK JPEG (print file)")
	}

	if b := img.Bounds(); p.MaxImageDim > 0 && max(b.Dx(), b.Dy()) > p.MaxImageDim {
		w, h := b.Dx(), b.Dy()
		if w >= h {
			h = max(1, h*p.MaxImageDim/w)
			w = p.MaxImageDim
		} else {
			w = max(1, w*p.MaxImageDim/h)
			h = p.MaxImageDim
		}
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		img = dst
	}

	var buf bytes.Buffer
	buf.Grow(len(data) / 2)
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: p.JPEGQuality}); err != nil {
		return nil, err
	}
	enc := buf.Bytes()
	out := make([]byte, 0, len(enc)+len(meta))
	out = append(out, 0xFF, 0xD8)
	out = append(out, meta...)
	out = append(out, enc[2:]...) // Go's encoder writes SOI then the image, no APPn
	return out, nil
}

// metadataSegments returns the raw APP1 (EXIF/XMP), APP2 (ICC) and APP13
// (IPTC) segments from the JPEG header. The APP2 "MPF" index is dropped,
// because the secondary images it points to are not carried over.
func metadataSegments(data []byte) []byte {
	var out []byte
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			break
		}
		marker := data[i+1]
		if marker == 0xFF { // fill byte
			i++
			continue
		}
		if marker == 0xDA || marker == 0xD9 { // start of scan / end of image
			break
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		n := int(data[i+2])<<8 | int(data[i+3])
		end := i + 2 + n
		if n < 2 || end > len(data) {
			break
		}
		seg := data[i:end]
		payload := seg[4:]
		switch marker {
		case 0xE1, 0xED:
			out = append(out, seg...)
		case 0xE2:
			if !bytes.HasPrefix(payload, []byte("MPF\x00")) {
				out = append(out, seg...)
			}
		}
		i = end
	}
	return out
}
