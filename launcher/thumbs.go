package main

import (
	"bytes"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"sync"
	"time"
)

// The snapshots' pictures are full-size screenshots (and eyes): the list
// shows them scaled down, decoded once per file.

type thumbKey struct {
	path string
	mod  time.Time
}

var (
	thumbMu    sync.Mutex
	thumbCache = map[thumbKey]image.Image{}
)

// thumbnail is a picture scaled to at most w pixels wide (nil if it can't
// be read).
func thumbnail(path string, w int) image.Image {
	st, err := os.Stat(path)
	if err != nil {
		return nil
	}
	k := thumbKey{path, st.ModTime()}
	thumbMu.Lock()
	im, ok := thumbCache[k]
	thumbMu.Unlock()
	if ok {
		return im
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err == nil {
		im = shrink(src, w)
	}
	thumbMu.Lock()
	thumbCache[k] = im
	thumbMu.Unlock()
	return im
}

// shrink scales an image down to w pixels wide, averaging boxes of pixels.
func shrink(src image.Image, w int) image.Image {
	sb := src.Bounds()
	if sb.Dx() <= w {
		return src
	}
	h := sb.Dy() * w / sb.Dx()
	if h < 1 {
		h = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0, y1 := sb.Min.Y+y*sb.Dy()/h, sb.Min.Y+(y+1)*sb.Dy()/h
		for x := 0; x < w; x++ {
			x0, x1 := sb.Min.X+x*sb.Dx()/w, sb.Min.X+(x+1)*sb.Dx()/w
			var r, g, bl, a, n uint32
			// at most 4x4 samples per box: enough for a thumbnail
			sy := max(1, (y1-y0)/4)
			sx := max(1, (x1-x0)/4)
			for yy := y0; yy < y1; yy += sy {
				for xx := x0; xx < x1; xx += sx {
					cr, cg, cb, ca := src.At(xx, yy).RGBA()
					r, g, bl, a, n = r+cr, g+cg, bl+cb, a+ca, n+1
				}
			}
			dst.Set(x, y, color.RGBA64{uint16(r / n), uint16(g / n), uint16(bl / n), uint16(a / n)})
		}
	}
	return dst
}

// decodeImage decodes embedded artwork.
func decodeImage(b []byte) image.Image {
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return image.NewNRGBA(image.Rect(0, 0, 1, 1))
	}
	return im
}
