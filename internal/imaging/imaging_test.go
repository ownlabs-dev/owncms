package imaging

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/gen2brain/webp"
)

func pngOf(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.NRGBA{255, 0, 0, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// jpegWithOrientation is a w×h JPEG whose EXIF says orientation o.
func jpegWithOrientation(t *testing.T, w, h, o int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01")
	entry := make([]byte, 12)
	binary.BigEndian.PutUint16(entry[0:], 0x0112)
	binary.BigEndian.PutUint16(entry[2:], 3)
	binary.BigEndian.PutUint32(entry[4:], 1)
	binary.BigEndian.PutUint16(entry[8:], uint16(o))
	tiff = append(append(tiff, entry...), 0, 0, 0, 0)
	seg := append([]byte("Exif\x00\x00"), tiff...)
	app1 := []byte{0xff, 0xe1, 0, 0}
	binary.BigEndian.PutUint16(app1[2:], uint16(len(seg)+2))
	src := b.Bytes()
	return append(append(append([]byte{}, src[:2]...), append(app1, seg...)...), src[2:]...)
}

func TestRender(t *testing.T) {
	src := pngOf(t, 1000, 500)
	for format, typ := range Formats {
		out, gotType, err := Render(src, "image/png", 640, format)
		if err != nil || gotType != typ {
			t.Fatalf("%s: %s %v", format, gotType, err)
		}
		w, h := Size(out, typ)
		if w != 640 || h != 320 {
			t.Errorf("%s: %dx%d, want 640x320", format, w, h)
		}
	}
	// Never larger than the original.
	out, _, err := Render(src, "image/png", 2560, "webp")
	if err != nil {
		t.Fatal(err)
	}
	if w, _ := Size(out, "image/webp"); w != 1000 {
		t.Errorf("scaled up to %d", w)
	}
	// WebP in, JPEG out.
	var wb bytes.Buffer
	img, _ := png.Decode(bytes.NewReader(src))
	if err := webp.Encode(&wb, img); err != nil {
		t.Fatal(err)
	}
	if _, typ, err := Render(wb.Bytes(), "image/webp", 320, "jpeg"); err != nil || typ != "image/jpeg" {
		t.Fatalf("webp to jpeg: %s %v", typ, err)
	}
	if _, _, err := Render([]byte("not an image"), "image/png", 320, "webp"); err == nil {
		t.Error("garbage rendered")
	}
}

func TestTooManyPixels(t *testing.T) {
	// A PNG header that claims 20000×20000 pixels.
	var b bytes.Buffer
	png.Encode(&b, image.NewGray(image.Rect(0, 0, 1, 1)))
	src := b.Bytes()
	binary.BigEndian.PutUint32(src[16:], 20000)
	binary.BigEndian.PutUint32(src[20:], 20000)
	binary.BigEndian.PutUint32(src[29:], crc32.ChecksumIEEE(src[12:29]))
	if _, _, err := Render(src, "image/png", 320, "webp"); err != ErrTooLarge {
		t.Fatalf("got %v", err)
	}
}

func TestOrientation(t *testing.T) {
	src := jpegWithOrientation(t, 40, 20, 6)
	if o := jpegOrientation(src); o != 6 {
		t.Fatalf("orientation %d", o)
	}
	if w, h := Size(src, "image/jpeg"); w != 20 || h != 40 {
		t.Fatalf("size of a turned photo %dx%d", w, h)
	}
	out, _, err := Render(src, "image/jpeg", 320, "png")
	if err != nil {
		t.Fatal(err)
	}
	if w, h := Size(out, "image/png"); w != 20 || h != 40 {
		t.Fatalf("turned variant %dx%d", w, h)
	}
	// Mirrors and turns put the pixel at the corner where it belongs.
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Set(0, 0, color.NRGBA{255, 0, 0, 255})
	for o, want := range map[int]image.Point{2: {2, 0}, 3: {2, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 2}, 8: {0, 2}} {
		got := orient(img, o)
		if r, _, _, _ := got.At(want.X, want.Y).RGBA(); r != 0xffff {
			t.Errorf("orientation %d: red pixel not at %v", o, want)
		}
	}
	if o := jpegOrientation([]byte("garbage")); o != 1 {
		t.Errorf("garbage: %d", o)
	}
}

func TestPick(t *testing.T) {
	for _, c := range []struct{ format, accept, typ, want string }{
		{"", "image/avif,image/webp,*/*", "image/jpeg", "avif"},
		{"auto", "image/webp,*/*", "image/jpeg", "webp"},
		{"auto", "*/*", "image/jpeg", "jpeg"},
		{"auto", "", "image/webp", "png"},
		{"jpeg", "image/avif", "image/png", "jpeg"},
	} {
		if got, err := Pick(c.format, c.accept, c.typ); err != nil || got != c.want {
			t.Errorf("%+v: %s %v", c, got, err)
		}
	}
	if _, err := Pick("gif", "", "image/png"); err == nil {
		t.Error("gif accepted")
	}
	if w, err := FitWidth(640, 500); err != nil || w != 500 {
		t.Errorf("fit %d %v", w, err)
	}
	if _, err := FitWidth(641, 5000); err == nil {
		t.Error("641 accepted")
	}
}
