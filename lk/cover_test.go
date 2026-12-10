package lk

import (
	"context"
	"slices"
	"testing"

	"github.com/swiftj/golk/internal/testutil"
)

func TestRes_C_RES_11_Cover(t *testing.T) {
	ctx := context.Background()
	withCover := `{"id":"r1","name":"Candy Kingdom","cover":{"id":"c1","type":"IMAGE","documentId":"d1","data":{"url":"https://assets.example/c.png","origin":[0.5,0.25],"scale":1.5}}}`
	srv := testutil.NewFakeServer(t, testutil.JSON(200, withCover), testutil.JSON(200, `{"id":"r2","name":"Ooo"}`))
	c, _ := newTestClient(t, srv)
	r, err := c.Resources.Get(ctx, "r1")
	if err != nil {
		t.Fatal(err)
	}
	cv := r.Cover
	if cv == nil || cv.ID != "c1" || cv.Type != "IMAGE" || cv.DocumentID != "d1" || cv.URL != "https://assets.example/c.png" ||
		!slices.Equal(cv.Origin, []float64{0.5, 0.25}) || cv.Scale.Or(0) != 1.5 {
		t.Errorf("cover = %#v", cv)
	}
	r, err = c.Resources.Get(ctx, "r2")
	if err != nil {
		t.Fatal(err)
	}
	if r.Cover != nil {
		t.Errorf("no cover sent, got %#v", r.Cover)
	}
}
