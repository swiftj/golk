package markdown

import (
	"strings"
	"testing"

	"github.com/swiftj/golk/lk/blocks"
)

func TestInline_M_INL_04_Icon(t *testing.T) {
	page := listOf(t, `[{"kind":"paragraph","id":"p","content":[{"text":"Loved by "},{"icon":{"name":"fas fa-heart"},"color":"#EC4899"},{"text":" all"}]},`+
		`{"kind":"keyValue","id":"kv","rows":[{"id":"r","key":"Mood","content":[{"icon":{"name":"fas fa-face-smile"},"highlight":"#000000"}]}]}]`)
	md := roundTrip(t, page)
	if hasRaw(md) {
		t.Fatalf("icon rendered as lk-raw:\n%s", md)
	}
	for _, want := range []string{`[]{icon="fas fa-heart" color=#EC4899}`, `[]{icon="fas fa-face-smile" highlight=#000000}`} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown lacks %s:\n%s", want, md)
		}
	}
	// M-TXT-01: an icon adds no visible text.
	if got := blocks.RunsText(page[0].(*blocks.ParagraphBlock).Content); got != "Loved by  all" {
		t.Errorf("plain text = %q", got)
	}
}

func TestInline_M_INL_04_IconParse(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{`[]{icon="fas fa-heart"}`, `[{"icon":{"name":"fas fa-heart"}}]`},
		{`a []{icon=fa-star color=#112233} b`, `[{"text":"a "},{"icon":{"name":"fa-star"},"color":"#112233"},{"text":" b"}]`},
		{`**[]{icon="fas fa-heart"}**`, ""},
		{`[x [y]{icon="fas fa-heart"}](u)`, ""},
		{`[text]{icon="fas fa-heart"}`, ""},
		{`[]{icon=""}`, ""},
		{`[]{icon="fas fa-heart" bold}`, ""},
	} {
		got, err := parse(c.src)
		if c.want == "" {
			if err == nil {
				t.Errorf("%q: accepted: %s", c.src, mustJSON(t, got))
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.src, err)
			continue
		}
		if s := mustJSON(t, got[0].(*blocks.ParagraphBlock).Content); s != c.want {
			t.Errorf("%q:\ngot  %s\nwant %s", c.src, s, c.want)
		}
	}
}

func TestRender_M_OPQ_01_IconWithUnknownFieldIsRaw(t *testing.T) {
	page := listOf(t, `[{"kind":"paragraph","id":"p","content":[{"icon":{"name":"fas fa-heart","size":2}}]}]`)
	md, err := ToMarkdown(page, ToOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !hasRaw(md) {
		t.Errorf("an icon with an unmodelled field must stay lk-raw:\n%s", md)
	}
}

func TestRender_FourColumnLayout(t *testing.T) {
	col := func(id, text string) string {
		return `{"kind":"layoutColumn","id":"` + id + `","width":25,"children":[{"kind":"paragraph","id":"p` + id + `","content":[{"text":"` + text + `"}]}]}`
	}
	page := listOf(t, `[{"kind":"layout","id":"l","children":[`+col("1", "a")+`,`+col("2", "b")+`,`+col("3", "c")+`,`+col("4", "d")+`]}]`)
	if md := roundTrip(t, page); hasRaw(md) {
		t.Errorf("four columns rendered as lk-raw:\n%s", md)
	}
}
