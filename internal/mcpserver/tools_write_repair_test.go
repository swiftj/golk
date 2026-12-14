package mcpserver

import (
	"net/http"
	"strings"
	"testing"

	"github.com/swiftj/golk/internal/testutil"
)

// rpBlocks is a page with a mix of mentions: one labelled, two of rG
// without a label (one in a secret), one of rX, whose entry is gone, and
// one of rE in a key-value row. godswords and echo are the JSON put where
// the rG and rE mentions get their label.
func rpBlocks(godswords, echo string) string {
	return `[
{"kind":"paragraph","id":"p1","content":[{"text":"Kept: "},{"mention":{"resourceId":"rA","text":"Alpha","name":"Alpha"}},{"text":".","bold":true}]},
{"kind":"paragraph","id":"p2","content":[{"text":"One of "},{"mention":{"resourceId":"rG"` + godswords + `,"name":"The Godswords"},"color":"#EC4899"},{"text":"."}]},
{"kind":"secret","id":"s1","children":[{"kind":"paragraph","id":"p3","content":[{"text":"DM only: "},{"mention":{"resourceId":"rG"` + godswords + `,"name":"The Godswords"}}]}]},
{"kind":"paragraph","id":"p4","content":[{"text":"Lost: "},{"mention":{"resourceId":"rX"}}]},
{"kind":"keyValue","id":"k1","rows":[{"id":"w1","key":"Ally","content":[{"mention":{"resourceId":"rE"` + echo + `,"name":"Echo"}}]}]},
{"kind":"unsupported","id":"u1"}]`
}

func rpPage(version string) string {
	return `{"id":"d1","version":"` + version + `","schema":1,"text":"","blocks":` + rpBlocks("", `,"text":""`) + `}`
}

const (
	rpEcho = `{"id":"rE","name":"Echo","isHidden":false,"documents":[]}`
	// The labels a repair adds.
	rpGods  = `,"text":"The Godswords"`
	rpEchoT = `,"text":"Echo"`
)

// X-TOOL-15: a dry run reports what a repair would label and which ids
// have no entry, and writes nothing.
func TestRepairMentions_X_TOOL_15_DryRun(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(mnRes), wtOK(rpPage("v7")), wtOK(mnGods), mnGone(), wtOK(rpEcho))
	r := h.call("repair_mentions", map[string]any{"resource_id": "r1", "dry_run": true})
	if r.IsError {
		t.Fatal(text(r))
	}
	got := text(r)
	for _, want := range []string{"Dry run: would label 3 mention(s) on 1 of 1 page(s) checked.", `"Ooo", page "Main" (r1/d1): 3 to label`,
		"target gone for mention id(s) rX", "Nothing was written."} {
		if !strings.Contains(got, want) {
			t.Errorf("text lacks %q: %s", want, got)
		}
	}
	var out RepairMentionsOut
	structured(t, r, &out)
	if !out.DryRun || out.Fixed != 3 || out.PagesChecked != 1 || len(out.Pages) != 1 ||
		out.Pages[0].Fixed != 3 || len(out.Pages[0].Unresolved) != 1 || out.Pages[0].Unresolved[0] != "rX" {
		t.Errorf("structured %+v", out)
	}
	if len(h.writes()) != 0 {
		t.Errorf("writes on a dry run: %+v", h.writes())
	}
}

// X-TOOL-15: a repair writes the page back with a label on each
// unlabelled mention, in a secret too, and changes nothing else. It sends
// If-Match, and the guard checks the visible page.
func TestRepairMentions_X_TOOL_15_WritesOnlyLabels(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(mnRes), wtOK(rpPage("v7")), wtOK(mnGods), mnGone(), wtOK(rpEcho), wtOK(wtBlocksV8))
	got := wtMustOK(t, h, "repair_mentions", map[string]any{"resource_id": "r1"})
	for _, want := range []string{"Labelled 3 mention(s) on 1 of 1 page(s) checked.", "labelled 3, new version v8", "mention id(s) rX"} {
		if !strings.Contains(got, want) {
			t.Errorf("text lacks %q: %s", want, got)
		}
	}
	w := h.writes()
	if len(w) != 1 {
		t.Fatalf("writes %+v", w)
	}
	wtReq(t, w[0], http.MethodPut, wtPath+"/r1/docs/d1/blocks", "", `{"blocks":`+rpBlocks(rpGods, rpEchoT)+`}`)
	if got := w[0].Header.Get("If-Match"); got != `"v7"` && got != "v7" {
		t.Errorf("If-Match = %q", got)
	}
	if len(h.guard.checked) != 1 {
		t.Errorf("guard checked %v", h.guard.checked)
	}
}

// X-TOOL-15: a page that changes under the repair is read again and
// written once more, with the new version.
func TestRepairMentions_X_TOOL_15_RetriesOnceOnAVersionConflict(t *testing.T) {
	conflict := testutil.APIError(http.StatusPreconditionFailed, "VERSION_MISMATCH", "rq2")
	h := newHarness(t)
	h.lk.Enqueue(wtOK(mnRes), wtOK(rpPage("v7")), wtOK(mnGods), mnGone(), wtOK(rpEcho), conflict, wtOK(rpPage("v9")), wtOK(wtBlocksV8))
	wtMustOK(t, h, "repair_mentions", map[string]any{"resource_id": "r1"})
	w := h.writes()
	if len(w) != 2 {
		t.Fatalf("writes %+v", w)
	}
	if got := w[1].Header.Get("If-Match"); got != `"v9"` && got != "v9" {
		t.Errorf("second If-Match = %q", got)
	}

	h = newHarness(t)
	h.lk.Enqueue(wtOK(mnRes), wtOK(rpPage("v7")), wtOK(mnGods), mnGone(), wtOK(rpEcho), conflict, wtOK(rpPage("v9")), conflict)
	wtMustFail(t, h, "repair_mentions", map[string]any{"resource_id": "r1"}, "changed twice")
}

// X-TOOL-15: a page with nothing to repair is not written.
func TestRepairMentions_X_TOOL_15_NothingToDo(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(mnRes), wtOK(`{"id":"d1","version":"v7","schema":1,"text":"","blocks":[{"kind":"paragraph","id":"p1","content":[`+mnLabelled+`]}]}`))
	got := wtMustOK(t, h, "repair_mentions", map[string]any{"resource_id": "r1"})
	if !strings.Contains(got, "Labelled 0 mention(s) on 0 of 1 page(s) checked.") || len(h.lk.Requests()) != 2 {
		t.Errorf("text %q, %d requests", got, len(h.lk.Requests()))
	}
}

const rpList = `{"data":[
{"id":"r1","name":"Ooo","isHidden":false,"documents":[{"id":"d1","name":"Main","type":"page"},{"id":"m1","name":"Map","type":"map"}]},
{"id":"rH","name":"Vault","isHidden":true,"documents":[{"id":"d5","name":"Main","type":"page"}]},
{"id":"rG","name":"The Godswords","isHidden":false,"documents":[]},
{"id":"rE","name":"Echo","isHidden":false,"documents":[]}],"hasMore":false}`

// X-TOOL-15: all checks every page, hidden ones included, takes names
// from one listing, and is a dry run unless confirm is true.
func TestRepairMentions_X_TOOL_15_AllNeedsConfirm(t *testing.T) {
	hidden := `{"id":"d5","version":"h3","schema":1,"text":"","blocks":[{"kind":"paragraph","id":"p9","content":[{"mention":{"resourceId":"rG","name":"The Godswords"}}]}]}`
	h := newHarness(t)
	h.lk.Enqueue(wtOK(rpList), wtOK(rpPage("v7")), mnGone(), wtOK(hidden))
	r := h.call("repair_mentions", map[string]any{"all": true})
	if r.IsError {
		t.Fatal(text(r))
	}
	got := text(r)
	for _, want := range []string{"Dry run: would label 4 mention(s) on 2 of 2 page(s) checked.", `"Vault", page "Main" (rH/d5), hidden: 1 to label`,
		"Nothing was written: with all, pass confirm: true to write."} {
		if !strings.Contains(got, want) {
			t.Errorf("text lacks %q: %s", want, got)
		}
	}
	if len(h.writes()) != 0 {
		t.Errorf("all without confirm wrote: %+v", h.writes())
	}

	// With confirm both pages are written. The visible page's resource is
	// read to learn whether its document is hidden, then checked; the
	// hidden resource's page is not.
	h = newHarness(t)
	h.lk.Enqueue(wtOK(rpList), wtOK(rpPage("v7")), mnGone(), wtOK(mnRes), wtOK(wtBlocksV8), wtOK(hidden), wtOK(wtBlocksV8))
	got = wtMustOK(t, h, "repair_mentions", map[string]any{"all": true, "confirm": true})
	if !strings.Contains(got, "Labelled 4 mention(s) on 2 of 2 page(s) checked.") {
		t.Errorf("text %q", got)
	}
	w := h.writes()
	if len(w) != 2 {
		t.Fatalf("writes %+v", w)
	}
	wtReq(t, w[1], http.MethodPut, wtPath+"/rH/docs/d5/blocks", "", `{"blocks":[{"kind":"paragraph","id":"p9","content":[`+mnLabelled+`]}]}`)
	if got := w[1].Header.Get("If-Match"); got != `"h3"` && got != "h3" {
		t.Errorf("If-Match = %q", got)
	}
	if len(h.guard.checked) != 1 {
		t.Errorf("guard checked %d value(s), want only the visible page", len(h.guard.checked))
	}
}

// X-TOOL-15: all checks a limited number of pages a call and says where
// to continue.
func TestRepairMentions_X_TOOL_15_AllPages(t *testing.T) {
	clean := `{"id":"d1","version":"v7","schema":1,"text":"","blocks":[]}`
	h := newHarness(t)
	h.lk.Enqueue(wtOK(rpList), wtOK(clean))
	r := h.call("repair_mentions", map[string]any{"all": true, "limit": 1})
	var out RepairMentionsOut
	structured(t, r, &out)
	if out.NextAfter != "r1" || out.PagesChecked != 1 || !strings.Contains(text(r), `call again with after "r1"`) {
		t.Errorf("structured %+v, text %s", out, text(r))
	}
	h = newHarness(t)
	h.lk.Enqueue(wtOK(rpList), wtOK(clean))
	var rest RepairMentionsOut
	structured(t, h.call("repair_mentions", map[string]any{"all": true, "limit": 1, "after": "r1"}), &rest)
	if rest.NextAfter != "" || rest.PagesChecked != 1 {
		t.Errorf("second call %+v", rest)
	}
	wtReq(t, h.lk.Requests()[1], http.MethodGet, wtPath+"/rH/docs/d5/blocks", "", "")
}

func TestRepairMentions_X_TOOL_15_Arguments(t *testing.T) {
	for _, tc := range []struct {
		args map[string]any
		want string
	}{
		{map[string]any{}, "give resource_id for one entry, or all: true"},
		{map[string]any{"resource_id": "r1", "all": true}, "give resource_id for one entry, or all: true"},
		{map[string]any{"resource_id": "r1", "confirm": true}, "only apply with all"},
		{map[string]any{"all": true, "limit": 301}, "limit is 1 to 300"},
	} {
		h := newHarness(t)
		wtMustFail(t, h, "repair_mentions", tc.args, tc.want)
		if len(h.lk.Requests()) != 0 {
			t.Errorf("%v sent requests", tc.args)
		}
	}
}

// X-GUARD-07: a label is text players read, so a repair that would put a
// protected term on a visible page is refused and writes nothing.
func TestRepairMentions_X_GUARD_07_RefusalSendsNothing(t *testing.T) {
	h := newHarness(t)
	h.guard.terms = []string{"Godswords"}
	h.lk.Enqueue(wtOK(mnRes), wtOK(rpPage("v7")), wtOK(mnGods), mnGone(), wtOK(rpEcho))
	r := h.call("repair_mentions", map[string]any{"resource_id": "r1"})
	wtRefused(t, h, text(r))
}
