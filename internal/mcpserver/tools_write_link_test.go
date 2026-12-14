package mcpserver

import (
	"net/http"
	"strings"
	"testing"

	"github.com/swiftj/golk/internal/testutil"
)

const (
	alPage = `{"id":"d1","version":"v7","schema":1,"text":"","blocks":[
{"kind":"paragraph","id":"p1","content":[{"text":"Finn met Marceline in the Land of Ice."}]},
{"kind":"unsupported","id":"u1"}]}`
	alList = `{"data":[
{"id":"r1","name":"Ooo","aliases":[],"isHidden":false},
{"id":"rF","name":"Finn","aliases":["Finn the Human"],"isHidden":false},
{"id":"rM1","name":"Marceline","isHidden":false},
{"id":"rM2","name":"Marceline","isHidden":false},
{"id":"rIK","name":"Ice Kingdom","aliases":["Land of Ice"],"isHidden":false}],"hasMore":false}`
	alWritten = `{"blocks":[
{"kind":"paragraph","id":"p1","content":[{"mention":{"resourceId":"rF","text":"Finn","name":"Finn"}},{"text":" met Marceline in the "},{"mention":{"resourceId":"rIK","text":"Land of Ice","name":"Ice Kingdom"}},{"text":"."}]},
{"kind":"unsupported","id":"u1"}]}`
)

func TestAutoLink_X_TOOL_09_WritesWithIfMatchAndReports(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(wtRes), wtOK(alPage), wtOK(alList), wtOK(wtBlocksV8))
	r := h.call("auto_link", map[string]any{"resource_id": "r1"})
	if r.IsError {
		t.Fatal(text(r))
	}
	w := h.writes()
	if len(w) != 1 {
		t.Fatalf("writes %+v", w)
	}
	wtReq(t, w[0], "PUT", wtPath+"/r1/docs/d1/blocks", "", alWritten)
	if got := w[0].Header.Get("If-Match"); got != `"v7"` && got != "v7" {
		t.Errorf("If-Match = %q", got)
	}
	got := text(r)
	for _, want := range []string{`Added 2 link(s) to page "Main"`, `"Finn" -> Finn (rF) in block p1`, `"Land of Ice" -> Ice Kingdom (rIK)`,
		"more than one entry has the name: Marceline", "New version v8."} {
		if !strings.Contains(got, want) {
			t.Errorf("text lacks %q: %s", want, got)
		}
	}
	var out AutoLinkOut
	structured(t, r, &out)
	if out.Version != "v8" || len(out.Links) != 2 || len(out.Ambiguous) != 1 {
		t.Errorf("structured %+v", out)
	}
	if len(h.guard.checked) != 1 {
		t.Errorf("guard checked %v", h.guard.checked)
	}
}

func TestAutoLink_X_TOOL_04_DryRunSendsNothing(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(wtRes), wtOK(alPage), wtOK(alList))
	got := wtMustOK(t, h, "auto_link", map[string]any{"resource_id": "r1", "dry_run": true})
	if !strings.HasPrefix(got, `Dry run: would add 2 link(s) to page "Main"`) || !strings.HasSuffix(got, "Nothing was written.") {
		t.Errorf("text %q", got)
	}
	if len(h.writes()) != 0 {
		t.Errorf("writes %+v", h.writes())
	}
}

func TestAutoLink_X_TOOL_09_NothingToLinkSendsNothing(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(wtRes), wtOK(blocksJSON), wtOK(alList))
	got := wtMustOK(t, h, "auto_link", map[string]any{"resource_id": "r1"})
	if !strings.HasPrefix(got, "Nothing to link") {
		t.Errorf("text %q", got)
	}
	if len(h.writes()) != 0 {
		t.Errorf("writes %+v", h.writes())
	}
}

func TestAutoLink_X_TOOL_09_TargetsReadEachResource(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(wtRes), wtOK(alPage), wtOK(`{"id":"rF","name":"Finn","aliases":[],"isHidden":false,"documents":[]}`), wtOK(wtBlocksV8))
	got := wtMustOK(t, h, "auto_link", map[string]any{"resource_id": "r1", "targets": []string{"rF"}})
	if !strings.Contains(got, "Added 1 link(s)") {
		t.Errorf("text %q", got)
	}
	reqs := h.lk.Requests()
	if len(reqs) != 4 || reqs[2].Path != wtPath+"/rF" {
		t.Errorf("requests %+v", reqs)
	}
}

func TestAutoLink_X_TOOL_09_VersionMismatchHint(t *testing.T) {
	h := newHarness(t)
	h.lk.Enqueue(wtOK(wtRes), wtOK(alPage), wtOK(alList),
		testutil.JSON(http.StatusPreconditionFailed, `{"message":"version mismatch","code":"VERSION_MISMATCH","currentVersion":"v9"}`))
	wtMustFail(t, h, "auto_link", map[string]any{"resource_id": "r1"}, "run auto_link again")
}

func TestAutoLink_HiddenDocumentLinksHiddenEntries(t *testing.T) {
	h := newHarness(t)
	list := `{"data":[{"id":"rL","name":"The Lich","isHidden":true}],"hasMore":false}`
	page := `{"id":"d2","version":"v7","schema":1,"text":"","blocks":[{"kind":"paragraph","id":"p1","content":[{"text":"The Lich waits."}]}]}`
	h.lk.Enqueue(wtOK(wtRes), wtOK(page), wtOK(list), wtOK(wtBlocksV8))
	wtMustOK(t, h, "auto_link", map[string]any{"resource_id": "r1", "document_id": "d2"})
	if w := h.writes(); len(w) != 1 || !strings.Contains(string(w[0].Body), `"rL"`) {
		t.Errorf("writes %+v", w)
	}
	if len(h.guard.checked) != 0 {
		t.Errorf("guard checked a hidden page: %v", h.guard.checked)
	}
}
