package mcpserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/swiftj/golk/internal/testutil"
)

const (
	mnGods = `{"id":"rG","name":"The Godswords","isHidden":false,"documents":[]}`
	mnRes  = `{"id":"r1","name":"Ooo","isHidden":false,"documents":[{"id":"d1","name":"Main","type":"page","rank":"a","isHidden":false}]}`
	// mnLabelled is how the app stores a mention, and how lk-mcp writes one.
	mnLabelled = `{"mention":{"resourceId":"rG","text":"The Godswords","name":"The Godswords"}}`
)

func mnGone() testutil.Reply { return testutil.APIError(http.StatusNotFound, "NOT_FOUND", "rq1") }

// mnMentions is every mention object in a JSON body, in document order.
func mnMentions(t *testing.T, body []byte) []string {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(string(body)))
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("body %s: %v", body, err)
	}
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			if m, ok := x["mention"]; ok {
				out = append(out, string(mustJSON(m)))
				return
			}
			// Blocks hold their runs in "content" and their blocks in
			// "children", "blocks", "documents" and "rows".
			for _, k := range []string{"documents", "blocks", "content", "children", "rows"} {
				if e, ok := x[k]; ok {
					walk(e)
				}
			}
		}
	}
	walk(v)
	return out
}

// X-TOOL-14: every mention LK Markdown writes is stored with its target's
// current name as its label, whatever form it was written in and wherever
// it sits, because the reader draws the label and nothing else.
func TestMentions_X_TOOL_14_MarkdownFormsGetTheLabel(t *testing.T) {
	want := `{"name":"The Godswords","resourceId":"rG","text":"The Godswords"}`
	for _, tc := range []struct{ name, md string }{
		{"bare", "One of [The Godswords]{mention=rG}, a sword.\n"},
		{"bare, other text in the brackets", "One of [those blades]{mention=rG}.\n"},
		{"empty brackets", "One of []{mention=rG}.\n"},
		{"label", "One of [The Godswords]{mention=rG label}.\n"},
		{"label and name", "One of [The Godswords]{mention=rG label name=\"The Godswords\"}.\n"},
		{"wrong name supplied", "One of [Old Name]{mention=rG label name=\"Old Name\"}.\n"},
		{"table cell", "| Blade |\n| --- |\n| [x]{mention=rG} |\n"},
		{"list item", "- one of [x]{mention=rG}\n"},
		{"blockquote", "> one of [x]{mention=rG}\n"},
		{"callout", ":::callout tone=info\nOne of [x]{mention=rG}.\n:::\n"},
		{"secret", ":::secret\nOne of [x]{mention=rG}.\n:::\n"},
		{"key-value row", ":::keyvalue\n- Blade :: [x]{mention=rG}\n:::\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.lk.Enqueue(wtOK(mnGods), testutil.JSON(http.StatusCreated, wtRes))
			wtMustOK(t, h, "create_resource", map[string]any{"name": "Farslayer", "page_markdown": tc.md})
			reqs := h.lk.Requests()
			if len(reqs) != 2 {
				t.Fatalf("requests %+v", reqs)
			}
			wtReq(t, reqs[0], http.MethodGet, wtPath+"/rG", "", "")
			if got := mnMentions(t, reqs[1].Body); !reflect.DeepEqual(got, []string{want}) {
				t.Errorf("mentions written %v, want [%s]", got, want)
			}
		})
	}
}

// X-TOOL-14: a mention whose id names no resource fails the write, with
// the id and the line, and sends nothing.
func TestMentions_X_TOOL_14_UnknownIDFailsClosed(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(mnGone())
	got := wtMustFail(t, h, "create_resource", map[string]any{"name": "Farslayer",
		"page_markdown": "First line.\n\nOne of [The Godswords]{mention=rX}.\n"}, "mention=rX names no resource")
	if !strings.Contains(got, "line 3") {
		t.Errorf("error does not name the line: %s", got)
	}
	if len(h.writes()) != 0 {
		t.Errorf("writes %+v", h.writes())
	}
}

// X-TOOL-14: names are read once per call. The same id written three
// times is read once, and many ids are read with one listing.
func TestMentions_X_TOOL_14_NamesAreReadOnce(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(mnGods), testutil.JSON(http.StatusCreated, wtRes))
	wtMustOK(t, h, "create_resource", map[string]any{"name": "Farslayer",
		"page_markdown": "[a]{mention=rG} and [b]{mention=rG}.\n\nAnd [c]{mention=rG}.\n"})
	if n := len(h.lk.Requests()); n != 2 {
		t.Errorf("%d requests for three mentions of one entry, want 2", n)
	}

	var md, list []string
	for i := range 40 {
		id := fmt.Sprintf("e%d", i%8)
		md = append(md, fmt.Sprintf("[x]{mention=%s}", id))
		if i < 8 {
			list = append(list, fmt.Sprintf(`{"id":%q,"name":"Entry %d","documents":[]}`, id, i))
		}
	}
	h = newHarness(t)
	h.lk.Enqueue(wtOK(`{"data":[`+strings.Join(list, ",")+`],"hasMore":false}`), testutil.JSON(http.StatusCreated, wtRes))
	wtMustOK(t, h, "create_resource", map[string]any{"name": "Index", "page_markdown": strings.Join(md, " ") + "\n"})
	reqs := h.lk.Requests()
	if len(reqs) != 2 {
		t.Fatalf("%d requests for 40 mentions of 8 entries, want 2 (one listing, one write)", len(reqs))
	}
	wtReq(t, reqs[0], http.MethodGet, wtPath, "limit=100", "")
	got := mnMentions(t, reqs[1].Body)
	if len(got) != 40 || got[9] != `{"name":"Entry 1","resourceId":"e1","text":"Entry 1"}` {
		t.Errorf("mentions written: %d, the tenth %s", len(got), got[min(9, len(got)-1)])
	}
}

// X-TOOL-14: a page read with read_page and written back unchanged with
// edit_page is the same document, and needs no name lookups.
func TestMentions_X_TOOL_14_RoundTripIsLossless(t *testing.T) {
	const blocks = `[{"kind":"paragraph","id":"p1","content":[{"text":"One of "},` + mnLabelled + `,{"text":", a sword."}]},
{"kind":"secret","id":"s1","children":[{"kind":"paragraph","id":"p2","content":[` + mnLabelled + `]}]}]`
	page := `{"id":"d1","version":"v7","schema":1,"text":"","blocks":` + blocks + `}`
	h := newHarness(t)
	h.lk.Enqueue(wtOK(mnRes), wtOK(page))
	// read_page's text is a header line, a blank line, then the Markdown.
	_, md, ok := strings.Cut(wtMustOK(t, h, "read_page", map[string]any{"resource_id": "r1"}), "\n\n")
	if !ok || !strings.Contains(md, `[The Godswords]{mention=rG label name="The Godswords"}`) {
		t.Fatalf("read_page does not write the explicit label form: %s", md)
	}

	h = newHarness(t)
	h.lk.Enqueue(wtOK(mnRes), wtOK(page), wtOK(wtBlocksV8))
	wtMustOK(t, h, "edit_page", map[string]any{"resource_id": "r1", "base_version": "v7", "markdown": md})
	reqs := h.lk.Requests()
	if len(reqs) != 3 {
		t.Fatalf("%d requests, want 3 (no name lookups): %+v", len(reqs), reqs)
	}
	wtReq(t, reqs[2], http.MethodPut, wtPath+"/r1/docs/d1/blocks", "", `{"blocks":`+blocks+`}`)
}

// X-TOOL-14: edit_page also labels a mention that was already on the page
// without a label, in a block the edit did not touch.
func TestMentions_X_TOOL_14_EditPageHealsKeptBlocks(t *testing.T) {
	page := `{"id":"d1","version":"v7","schema":1,"text":"","blocks":[
{"kind":"paragraph","id":"p1","content":[{"text":"One of "},{"mention":{"resourceId":"rG","name":"The Godswords"}}]}]}`
	h := newHarness(t)
	h.lk.Enqueue(wtOK(mnRes), wtOK(page), wtOK(mnGods), wtOK(wtBlocksV8))
	wtMustOK(t, h, "edit_page", map[string]any{"resource_id": "r1", "base_version": "v7",
		"markdown": "One of [The Godswords]{mention=rG}\n\nA new line.\n"})
	w := h.writes()
	if len(w) != 1 {
		t.Fatalf("writes %+v", w)
	}
	wtReq(t, w[0], http.MethodPut, wtPath+"/r1/docs/d1/blocks", "", `{"blocks":[
{"kind":"paragraph","id":"p1","content":[{"text":"One of "},`+mnLabelled+`]},
{"kind":"paragraph","content":[{"text":"A new line."}]}]}`)
}

// X-TOOL-14: a row value is labelled like a page.
func TestMentions_X_TOOL_14_SetRow(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(mnGods), wtOK(rowList), wtOK(wtRes), wtOK(wtPropKV), wtOK(rowReply))
	wtMustOK(t, h, "set_row", map[string]any{"resource_id": "r1", "property_id": "q2", "key": "Blade", "value": "[x]{mention=rG}"})
	w := h.writes()
	if len(w) != 1 {
		t.Fatalf("writes %+v", w)
	}
	if got := mnMentions(t, w[0].Body); !reflect.DeepEqual(got, []string{`{"name":"The Godswords","resourceId":"rG","text":"The Godswords"}`}) {
		t.Errorf("mentions written %v", got)
	}
}
