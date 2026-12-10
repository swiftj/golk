//go:build integration

package mcpserver_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/swiftj/golk/internal/sandbox"
)

// TestIntegration_BannerFit_X_TOOL_13 uploads art fitted for the banner
// strip, checks the stored asset has the strip's shape, and sets it as a
// centred banner (X-TOOL-12).
func TestIntegration_BannerFit_X_TOOL_13(t *testing.T) {
	cs, c, ctx := session(t), sandbox.Client(t), sandbox.Ctx(t)
	img := image.NewNRGBA(image.Rect(0, 0, 1600, 900))
	for y := range 900 {
		for x := range 1600 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x / 7), G: uint8(y / 4), B: 0x60, A: 0xff})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "art.png")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	for mode, wantH := range map[string]int{"crop": 400, "whole": 300} {
		up := mustOK(t, cs, "upload_image", map[string]any{"path": path, "name": sandbox.Name("Banner " + mode), "banner_fit": mode})
		id, _ := up.out["asset_id"].(string)
		if id == "" {
			t.Fatalf("upload_image %v", up.out)
		}
		sandbox.CleanupAsset(t, id)
		a, err := c.Assets.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if a.Width != 1920 || a.Height != wantH {
			t.Errorf("%s: the stored asset is %dx%d, want 1920x%d", mode, a.Width, a.Height, wantH)
		}
		if mode != "crop" {
			continue
		}
		res := mustOK(t, cs, "create_resource", map[string]any{"name": sandbox.Name("Banner page"), "banner": map[string]any{"url": a.URL}})
		rid, _ := res.out["resource_id"].(string)
		if rid == "" {
			t.Fatalf("create_resource %v", res.out)
		}
		sandbox.Cleanup(t, rid)
		r, err := c.Resources.Get(ctx, rid)
		if err != nil {
			t.Fatal(err)
		}
		if r.Banner == nil || r.Banner.URL != a.URL || r.Banner.YPosition != 50 || !r.Banner.Enabled {
			t.Errorf("banner %+v, want %s centred at 50", r.Banner, a.URL)
		}
	}
}
