package bannerfit

import (
	"errors"
	"image"
	"image/color"
	"math"
	"testing"
)

// quadrants is a w by h image whose four quarters are red, green, blue and
// yellow (top-left, top-right, bottom-left, bottom-right).
func quadrants(w, h int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{A: 255}
			switch {
			case x < w/2 && y < h/2:
				c.R = 255
			case y < h/2:
				c.G = 255
			case x < w/2:
				c.B = 255
			default:
				c.R, c.G = 255, 255
			}
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

func near(a, b color.NRGBA) bool {
	d := func(x, y uint8) bool { return math.Abs(float64(x)-float64(y)) <= 40 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && d(a.A, b.A)
}

var (
	red    = color.NRGBA{R: 255, A: 255}
	green  = color.NRGBA{G: 255, A: 255}
	blue   = color.NRGBA{B: 255, A: 255}
	yellow = color.NRGBA{R: 255, G: 255, A: 255}
)

func TestFit_CanvasSizes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		w, h   int
		mode   Mode
		wantH  int
		wantOK bool
	}{
		{"16:9 crop", 1920, 1080, Crop, Height, true},
		{"16:9 whole", 1920, 1080, Whole, Height, true},
		{"square crop", 1024, 1024, Crop, Height, true},
		{"square whole", 1024, 1024, Whole, Height, true},
		{"tall crop", 1000, 3000, Crop, Height, true},
		{"tall whole", 600, 1800, Whole, Height, true},
		{"very wide crop", 4000, 400, Crop, Height, true},
		{"very wide whole", 4000, 400, Whole, Height, true},
		{"already the canvas", Width, Height, Crop, Height, true},
		{"half the canvas", Width / 2, Height / 2, Crop, Height, true},
		{"too narrow to crop", 959, 1000, Crop, 0, false},
		{"too short to crop", 3000, 299, Crop, 0, false},
		{"too small whole", 400, 149, Whole, 0, false},
		{"short but wide whole", 960, 100, Whole, Height, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, rep, err := Fit(quadrants(tc.w, tc.h), Options{Mode: tc.mode, FocusX: 50, FocusY: 50})
			if !tc.wantOK {
				if !errors.Is(err, ErrTooSmall) {
					t.Fatalf("err = %v, want ErrTooSmall", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, want := out.Bounds(), image.Rect(0, 0, Width, tc.wantH); got != want {
				t.Errorf("bounds %v, want %v", got, want)
			}
			if rep.Width != Width || rep.Height != tc.wantH || rep.SourceWidth != tc.w || rep.SourceHeight != tc.h {
				t.Errorf("report %+v", rep)
			}
		})
	}
}

func TestFit_Errors(t *testing.T) {
	src := quadrants(2000, 1000)
	if _, _, err := Fit(src, Options{Mode: "stretch"}); err == nil {
		t.Error("unknown mode accepted")
	}
	for _, f := range [][2]float64{{-1, 50}, {50, 101}, {math.NaN(), 50}, {50, math.Inf(1)}} {
		if _, _, err := Fit(src, Options{Mode: Crop, FocusX: f[0], FocusY: f[1]}); err == nil {
			t.Errorf("focus %v accepted", f)
		}
	}
	if _, _, err := Fit(image.NewNRGBA(image.Rectangle{}), Options{Mode: Crop}); err == nil {
		t.Error("empty image accepted")
	}
}

// A tall source cropped to 3.2:1 keeps its full width and a quarter of its
// height; the focus decides which rows.
func TestFit_CropFocusAndReport(t *testing.T) {
	src := quadrants(1920, 2400) // crop keeps 1920x600
	for _, tc := range []struct {
		name            string
		fy              float64
		cutTop, cutBot  float64
		topLeft, botLft color.NRGBA
	}{
		{"centre", 50, 37.5, 37.5, red, blue},
		{"top", 0, 0, 75, red, red},
		{"bottom", 100, 75, 0, blue, blue},
		{"upper", 25, 12.5, 62.5, red, red},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, rep, err := Fit(src, Options{Mode: Crop, FocusX: 50, FocusY: tc.fy})
			if err != nil {
				t.Fatal(err)
			}
			if rep.CutLeft != 0 || rep.CutRight != 0 || rep.CutTop != tc.cutTop || rep.CutBottom != tc.cutBot {
				t.Errorf("cuts L%g R%g T%g B%g, want T%g B%g", rep.CutLeft, rep.CutRight, rep.CutTop, rep.CutBottom, tc.cutTop, tc.cutBot)
			}
			if got := out.NRGBAAt(10, 10); !near(got, tc.topLeft) {
				t.Errorf("top-left %v, want %v", got, tc.topLeft)
			}
			if got := out.NRGBAAt(10, Height-10); !near(got, tc.botLft) {
				t.Errorf("bottom-left %v, want %v", got, tc.botLft)
			}
			if got := out.NRGBAAt(Width-10, 10); !near(got, map[color.NRGBA]color.NRGBA{red: green, blue: yellow}[tc.topLeft]) {
				t.Errorf("top-right %v", got)
			}
		})
	}
	// A tall source loses its sides instead; focus_x picks the columns.
	tall := quadrants(6000, 400)
	out, rep, err := Fit(tall, Options{Mode: Crop, FocusX: 100, FocusY: 50})
	if err != nil {
		t.Fatal(err)
	}
	if rep.CutLeft != 78.7 || rep.CutRight != 0 || rep.CutTop != 0 || rep.CutBottom != 0 {
		t.Errorf("cuts %+v", rep)
	}
	if got := out.NRGBAAt(10, 10); !near(got, green) {
		t.Errorf("focus_x 100 shows %v at the left, want green", got)
	}
}

// Whole keeps every part of the source on the canvas: the four quadrant
// colours all appear inside the art rectangle, and the sides are a darker
// fill.
func TestFit_WholeKeepsEverything(t *testing.T) {
	out, rep, err := Fit(quadrants(1600, 900), Options{Mode: Whole})
	if err != nil {
		t.Fatal(err)
	}
	if rep.CutLeft+rep.CutRight+rep.CutTop+rep.CutBottom != 0 {
		t.Errorf("whole reports cuts: %+v", rep)
	}
	if want := image.Rect(426, 0, 1493, 600); rep.Art != want { // 1600x900 at 2/3 scale is 1067x600
		t.Fatalf("art %v, want %v", rep.Art, want)
	}
	a := rep.Art
	in := featherWidth(a.Dx()) + 4 // past the band that fades into the fill
	for _, c := range []struct {
		x, y int
		want color.NRGBA
	}{
		{a.Min.X + in, a.Min.Y + 4, red}, {a.Max.X - 1 - in, a.Min.Y + 4, green},
		{a.Min.X + in, a.Max.Y - 5, blue}, {a.Max.X - 1 - in, a.Max.Y - 5, yellow},
	} {
		if got := out.NRGBAAt(c.x, c.y); !near(got, c.want) {
			t.Errorf("(%d,%d) = %v, want %v", c.x, c.y, got, c.want)
		}
	}
	// The fill is opaque and darker than the art's brightest colour.
	for _, x := range []int{5, 300, Width - 300, Width - 5} {
		got := out.NRGBAAt(x, 150)
		if got.A != 255 {
			t.Errorf("fill at x=%d has alpha %d", x, got.A)
		}
		if int(got.R)+int(got.G)+int(got.B) > 400 {
			t.Errorf("fill at x=%d is not darkened: %v", x, got)
		}
	}
	// The art fades into the fill: across the seam no two neighbouring
	// pixels differ much, where a hard edge would jump by the whole
	// difference between the art and the fill.
	for _, y := range []int{4, 150, 450, Height - 5} {
		for x := a.Min.X - 8; x < a.Min.X+featherWidth(a.Dx())+8; x++ {
			p, q := out.NRGBAAt(x, y), out.NRGBAAt(x+1, y)
			if d := absDiff(p.R, q.R) + absDiff(p.G, q.G) + absDiff(p.B, q.B); d > 24 {
				t.Fatalf("hard edge at (%d,%d): %v then %v", x, y, p, q)
			}
		}
	}
	// A source already in the canvas's shape has no fill to draw.
	_, rep, err = Fit(quadrants(Width*2, Height*2), Options{Mode: Whole})
	if err != nil || rep.Art != image.Rect(0, 0, Width, Height) {
		t.Errorf("exact shape: art %v, err %v", rep.Art, err)
	}
}

func TestFit_TransparencySurvives(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2000, 1000))
	for y := range 1000 {
		for x := range 2000 {
			if x >= 1000 {
				src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 40, B: 40, A: 255})
			}
		}
	}
	for _, mode := range []Mode{Crop, Whole} {
		out, rep, err := Fit(src, Options{Mode: mode, FocusX: 50, FocusY: 50})
		if err != nil {
			t.Fatal(err)
		}
		a := rep.Art
		if got := out.NRGBAAt(a.Min.X+a.Dx()/4, a.Min.Y+a.Dy()/2); got.A != 0 {
			t.Errorf("%s: transparent half has alpha %d", mode, got.A)
		}
		if got := out.NRGBAAt(a.Min.X+3*a.Dx()/4, a.Min.Y+a.Dy()/2); !near(got, color.NRGBA{R: 200, G: 40, B: 40, A: 255}) {
			t.Errorf("%s: opaque half is %v", mode, got)
		}
	}
}

// A source whose bounds don't start at the origin is read from its own
// bounds.
func TestFit_OffsetBounds(t *testing.T) {
	base := quadrants(4000, 2000)
	sub := base.SubImage(image.Rect(2000, 0, 4000, 1000)).(*image.NRGBA) // all green
	for _, mode := range []Mode{Crop, Whole} {
		out, rep, err := Fit(sub, Options{Mode: mode, FocusX: 50, FocusY: 50})
		if err != nil {
			t.Fatal(err)
		}
		c := rep.Art.Min.Add(image.Pt(rep.Art.Dx()/2, rep.Art.Dy()/2))
		if got := out.NRGBAAt(c.X, c.Y); !near(got, green) {
			t.Errorf("%s: centre %v, want green", mode, got)
		}
	}
}

func FuzzFit(f *testing.F) {
	f.Add(uint16(64), uint16(36), uint8(0), 50.0, 50.0, uint8(96), uint8(20))
	f.Add(uint16(1), uint16(1), uint8(1), 0.0, 100.0, uint8(1), uint8(1))
	f.Add(uint16(300), uint16(2), uint8(1), 50.0, 50.0, uint8(64), uint8(10))
	f.Fuzz(func(t *testing.T, sw, sh uint16, mode uint8, fx, fy float64, cw, ch uint8) {
		w, h := int(sw%400)+1, int(sh%400)+1
		o := Options{Mode: []Mode{Crop, Whole, "other"}[mode%3], FocusX: fx, FocusY: fy}
		canvasW, canvasH := int(cw)+1, int(ch)+1
		out, rep, err := fit(quadrants(w, h), o, canvasW, canvasH)
		if err != nil {
			return
		}
		if out.Bounds() != image.Rect(0, 0, canvasW, canvasH) {
			t.Fatalf("bounds %v for canvas %dx%d", out.Bounds(), canvasW, canvasH)
		}
		if !rep.Art.In(out.Bounds()) || rep.Art.Empty() {
			t.Fatalf("art %v outside canvas %v", rep.Art, out.Bounds())
		}
		for _, c := range []float64{rep.CutLeft, rep.CutRight, rep.CutTop, rep.CutBottom} {
			if c < 0 || c > 100 {
				t.Fatalf("cut %g out of range: %+v", c, rep)
			}
		}
	})
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}
