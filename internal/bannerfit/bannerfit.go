// Package bannerfit reshapes an image for LegendKeeper's banner strip.
//
// The app draws a banner at the full width of the page pane and at most 300
// CSS pixels tall. An image that comes out taller than that loses its top
// and bottom; its sides are never cut. So only an image wide enough for the
// pane is shown whole, and most art is not. The measurements behind the
// canvas sizes here are in DECISIONS.md D-027.
package bannerfit

import (
	"errors"
	"fmt"
	"image"
	"math"

	"golang.org/x/image/draw"
)

// Mode is how an image is fitted to the banner canvas.
type Mode string

const (
	// Crop scales the image to cover the canvas and cuts what overhangs,
	// keeping the focus point in view.
	Crop Mode = "crop"
	// Whole keeps all of the image: it is scaled to fit inside the canvas
	// and the space left over is filled with a blurred, darkened copy.
	Whole Mode = "whole"
)

// The banner canvas, in pixels. LegendKeeper serves a banner at most 1920
// pixels wide. The canvas is 3.2:1, the shape of the banner on a laptop
// with the sidebar open (about 940 by 300), which shows all of it. A wider
// pane cuts its top and bottom: a 1616 pixel one shows 59% of its height.
// Wider canvases were tried and made the art too small on a laptop (D-027).
const (
	Width  = 1920
	Height = 600
)

// maxEnlarge is how far an image may be scaled up before Fit refuses it.
const maxEnlarge = 2

// ErrTooSmall reports a source image that would have to be enlarged more
// than maxEnlarge times.
var ErrTooSmall = errors.New("image is too small for a banner")

// Options says how to fit an image. FocusX and FocusY are percentages of the
// source's width and height (0 is the left or top edge, 100 the right or
// bottom); Crop keeps that point in view. Whole ignores them.
type Options struct {
	Mode   Mode
	FocusX float64
	FocusY float64
}

// Report describes what Fit did.
type Report struct {
	Mode         Mode `json:"mode"`
	Width        int  `json:"width"`
	Height       int  `json:"height"`
	SourceWidth  int  `json:"source_width"`
	SourceHeight int  `json:"source_height"`
	// Cut* are the percentages of the source's width or height cut from
	// each edge. They are all zero for Whole.
	CutLeft   float64 `json:"cut_left_pct"`
	CutRight  float64 `json:"cut_right_pct"`
	CutTop    float64 `json:"cut_top_pct"`
	CutBottom float64 `json:"cut_bottom_pct"`
	// Art is where the source sits on the canvas: all of it for Crop.
	Art image.Rectangle `json:"-"`
	// Scale is the factor the source was scaled by.
	Scale float64 `json:"scale"`
}

// Fit reshapes src for the banner strip and reports what it did. It returns
// ErrTooSmall for a source that would be enlarged more than twice.
func Fit(src image.Image, o Options) (*image.NRGBA, Report, error) {
	switch o.Mode {
	case Crop:
		return fit(src, o, Width, Height)
	case Whole:
		return fit(src, o, Width, Height)
	}
	return nil, Report{}, fmt.Errorf("unknown banner fit %q: use %q or %q", o.Mode, Crop, Whole)
}

// fit is Fit on a canvas of w by h.
func fit(src image.Image, o Options, w, h int) (*image.NRGBA, Report, error) {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw < 1 || sh < 1 {
		return nil, Report{}, errors.New("the image is empty")
	}
	rep := Report{Mode: o.Mode, Width: w, Height: h, SourceWidth: sw, SourceHeight: sh}
	canvas := image.NewRGBA(image.Rect(0, 0, w, h))
	switch o.Mode {
	case Crop:
		if !(o.FocusX >= 0 && o.FocusX <= 100) || !(o.FocusY >= 0 && o.FocusY <= 100) {
			return nil, Report{}, fmt.Errorf("focus_x and focus_y are percentages from 0 to 100, not %g and %g", o.FocusX, o.FocusY)
		}
		scale := math.Max(float64(w)/float64(sw), float64(h)/float64(sh))
		if scale > maxEnlarge {
			return nil, Report{}, fmt.Errorf("%w: it is %dx%d and a cropped banner needs at least %dx%d", ErrTooSmall, sw, sh, ceilDiv(w, maxEnlarge), ceilDiv(h, maxEnlarge))
		}
		// The part of the source that covers the canvas, around the focus.
		cw := clampInt(int(math.Round(float64(w)/scale)), 1, sw)
		ch := clampInt(int(math.Round(float64(h)/scale)), 1, sh)
		x0 := clampInt(int(math.Round(o.FocusX/100*float64(sw)-float64(cw)/2)), 0, sw-cw)
		y0 := clampInt(int(math.Round(o.FocusY/100*float64(sh)-float64(ch)/2)), 0, sh-ch)
		part := image.Rect(x0, y0, x0+cw, y0+ch).Add(sb.Min)
		draw.CatmullRom.Scale(canvas, canvas.Bounds(), src, part, draw.Src, nil)
		rep.CutLeft = pct(x0, sw)
		rep.CutRight = pct(sw-cw-x0, sw)
		rep.CutTop = pct(y0, sh)
		rep.CutBottom = pct(sh-ch-y0, sh)
		rep.Art, rep.Scale = canvas.Bounds(), scale
	case Whole:
		scale := math.Min(float64(w)/float64(sw), float64(h)/float64(sh))
		if scale > maxEnlarge {
			return nil, Report{}, fmt.Errorf("%w: it is %dx%d and a whole-image banner needs it at least %d pixels tall or %d wide", ErrTooSmall, sw, sh, ceilDiv(h, maxEnlarge), ceilDiv(w, maxEnlarge))
		}
		aw := clampInt(int(math.Round(float64(sw)*scale)), 1, w)
		ah := clampInt(int(math.Round(float64(sh)*scale)), 1, h)
		art := image.Rect(0, 0, aw, ah).Add(image.Pt((w-aw)/2, (h-ah)/2))
		if art == canvas.Bounds() {
			draw.CatmullRom.Scale(canvas, art, src, sb, draw.Src, nil)
		} else {
			backdrop(canvas, src)
			scaled := image.NewRGBA(art)
			draw.CatmullRom.Scale(scaled, art, src, sb, draw.Src, nil)
			draw.DrawMask(canvas, art, scaled, art.Min, feather(art, canvas.Bounds()), art.Min, draw.Over)
		}
		rep.Art, rep.Scale = art, scale
	default:
		return nil, Report{}, fmt.Errorf("unknown banner fit %q: use %q or %q", o.Mode, Crop, Whole)
	}
	out := image.NewNRGBA(canvas.Bounds())
	draw.Draw(out, out.Bounds(), canvas, image.Point{}, draw.Src)
	return out, rep, nil
}

// Backdrop tuning: the source is shrunk to backdropWidth pixels across and
// enlarged again, which blurs it, and its colours are scaled by
// backdropDim so the art in front stands out.
const (
	backdropWidth = 48
	backdropDim   = 0.6
)

// backdrop fills dst with a blurred, darkened copy of src that covers it.
func backdrop(dst *image.RGBA, src image.Image) {
	db, sb := dst.Bounds(), src.Bounds()
	tw := backdropWidth
	th := max(1, int(math.Round(float64(tw)*float64(db.Dy())/float64(db.Dx()))))
	// The centre of the source, in the canvas's shape.
	scale := math.Max(float64(tw)/float64(sb.Dx()), float64(th)/float64(sb.Dy()))
	cw := clampInt(int(math.Round(float64(tw)/scale)), 1, sb.Dx())
	ch := clampInt(int(math.Round(float64(th)/scale)), 1, sb.Dy())
	part := image.Rect(0, 0, cw, ch).Add(sb.Min).Add(image.Pt((sb.Dx()-cw)/2, (sb.Dy()-ch)/2))
	tiny := image.NewRGBA(image.Rect(0, 0, tw, th))
	draw.ApproxBiLinear.Scale(tiny, tiny.Bounds(), src, part, draw.Src, nil)
	for i := 0; i < len(tiny.Pix); i += 4 {
		// Premultiplied colour: scaling the colour channels darkens it
		// and leaves the alpha as it was.
		for c := 0; c < 3; c++ {
			tiny.Pix[i+c] = uint8(float64(tiny.Pix[i+c]) * backdropDim)
		}
	}
	// A second, slightly larger step keeps the enlargement smooth.
	mid := image.NewRGBA(image.Rect(0, 0, tw*4, th*4))
	draw.CatmullRom.Scale(mid, mid.Bounds(), tiny, tiny.Bounds(), draw.Src, nil)
	draw.CatmullRom.Scale(dst, db, mid, mid.Bounds(), draw.Src, nil)
}

// featherMax is the widest band, in pixels, over which the art fades into
// the fill. The band is never more than a sixth of the art, so the middle
// two thirds are always untouched.
const featherMax = 96

// featherWidth is the fade band for art that is size pixels across.
func featherWidth(size int) int { return min(featherMax, size/6) }

// feather is a mask for art that fades it out towards each edge that has
// fill beside it, so the art has no hard line where the fill starts. An
// edge that touches the canvas's edge is left sharp.
func feather(art, canvas image.Rectangle) *image.Alpha {
	m := image.NewAlpha(art)
	ramp := func(size int, lo, hi bool) []float64 {
		r := make([]float64, size)
		f := featherWidth(size)
		for i := range r {
			r[i] = 1
			d := size // distance to the nearest faded edge
			if lo {
				d = min(d, i)
			}
			if hi {
				d = min(d, size-1-i)
			}
			if d < f {
				t := (float64(d) + 0.5) / float64(f)
				r[i] = t * t * (3 - 2*t)
			}
		}
		return r
	}
	xs := ramp(art.Dx(), art.Min.X > canvas.Min.X, art.Max.X < canvas.Max.X)
	ys := ramp(art.Dy(), art.Min.Y > canvas.Min.Y, art.Max.Y < canvas.Max.Y)
	for y := range ys {
		row := m.Pix[y*m.Stride : y*m.Stride+len(xs)]
		for x := range xs {
			row[x] = uint8(math.Round(xs[x] * ys[y] * 255))
		}
	}
	return m
}

func pct(part, whole int) float64 {
	return math.Round(float64(part)/float64(whole)*1000) / 10
}

func ceilDiv(a, b int) int { return (a + b - 1) / b }

func clampInt(v, lo, hi int) int { return min(max(v, lo), hi) }
