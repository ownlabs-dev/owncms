package control

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"github.com/ownlabs-dev/depot"

	"github.com/ownlabs-dev/owncms/internal/imaging"
	"github.com/ownlabs-dev/owncms/internal/store"
)

// Variants of images: a width from imaging.Widths and a web format, made
// the first time they are asked for and kept in the media storage next to
// the original ("<blob>-w640.webp"), removed with it. Only a few are made
// at a time (maxRenders), and each variant only once even when many ask
// for it at the same moment.

// maxRenders bounds how many variants are made at the same time: making
// one takes a core and up to a few hundred MB for a large photo.
const maxRenders = 2

// Variant asks for a variant of an image. Width 0 keeps the width; Format
// is "" (the original, unless Width is set), "auto" (the best format the
// client accepts, by Accept), "webp", "avif", "jpeg" or "png". Media that
// are not images that can be resized are always delivered as they are.
type Variant struct {
	Width  int
	Format string
	Accept string
}

// MediumContent is what is delivered of a medium: its type and size (of
// the variant), the ETag, whether it depends on the client's Accept
// header, and the content.
type MediumContent struct {
	Medium Medium
	Type   string
	Size   int64
	ETag   string
	Vary   bool
	Body   io.ReadSeekCloser
}

// renders limits and joins the making of variants.
type renders struct {
	slots chan struct{}
	mu    sync.Mutex
	busy  map[string]chan struct{}
}

func newRenders() *renders {
	return &renders{slots: make(chan struct{}, maxRenders), busy: map[string]chan struct{}{}}
}

// mediumContent opens the content of a medium, or of the variant asked
// for, making it when it is not there yet.
func (s *Service) mediumContent(ctx context.Context, site store.Site, m store.Medium, v Variant) (MediumContent, error) {
	view := mediumView(site, m)
	st, err := s.mediaStore(ctx, m.Storage)
	if err != nil {
		return MediumContent{}, err
	}
	orig := MediumContent{Medium: view, Type: m.Type, Size: m.Size, ETag: m.Hash, Body: openBlob(ctx, st, m)}
	if (v.Width == 0 && v.Format == "") || !imaging.Convertible(m.Type) {
		return orig, nil
	}
	width := 0
	if v.Width != 0 {
		w, err := imaging.FitWidth(v.Width, m.Width)
		if err != nil {
			return MediumContent{}, errorf(Invalid, "%s", err.Error())
		}
		width = w
	}
	format, err := imaging.Pick(v.Format, v.Accept, m.Type)
	if err != nil {
		return MediumContent{}, errorf(Invalid, "%s", err.Error())
	}
	vary := v.Format == "" || v.Format == "auto"
	if imaging.Formats[format] == m.Type && (width == 0 || width >= m.Width) {
		orig.Vary = vary
		return orig, nil
	}
	suffix := "-full"
	if width > 0 && width < m.Width {
		suffix = "-w" + strconv.Itoa(width)
	}
	suffix += imaging.Ext(format)
	out := MediumContent{Medium: view, Type: imaging.Formats[format], ETag: m.Hash + suffix, Vary: vary}
	name := m.Blob + suffix

	if info, err := st.Stat(ctx, name); err == nil {
		out.Size, out.Body = info.Size, &blobReader{ctx: ctx, st: st, name: name, size: info.Size}
		return out, nil
	} else if !errors.Is(err, depot.ErrNotFound) {
		return MediumContent{}, newError(Internal, fmt.Errorf("look for a variant: %w", err))
	}
	data, err := s.render(ctx, st, m, name, width, format)
	if err != nil {
		return MediumContent{}, err
	}
	out.Size, out.Body = int64(len(data)), readSeekNopCloser{bytes.NewReader(data)}
	return out, nil
}

// render makes the variant name of m and keeps it. Who asks for a variant
// that is being made waits for it and reads it from the storage.
func (s *Service) render(ctx context.Context, st depot.Store, m store.Medium, name string, width int, format string) ([]byte, error) {
	r := s.renders
	r.mu.Lock()
	if done, ok := r.busy[name]; ok {
		r.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		rc, err := st.Get(ctx, name)
		if errors.Is(err, depot.ErrNotFound) {
			// It could not be made or kept: try again.
			return s.render(ctx, st, m, name, width, format)
		}
		if err != nil {
			return nil, newError(Internal, fmt.Errorf("read a variant: %w", err))
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
	done := make(chan struct{})
	r.busy[name] = done
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.busy, name)
		r.mu.Unlock()
		close(done)
	}()

	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	rc, err := st.Get(ctx, m.Blob)
	if err != nil {
		return nil, newError(Internal, fmt.Errorf("read a medium: %w", err))
	}
	src, err := io.ReadAll(io.LimitReader(rc, m.Size+1))
	rc.Close()
	if err != nil {
		return nil, newError(Internal, fmt.Errorf("read a medium: %w", err))
	}
	data, typ, err := imaging.Render(src, m.Type, width, format)
	if errors.Is(err, imaging.ErrTooLarge) {
		return nil, errorf(Invalid, "the image has more than %d million pixels and is only delivered as it is; ask without w and format", imaging.MaxPixels/1_000_000)
	}
	if err != nil {
		slog.Warn("could not make a variant of an image", "medium", m.ID, "variant", name, "err", err)
		return nil, errorf(Invalid, "the image could not be resized; ask without w and format for the original")
	}
	// Kept for the next time; a failure only means it is made again.
	if err := st.Put(context.WithoutCancel(ctx), name, bytes.NewReader(data), int64(len(data)), &depot.PutOptions{ContentType: typ}); err != nil {
		slog.Warn("could not keep a variant of an image", "variant", name, "err", err)
	}
	return data, nil
}

type readSeekNopCloser struct{ *bytes.Reader }

func (readSeekNopCloser) Close() error { return nil }

// srcset lists the widths a website can ask for of an image in WebP, as
// <img srcset> wants them: the widths below the image's own, and its own.
func srcset(url string, m Medium) string {
	if !imaging.Convertible(m.Type) || m.Width <= 0 {
		return ""
	}
	var parts []string
	for _, w := range imaging.Widths {
		if w < m.Width {
			parts = append(parts, fmt.Sprintf("%s?w=%d&format=webp %dw", url, w, w))
			continue
		}
		// The next width up is the image's own.
		parts = append(parts, fmt.Sprintf("%s?w=%d&format=webp %dw", url, w, m.Width))
		break
	}
	return strings.Join(parts, ", ")
}
