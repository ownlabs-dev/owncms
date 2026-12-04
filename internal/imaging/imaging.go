// Package imaging makes the variants of an image that websites ask for: a
// width from a fixed list, in a web format (WebP, AVIF) or the image's own.
// It decodes JPEG, PNG, WebP and AVIF, applies the EXIF orientation of
// JPEGs, scales down (never up) and encodes again, which leaves all
// metadata behind. It knows nothing about storage; internal/control keeps
// the variants.
//
// WebP and AVIF come from github.com/gen2brain/webp and /avif: libwebp
// translated to Go and libavif in WebAssembly, so the binary stays free of
// cgo (see the decision "Images without cgo" in .okf/decisions).
package imaging

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"slices"
	"strings"

	"github.com/gen2brain/avif"
	"github.com/gen2brain/webp"
	"golang.org/x/image/draw"
)

// Widths are the widths variants can have.
var Widths = []int{320, 640, 960, 1280, 1920, 2560}

// MaxPixels bounds the images that are decoded at all: a small file can
// claim a huge picture.
const MaxPixels = 50_000_000

// Formats of variants, by the name used in addresses.
var Formats = map[string]string{
	"webp": "image/webp",
	"avif": "image/avif",
	"jpeg": "image/jpeg",
	"png":  "image/png",
}

// Quality of the formats that lose detail.
const (
	qualityJPEG = 82
	qualityWebP = 80
	qualityAVIF = 60
	speedAVIF   = 8
)

// ErrTooLarge: the image has more than MaxPixels.
var ErrTooLarge = errors.New("the image has too many pixels to be resized")

// Convertible tells whether variants can be made of an image of the type.
// SVG scales by itself and GIF may be animated: they are delivered as
// they are.
func Convertible(typ string) bool {
	switch typ {
	case "image/jpeg", "image/png", "image/webp", "image/avif":
		return true
	}
	return false
}

// Ext is the file extension of a format.
func Ext(format string) string {
	if format == "jpeg" {
		return ".jpg"
	}
	return "." + format
}

// Pick chooses the format of a variant: the one asked for, or for "auto"
// (and "") the best one the client accepts (AVIF, then WebP), else the
// image's own (PNG for WebP and AVIF images, which keeps transparency).
func Pick(format, accept, typ string) (string, error) {
	switch format {
	case "", "auto":
	default:
		if _, ok := Formats[format]; !ok {
			return "", fmt.Errorf("the format must be auto, webp, avif, jpeg or png, not %q", format)
		}
		return format, nil
	}
	for _, part := range strings.Split(accept, ",") {
		mt, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		switch strings.TrimSpace(mt) {
		case "image/avif":
			return "avif", nil
		}
	}
	if strings.Contains(accept, "image/webp") {
		return "webp", nil
	}
	if typ == "image/jpeg" {
		return "jpeg", nil
	}
	return "png", nil
}

// FitWidth is the width a variant gets: the first of Widths at least as
// wide as asked for, at most the image's own width.
func FitWidth(want, imageWidth int) (int, error) {
	if !slices.Contains(Widths, want) {
		return 0, fmt.Errorf("the width must be one of %s", joinInts(Widths))
	}
	if imageWidth > 0 && want > imageWidth {
		return imageWidth, nil
	}
	return want, nil
}

func joinInts(v []int) string {
	s := make([]string, len(v))
	for i, n := range v {
		s[i] = fmt.Sprint(n)
	}
	return strings.Join(s, ", ")
}

// Render makes a variant of src (an image of type typ) at most width
// pixels wide, in format, and returns it with its type.
func Render(src []byte, typ string, width int, format string) ([]byte, string, error) {
	out, ok := Formats[format]
	if !ok {
		return nil, "", fmt.Errorf("unknown format %q", format)
	}
	cfg, err := decodeConfig(src, typ)
	if err != nil {
		return nil, "", err
	}
	if int64(cfg.Width)*int64(cfg.Height) > MaxPixels {
		return nil, "", ErrTooLarge
	}
	img, err := decode(src, typ)
	if err != nil {
		return nil, "", err
	}
	if typ == "image/jpeg" {
		img = orient(img, jpegOrientation(src))
	}
	img = scale(img, width)
	var b bytes.Buffer
	switch format {
	case "jpeg":
		err = jpeg.Encode(&b, img, &jpeg.Options{Quality: qualityJPEG})
	case "png":
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, img)
	case "webp":
		err = webp.Encode(&b, img, webp.Options{Quality: qualityWebP, Method: 4})
	case "avif":
		err = avif.Encode(&b, img, avif.Options{Quality: qualityAVIF, Speed: speedAVIF})
	}
	if err != nil {
		return nil, "", fmt.Errorf("encode %s: %w", format, err)
	}
	return b.Bytes(), out, nil
}

// Size reads the width and height of an image of a type it can decode
// (also WebP and AVIF), 0 when unknown.
func Size(src []byte, typ string) (int, int) {
	cfg, err := decodeConfig(src, typ)
	if err != nil {
		return 0, 0
	}
	if typ == "image/jpeg" && jpegOrientation(src) >= 5 {
		return cfg.Height, cfg.Width
	}
	return cfg.Width, cfg.Height
}

func decodeConfig(src []byte, typ string) (image.Config, error) {
	r := bytes.NewReader(src)
	switch typ {
	case "image/jpeg":
		return jpeg.DecodeConfig(r)
	case "image/png":
		return png.DecodeConfig(r)
	case "image/webp":
		return webp.DecodeConfig(r)
	case "image/avif":
		return avif.DecodeConfig(r)
	}
	return image.Config{}, fmt.Errorf("images of type %s are not resized", typ)
}

func decode(src []byte, typ string) (image.Image, error) {
	r := bytes.NewReader(src)
	switch typ {
	case "image/jpeg":
		return jpeg.Decode(r)
	case "image/png":
		return png.Decode(r)
	case "image/webp":
		return webp.Decode(r)
	case "image/avif":
		return avif.Decode(r)
	}
	return nil, fmt.Errorf("images of type %s are not resized", typ)
}

// scale makes img at most width pixels wide, keeping its proportions.
func scale(img image.Image, width int) image.Image {
	b := img.Bounds()
	if width <= 0 || b.Dx() <= width {
		return img
	}
	h := max(1, int(float64(b.Dy())*float64(width)/float64(b.Dx())+0.5))
	dst := image.NewNRGBA(image.Rect(0, 0, width, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}
