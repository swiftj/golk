package markdown

import (
	"testing"

	"github.com/swiftj/golk/lk/blocks"
)

// FromOptions.OnMention reports every mention the Markdown writes, with
// its line, wherever the mention sits.
func TestFromMarkdown_OnMention(t *testing.T) {
	const src = `One of [The Godswords]{mention=r1}.

- item [A]{mention=r2 label}

> quote [B]{mention=r3 label name="B"}

| Col |
| --- |
| [C]{mention=r4} |

:::callout tone=info
In a callout: [D]{mention=r5}
:::

:::secret
In a secret: [E]{mention=r6}
:::

:::keyvalue
- Ruler :: [F]{mention=r7}
:::
`
	type seen struct {
		id   string
		line int
	}
	var got []seen
	byPtr := map[*blocks.Mention]bool{}
	l, _, err := FromMarkdown(src, FromOptions{OnMention: func(m *blocks.Mention, line int) {
		got = append(got, seen{m.ResourceID, line})
		byPtr[m] = true
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := []seen{{"r1", 1}, {"r2", 3}, {"r3", 5}, {"r4", 9}, {"r5", 12}, {"r6", 16}, {"r7", 20}}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("mention %d: got %v, want %v", i, got[i], want[i])
		}
	}
	// With no base, the runs reported are the ones in the result.
	ms := blocks.Mentions(l)
	if len(ms) != len(want) {
		t.Fatalf("result holds %d mentions, want %d", len(ms), len(want))
	}
	for _, m := range ms {
		if !byPtr[m] {
			t.Errorf("mention %s of the result was not the run reported", m.ResourceID)
		}
	}
}

// A mention in a block the edit left unchanged comes back as a copy of
// Base's run, not as the run reported, so a caller can tell it from one the
// edit wrote.
func TestFromMarkdown_OnMention_KeptBlocksAreNotReported(t *testing.T) {
	base, _, err := FromMarkdown("Kept [A]{mention=r1}.\n\nOld [B]{mention=r2}.\n", FromOptions{})
	if err != nil {
		t.Fatal(err)
	}
	reported := map[*blocks.Mention]bool{}
	l, _, err := FromMarkdown("Kept [A]{mention=r1}.\n\nNew [C]{mention=r3}.\n", FromOptions{Base: base,
		OnMention: func(m *blocks.Mention, _ int) { reported[m] = true }})
	if err != nil {
		t.Fatal(err)
	}
	ms := blocks.Mentions(l)
	if len(ms) != 2 {
		t.Fatalf("mentions %d", len(ms))
	}
	if ms[0].ResourceID != "r1" || reported[ms[0]] {
		t.Errorf("the unchanged block's mention is the run the edit reported")
	}
	if ms[1].ResourceID != "r3" || !reported[ms[1]] {
		t.Errorf("the changed block's mention was not reported: %+v", ms[1])
	}
}
