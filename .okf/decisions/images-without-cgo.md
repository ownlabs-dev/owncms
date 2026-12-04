---
type: Decision
title: Images without cgo
description: Variants of images are encoded with gen2brain/webp (libwebp translated to Go) and gen2brain/avif (libavif in WebAssembly), not with cgo, so OwnCMS stays one static binary.
tags: [decision, media, dependencies]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T19:30:00Z }
sources:
  - id: imaging-go
    resource: https://github.com/ownlabs-dev/owncms/blob/main/internal/imaging/imaging.go
    title: internal/imaging/imaging.go
  - id: issue
    resource: https://github.com/ownlabs-dev/owncms/issues/32
    title: "Issue #32: images in web formats and sizes"
---

# Decision

Variants of images (#32) are made in `internal/imaging` with the standard
library (JPEG, PNG), `golang.org/x/image/draw` (scaling) and the modules
`github.com/gen2brain/webp` and `github.com/gen2brain/avif`. The binary is
built with the tag `nodynamic`, so these never load a system library.[^imaging-go]

# Why

The standard library and `x/image` decode WebP but encode neither WebP nor
AVIF. Measured on a 4000×3000 photo scaled to 1280 px (Apple M-series):
decoding and scaling about 250 ms, JPEG 12 ms (43 KB), WebP 33 ms (12 KB),
AVIF 270 ms after a first call of 800 ms that compiles the WebAssembly
(8 KB). The binary grows by about 10 MB.[^issue]

* **cgo with libwebp and libavif** would be faster, but needs a C
  toolchain for every build and the libraries in the Docker image, and
  breaks the single static binary of the
  [OwnMail pattern](/decisions/ownmail-pattern.md).
* **Pure Go encoders** exist only for lossless WebP.
* gen2brain's modules run the reference libraries without cgo; with
  `nodynamic` the output does not depend on what is installed on the host.

# Consequences

* Variants are made once and kept, so the cost is paid once per variant;
  `maxRenders` bounds how many are made at once.
* AVIF is the slowest; `format=auto` still prefers it when the browser
  accepts it, since the cost is paid once.
* Builds pass `-tags "webui nodynamic"` (Makefile, CI); without the tag
  the modules may use a system libwebp/libavif when present, with the
  same results.

[^imaging-go]: internal/imaging/imaging.go
[^issue]: Issue #32
