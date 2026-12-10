package mcpserver

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/color/palette"
	"image/gif"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/deepteams/webp"
	"github.com/swiftj/golk/internal/bannerfit"
	"github.com/swiftj/golk/internal/testutil"
)

// bfImage is a w by h image, red on its top half and blue below.
func bfImage(w, h int) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		c := color.NRGBA{R: 220, A: 255}
		if y >= h/2 {
			c = color.NRGBA{B: 220, A: 255}
		}
		for x := range w {
			m.SetNRGBA(x, y, c)
		}
	}
	return m
}

func bfPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, bfImage(w, h)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// bfEnqueueUpload queues the three answers of an image upload.
func bfEnqueueUpload(h *harness) {
	up, _ := json.Marshal(map[string]any{"uploadKey": "k1", "uploadUrl": h.lk.URL + "/bucket/k1?sig=abc", "method": "PUT",
		"headers": map[string]string{"content-type": "image/webp"}, "expiresAt": "2026-01-02T03:14:05Z"})
	h.lk.Enqueue(wtOK(string(up)), wtOK(""),
		testutil.JSON(http.StatusCreated, `{"id":"a1","name":"Banner","type":"IMAGE","isHidden":false,"url":"https://assets.example/b.webp","width":1920,"height":600,"createdAt":"2026-01-02T03:04:05Z"}`))
}

// X-TOOL-13: with banner_fit, upload_image uploads the image reshaped for
// the banner strip as WebP, and says what was cut.
func TestUploadImage_X_TOOL_13_BannerFit(t *testing.T) {
	for _, tc := range []struct {
		mode     string
		args     map[string]any
		wantH    int
		wantText string
		top      color.NRGBA
	}{
		{"crop", nil, bannerfit.Height, "cut 20% from the top, 20% from the bottom.", color.NRGBA{R: 220, A: 255}},
		{"crop", map[string]any{"focus_y": 100.0}, bannerfit.Height, "cut 40% from the top.", color.NRGBA{R: 220, A: 255}},
		{"whole", nil, bannerfit.Height, "all of it is kept, 1152x600 in the middle, over a blurred fill.", color.NRGBA{R: 220, A: 255}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			h := newHarness(t)
			bfEnqueueUpload(h)
			args := map[string]any{"path": wtFile(t, "art.png", bfPNG(t, 1920, 1000)), "name": "Banner", "banner_fit": tc.mode}
			for k, v := range tc.args {
				args[k] = v
			}
			r := h.call("upload_image", args)
			if r.IsError {
				t.Fatal(text(r))
			}
			w := h.writes()
			if len(w) != 3 {
				t.Fatalf("writes %+v", w)
			}
			var req struct {
				ContentType   string `json:"contentType"`
				ContentLength int    `json:"contentLength"`
			}
			if err := json.Unmarshal(w[0].Body, &req); err != nil {
				t.Fatal(err)
			}
			if req.ContentType != "image/webp" || req.ContentLength != len(w[1].Body) {
				t.Errorf("upload request %+v for a %d byte body", req, len(w[1].Body))
			}
			if got := http.DetectContentType(w[1].Body); got != "image/webp" {
				t.Fatalf("stored bytes are %s", got)
			}
			img, err := webp.Decode(bytes.NewReader(w[1].Body))
			if err != nil {
				t.Fatal(err)
			}
			if got, want := img.Bounds(), image.Rect(0, 0, bannerfit.Width, tc.wantH); got != want {
				t.Fatalf("stored image is %v, want %v", got, want)
			}
			cr, cg, cb, _ := img.At(bannerfit.Width/2, 5).RGBA()
			if got := (color.NRGBA{R: uint8(cr >> 8), G: uint8(cg >> 8), B: uint8(cb >> 8), A: 255}); absDiff(got.R, tc.top.R) > 30 || absDiff(got.B, tc.top.B) > 30 {
				t.Errorf("top centre %v, want about %v", got, tc.top)
			}
			var out UploadImageOut
			structured(t, r, &out)
			if out.Fitted == nil || string(out.Fitted.Mode) != tc.mode || out.Fitted.Width != bannerfit.Width || out.Fitted.Height != tc.wantH ||
				out.Fitted.SourceWidth != 1920 || out.Fitted.SourceHeight != 1000 {
				t.Errorf("fitted %+v", out.Fitted)
			}
			if out.ContentType != "image/webp" || out.Bytes != len(w[1].Body) {
				t.Errorf("out %+v", out)
			}
			got := text(r)
			if !strings.Contains(got, tc.wantText) || !strings.Contains(got, "y_position: 50") {
				t.Errorf("text %q lacks %q", got, tc.wantText)
			}
		})
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

// The reply names the ideal size when the art is another shape, and not
// when it already has it.
func TestUploadImage_X_TOOL_13_SaysTheIdealSize(t *testing.T) {
	const hint = "Art made at 1920x600 (3.2:1) needs no fill and loses nothing."
	for _, tc := range []struct {
		name string
		w, h int
		mode string
		want bool
	}{
		{"whole with fill", 1920, 1000, "whole", true},
		{"crop with cuts", 1920, 1000, "crop", true},
		{"whole, ideal shape", 1920, 600, "whole", false},
		{"crop, ideal shape", 3840, 1200, "crop", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			got := wtMustOK(t, h, "upload_image", map[string]any{"path": wtFile(t, "art.png", bfPNG(t, tc.w, tc.h)), "name": "Banner", "banner_fit": tc.mode, "dry_run": true})
			if strings.Contains(got, hint) != tc.want {
				t.Errorf("hint present = %v, want %v, in %q", !tc.want, tc.want, got)
			}
		})
	}
}

// A dry run fits the image and reports it without sending anything.
func TestUploadImage_X_TOOL_13_DryRunSendsNothing(t *testing.T) {
	h := newHarness(t)
	got := wtMustOK(t, h, "upload_image", map[string]any{"path": wtFile(t, "art.png", bfPNG(t, 1920, 1000)), "name": "Banner", "banner_fit": "crop", "dry_run": true})
	for _, want := range []string{"Dry run", "image/webp", "crop, 1920x600", "cut 20% from the top, 20% from the bottom.", "Nothing was written."} {
		if !strings.Contains(got, want) {
			t.Errorf("text %q lacks %q", got, want)
		}
	}
	if n := len(h.writes()); n != 0 {
		t.Errorf("%d writes on a dry run", n)
	}
}

// A WebP source is read too, and one already in the strip's shape loses
// nothing.
func TestUploadImage_X_TOOL_13_WebPSource(t *testing.T) {
	var src bytes.Buffer
	if err := webp.Encode(&src, bfImage(bannerfit.Width, bannerfit.Height), webp.DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t)
	got := wtMustOK(t, h, "upload_image", map[string]any{"path": wtFile(t, "art.webp", src.Bytes()), "name": "Banner", "banner_fit": "crop", "dry_run": true})
	if !strings.Contains(got, "nothing was cut.") {
		t.Errorf("text %q", got)
	}
}

func TestUploadImage_X_TOOL_13_Refusals(t *testing.T) {
	var anim bytes.Buffer
	frame := image.NewPaletted(image.Rect(0, 0, 1000, 400), palette.Plan9)
	if err := gif.EncodeAll(&anim, &gif.GIF{Image: []*image.Paletted{frame, frame}, Delay: []int{10, 10}}); err != nil {
		t.Fatal(err)
	}
	good := bfPNG(t, 1920, 1000)
	for _, tc := range []struct {
		name string
		file []byte
		ext  string
		args map[string]any
		want string
	}{
		{"animated gif", anim.Bytes(), "gif", map[string]any{"banner_fit": "crop"}, "animated"},
		{"too small", bfPNG(t, 600, 300), "png", map[string]any{"banner_fit": "crop"}, "too small for a banner"},
		{"too small whole", bfPNG(t, 200, 100), "png", map[string]any{"banner_fit": "whole"}, "too small for a banner"},
		{"unknown mode", good, "png", map[string]any{"banner_fit": "stretch"}, `banner_fit is "crop" or "whole"`},
		{"focus without fit", good, "png", map[string]any{"focus_x": 20.0}, "only apply with banner_fit"},
		{"focus out of range", good, "png", map[string]any{"banner_fit": "crop", "focus_y": 140.0}, "percentages from 0 to 100"},
		{"not decodable", wtPNG, "png", map[string]any{"banner_fit": "crop"}, "can't read the image to fit it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			args := map[string]any{"path": wtFile(t, "art."+tc.ext, tc.file), "name": "Banner"}
			for k, v := range tc.args {
				args[k] = v
			}
			wtMustFail(t, h, "upload_image", args, tc.want)
			if n := len(h.writes()); n != 0 {
				t.Errorf("%d writes after a refusal", n)
			}
		})
	}
}
