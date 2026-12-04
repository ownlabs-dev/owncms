package control

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"image"
	_ "image/gif" // image sizes
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What can be uploaded: the type of a file is found in its content, never
// taken from the name or what the uploader claims; the name only tells
// apart types that look the same inside (CSV and text, office documents
// and ZIP files, SVG and other XML). HTML and anything that runs is never
// accepted.

// mediaType is a type of file that may be uploaded, with the extensions
// its name may have (the first is added when the name has none of them).
type mediaType struct {
	exts []string
	// attachment: browsers download it instead of showing it.
	attachment bool
}

var mediaTypes = map[string]mediaType{
	"image/jpeg":      {exts: []string{".jpg", ".jpeg"}},
	"image/png":       {exts: []string{".png"}},
	"image/gif":       {exts: []string{".gif"}},
	"image/webp":      {exts: []string{".webp"}},
	"image/avif":      {exts: []string{".avif"}},
	"image/svg+xml":   {exts: []string{".svg"}},
	"application/pdf": {exts: []string{".pdf"}},
	"video/mp4":       {exts: []string{".mp4", ".m4v"}},
	"video/webm":      {exts: []string{".webm"}},
	"audio/mpeg":      {exts: []string{".mp3"}},
	"audio/wav":       {exts: []string{".wav"}},
	"text/plain":      {exts: []string{".txt", ".md"}},
	"text/csv":        {exts: []string{".csv"}},
	"application/zip": {exts: []string{".zip"}, attachment: true},
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   {exts: []string{".docx"}, attachment: true},
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         {exts: []string{".xlsx"}, attachment: true},
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": {exts: []string{".pptx"}, attachment: true},
}

// officeTypes are ZIP files told apart by their extension.
var officeTypes = map[string]string{
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
}

// sniffLen is how much of a file detectType looks at.
const sniffLen = 4096

// detectType returns the type of a file from its first bytes and its
// name, or "" when it may not be uploaded.
func detectType(head []byte, name string) string {
	ext := strings.ToLower(path.Ext(name))
	sniffed, _, _ := strings.Cut(http.DetectContentType(head), ";")
	switch {
	case len(head) >= 12 && string(head[4:8]) == "ftyp" && (string(head[8:12]) == "avif" || string(head[8:12]) == "avis"):
		return "image/avif"
	case ext == ".svg" && isSVG(head):
		return "image/svg+xml"
	case sniffed == "audio/wave":
		return "audio/wav"
	case sniffed == "application/zip" && officeTypes[ext] != "":
		return officeTypes[ext]
	case sniffed == "text/plain":
		if !utf8.Valid(trimIncompleteRune(head)) {
			return ""
		}
		if ext == ".csv" {
			return "text/csv"
		}
		return "text/plain"
	}
	if _, ok := mediaTypes[sniffed]; ok && sniffed != "text/csv" && sniffed != "image/svg+xml" {
		return sniffed
	}
	return ""
}

// trimIncompleteRune drops a character cut off at the end of head.
func trimIncompleteRune(b []byte) []byte {
	for i := 0; i < 3 && len(b) > 0 && !utf8.Valid(b); i++ {
		b = b[:len(b)-1]
	}
	return b
}

// isSVG: the file starts (after an XML declaration, comments and a
// doctype) with an svg element.
func isSVG(head []byte) bool {
	dec := xml.NewDecoder(bytes.NewReader(head))
	dec.Strict = false
	for {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			return t.Name.Local == "svg"
		case xml.CharData:
			if len(bytes.TrimSpace(t)) > 0 {
				return false
			}
		}
	}
}

// imageSize returns the width and height of an image, 0 when they cannot
// be read. r is the start of the file.
func imageSize(typ string, r io.Reader) (int, int) {
	switch typ {
	case "image/jpeg", "image/png", "image/gif":
		c, _, err := image.DecodeConfig(r)
		if err != nil {
			return 0, 0
		}
		return c.Width, c.Height
	case "image/webp":
		head := make([]byte, 30)
		if _, err := io.ReadFull(r, head); err != nil {
			return 0, 0
		}
		return webpSize(head)
	case "image/svg+xml":
		return svgSize(r)
	}
	return 0, 0
}

// webpSize reads the size from the first chunk of a WebP file.
func webpSize(b []byte) (int, int) {
	if len(b) < 30 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0
	}
	switch string(b[12:16]) {
	case "VP8 ": // lossy: the frame header after the start code
		if b[23] != 0x9d || b[24] != 0x01 || b[25] != 0x2a {
			return 0, 0
		}
		return int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff), int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
	case "VP8L": // lossless: 14 bits each after the signature byte
		if b[20] != 0x2f {
			return 0, 0
		}
		v := binary.LittleEndian.Uint32(b[21:25])
		return int(v&0x3fff) + 1, int((v>>14)&0x3fff) + 1
	case "VP8X": // extended: 24 bits each
		w := int(b[24]) | int(b[25])<<8 | int(b[26])<<16
		h := int(b[27]) | int(b[28])<<8 | int(b[29])<<16
		return w + 1, h + 1
	}
	return 0, 0
}

// svgSize reads width and height of the svg element (in px or without a
// unit), else its viewBox.
func svgSize(r io.Reader) (int, int) {
	dec := xml.NewDecoder(io.LimitReader(r, sniffLen))
	dec.Strict = false
	for {
		tok, err := dec.Token()
		if err != nil {
			return 0, 0
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		var w, h, box string
		for _, a := range el.Attr {
			switch a.Name.Local {
			case "width":
				w = a.Value
			case "height":
				h = a.Value
			case "viewBox":
				box = a.Value
			}
		}
		if wi, hi := svgLength(w), svgLength(h); wi > 0 && hi > 0 {
			return wi, hi
		}
		parts := strings.FieldsFunc(box, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
		if len(parts) == 4 {
			if wi, hi := svgLength(parts[2]), svgLength(parts[3]); wi > 0 && hi > 0 {
				return wi, hi
			}
		}
		return 0, 0
	}
}

func svgLength(v string) int {
	f, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "px"), 64)
	if err != nil || f <= 0 || f > 1e6 {
		return 0
	}
	return int(f + 0.5)
}

// cleanName makes a file name safe to deliver: no folders, no control
// characters or quotes, at most 200 characters, with an extension of its
// type.
func cleanName(name, typ string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '"' || r == '/' || r == utf8.RuneError {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(strings.Join(strings.Fields(name), " "), " .")
	if r := []rune(name); len(r) > 200 {
		name = string(r[:200])
	}
	if name == "" {
		name = "file"
	}
	mt := mediaTypes[typ]
	ext := strings.ToLower(path.Ext(name))
	for _, e := range mt.exts {
		if ext == e {
			return name
		}
	}
	if len(mt.exts) > 0 {
		name += mt.exts[0]
	}
	return name
}
