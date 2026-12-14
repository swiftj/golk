package mcpserver

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/swiftj/golk/lk/blocks"
)

// Made-up entries for the auto-link tests.
var alTargets = []linkTarget{
	{ID: "rPB", Name: "Princess Bubblegum"},
	{ID: "rBG", Name: "Bubblegum"},
	{ID: "rIK", Name: "Ice Kingdom"},
	{ID: "rIce", Name: "Ice"},
	{ID: "rLich", Name: "The Lich", Hidden: true},
	{ID: "rSelf", Name: "Candy Kingdom"},
	{ID: "rM1", Name: "Marceline"},
	{ID: "rM2", Name: "Marceline"},
	{ID: "rFinn", Name: "Finn"},
	{ID: "rAB", Name: "Ab"},
}

var alAliases = map[string][]string{"rIK": {"Land of Ice"}, "rFinn": {"Finn the Human"}}

func alIndex() *linkIndex { return newLinkIndex(alTargets, alAliases) }

func alDecode(t *testing.T, s string) blocks.List {
	t.Helper()
	var l blocks.List
	if err := json.Unmarshal([]byte(s), &l); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return l
}

func alEncode(t *testing.T, l blocks.List) string {
	t.Helper()
	b, err := json.Marshal(l)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	return string(b)
}

func alPara(runs string) string { return `[{"kind":"paragraph","id":"p1","content":[` + runs + `]}]` }

func TestAutoLinkBlocks(t *testing.T) {
	visible := linkOptions{Self: "rSelf", PageVisible: true}
	cases := []struct {
		name      string
		opts      linkOptions
		in, want  string
		links     int
		ambiguous []string
		hidden    []string
		formatted int
	}{
		{
			name:  "basic link keeps surrounding text",
			opts:  visible,
			in:    alPara(`{"text":"Ruled by Bubblegum today."}`),
			want:  alPara(`{"text":"Ruled by "},{"mention":{"resourceId":"rBG","text":"Bubblegum","name":"Bubblegum"}},{"text":" today."}`),
			links: 1,
		},
		{
			name:  "longest name wins",
			opts:  visible,
			in:    alPara(`{"text":"Princess Bubblegum rules."}`),
			want:  alPara(`{"mention":{"resourceId":"rPB","text":"Princess Bubblegum","name":"Princess Bubblegum"}},{"text":" rules."}`),
			links: 1,
		},
		{
			name:  "alias match gets a label",
			opts:  visible,
			in:    alPara(`{"text":"North to the Land of Ice."}`),
			want:  alPara(`{"text":"North to the "},{"mention":{"resourceId":"rIK","text":"Land of Ice","name":"Ice Kingdom"}},{"text":"."}`),
			links: 1,
		},
		{
			name: "whole words only",
			opts: visible,
			in:   alPara(`{"text":"Icewind and Bubblegums and sIce."}`),
			want: alPara(`{"text":"Icewind and Bubblegums and sIce."}`),
		},
		{
			name: "case-sensitive",
			opts: visible,
			in:   alPara(`{"text":"bubblegum ice cream"}`),
			want: alPara(`{"text":"bubblegum ice cream"}`),
		},
		{
			name: "names under three runes are ignored",
			opts: visible,
			in:   alPara(`{"text":"Ab is short."}`),
			want: alPara(`{"text":"Ab is short."}`),
		},
		{
			name:      "ambiguous name is skipped and reported",
			opts:      visible,
			in:        alPara(`{"text":"Marceline sings."}`),
			want:      alPara(`{"text":"Marceline sings."}`),
			ambiguous: []string{"Marceline"},
		},
		{
			name: "own entry is skipped",
			opts: visible,
			in:   alPara(`{"text":"Welcome to Candy Kingdom."}`),
			want: alPara(`{"text":"Welcome to Candy Kingdom."}`),
		},
		{
			name:   "hidden target skipped on a visible page",
			opts:   visible,
			in:     alPara(`{"text":"Beware The Lich."}`),
			want:   alPara(`{"text":"Beware The Lich."}`),
			hidden: []string{"The Lich"},
		},
		{
			name:  "hidden target linked on a hidden page",
			opts:  linkOptions{Self: "rSelf"},
			in:    alPara(`{"text":"Beware The Lich."}`),
			want:  alPara(`{"text":"Beware "},{"mention":{"resourceId":"rLich","text":"The Lich","name":"The Lich"}},{"text":"."}`),
			links: 1,
		},
		{
			name: "skipped long name does not let a shorter one inside it link",
			opts: linkOptions{Self: "rPB", PageVisible: true},
			in:   alPara(`{"text":"Princess Bubblegum."}`),
			want: alPara(`{"text":"Princess Bubblegum."}`),
		},
		{
			name: "code, link and mention runs are left alone",
			opts: visible,
			in:   alPara(`{"text":"Finn","code":true},{"text":"Finn","link":"https://example.com"},{"mention":{"resourceId":"rIce"}}`),
			want: alPara(`{"text":"Finn","code":true},{"text":"Finn","link":"https://example.com"},{"mention":{"resourceId":"rIce"}}`),
		},
		{
			name:      "bold run is counted, not linked",
			opts:      visible,
			in:        alPara(`{"text":"Finn","bold":true}`),
			want:      alPara(`{"text":"Finn","bold":true}`),
			formatted: 1,
		},
		{
			name:  "color and highlight move to the mention",
			opts:  visible,
			in:    alPara(`{"text":"Hi Finn","color":"#EC4899","highlight":"#14B8A6"}`),
			want:  alPara(`{"text":"Hi ","color":"#EC4899","highlight":"#14B8A6"},{"mention":{"resourceId":"rFinn","text":"Finn","name":"Finn"},"color":"#EC4899","highlight":"#14B8A6"}`),
			links: 1,
		},
		{
			name:  "first occurrence only",
			opts:  visible,
			in:    alPara(`{"text":"Finn met Finn."}`),
			want:  alPara(`{"mention":{"resourceId":"rFinn","text":"Finn","name":"Finn"}},{"text":" met Finn."}`),
			links: 1,
		},
		{
			name:  "every occurrence",
			opts:  linkOptions{Self: "rSelf", PageVisible: true, EveryOccurrence: true},
			in:    alPara(`{"text":"Finn met Finn."}`),
			want:  alPara(`{"mention":{"resourceId":"rFinn","text":"Finn","name":"Finn"}},{"text":" met "},{"mention":{"resourceId":"rFinn","text":"Finn","name":"Finn"}},{"text":"."}`),
			links: 2,
		},
		{
			name: "already mentioned entry is skipped",
			opts: visible,
			in:   `[{"kind":"paragraph","id":"p1","content":[{"text":"Finn waves."}]},{"kind":"paragraph","id":"p2","content":[{"mention":{"resourceId":"rFinn"}}]}]`,
			want: `[{"kind":"paragraph","id":"p1","content":[{"text":"Finn waves."}]},{"kind":"paragraph","id":"p2","content":[{"mention":{"resourceId":"rFinn"}}]}]`,
		},
		{
			name: "headings skipped by default",
			opts: visible,
			in:   `[{"kind":"heading","id":"h1","level":2,"content":[{"text":"Finn"}]}]`,
			want: `[{"kind":"heading","id":"h1","level":2,"content":[{"text":"Finn"}]}]`,
		},
		{
			name:  "headings linked when asked",
			opts:  linkOptions{Self: "rSelf", PageVisible: true, IncludeHeadings: true},
			in:    `[{"kind":"heading","id":"h1","level":2,"content":[{"text":"Finn"}]}]`,
			want:  `[{"kind":"heading","id":"h1","level":2,"content":[{"mention":{"resourceId":"rFinn","text":"Finn","name":"Finn"}}]}]`,
			links: 1,
		},
		{
			name:  "nested list and secret are linked; unsupported and unknown fields kept",
			opts:  visible,
			in:    `[{"kind":"bulletList","id":"l","children":[{"kind":"listItem","id":"i","children":[{"kind":"paragraph","id":"p","content":[{"text":"Finn"}]}]}]},{"kind":"secret","id":"s","children":[{"kind":"paragraph","id":"q","mystery":1,"content":[{"text":"Ice Kingdom"}]}]},{"kind":"unsupported","id":"u"},{"kind":"futureKind","id":"f","text":"Finn"}]`,
			want:  `[{"kind":"bulletList","id":"l","children":[{"kind":"listItem","id":"i","children":[{"kind":"paragraph","id":"p","content":[{"mention":{"resourceId":"rFinn","text":"Finn","name":"Finn"}}]}]}]},{"kind":"secret","id":"s","children":[{"kind":"paragraph","id":"q","content":[{"mention":{"resourceId":"rIK","text":"Ice Kingdom","name":"Ice Kingdom"}}],"mystery":1}]},{"kind":"unsupported","id":"u"},{"kind":"futureKind","id":"f","text":"Finn"}]`,
			links: 2,
		},
		{
			name: "run with unmodelled fields is left alone",
			opts: visible,
			in:   alPara(`{"text":"Finn","mystery":true}`),
			want: alPara(`{"text":"Finn","mystery":true}`),
		},
		{
			name:  "task item",
			opts:  visible,
			in:    `[{"kind":"taskList","id":"t","children":[{"kind":"taskItem","id":"ti","checked":false,"content":[{"text":"Find Finn"}]}]}]`,
			want:  `[{"kind":"taskList","id":"t","children":[{"kind":"taskItem","id":"ti","checked":false,"content":[{"text":"Find "},{"mention":{"resourceId":"rFinn","text":"Finn","name":"Finn"}}]}]}]`,
			links: 1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			l := alDecode(t, c.in)
			before := blocks.PlainText(l)
			rep := autoLinkBlocks(l, alIndex(), c.opts)
			if got := alEncode(t, l); got != c.want {
				t.Errorf("blocks\n got %s\nwant %s", got, c.want)
			}
			if len(rep.Links) != c.links {
				t.Errorf("links = %d, want %d (%+v)", len(rep.Links), c.links, rep.Links)
			}
			if !slices.Equal(rep.Ambiguous, c.ambiguous) {
				t.Errorf("ambiguous = %v, want %v", rep.Ambiguous, c.ambiguous)
			}
			if !slices.Equal(rep.Hidden, c.hidden) {
				t.Errorf("hidden = %v, want %v", rep.Hidden, c.hidden)
			}
			if rep.Formatted != c.formatted {
				t.Errorf("formatted = %d, want %d", rep.Formatted, c.formatted)
			}
			if after := blocks.PlainText(l); after != before {
				t.Errorf("plain text changed: %q -> %q", before, after)
			}
			// A second run finds nothing more to do.
			again := alEncode(t, l)
			if rep2 := autoLinkBlocks(l, alIndex(), c.opts); len(rep2.Links) != 0 && !c.opts.EveryOccurrence {
				t.Errorf("second run linked %+v", rep2.Links)
			}
			if !c.opts.EveryOccurrence && alEncode(t, l) != again {
				t.Errorf("second run changed the page")
			}
		})
	}
}

func FuzzAutoLinkKeepsText(f *testing.F) {
	for _, s := range []string{"Princess Bubblegum met Finn the Human in the Land of Ice.", "Ice Ice", "Marceline", "ÉIce Kingdomé", ""} {
		f.Add(s, false)
		f.Add(s, true)
	}
	f.Fuzz(func(t *testing.T, s string, every bool) {
		l := blocks.List{&blocks.ParagraphBlock{ID: "p", Content: blocks.Runs{&blocks.Text{Text: s}}}}
		before := blocks.PlainText(l)
		autoLinkBlocks(l, alIndex(), linkOptions{PageVisible: true, EveryOccurrence: every})
		if after := blocks.PlainText(l); after != before {
			t.Fatalf("plain text changed: %q -> %q", before, after)
		}
		if _, err := json.Marshal(l); err != nil {
			t.Fatal(err)
		}
	})
}
