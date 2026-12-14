package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/swiftj/golk/lk"
)

func (s *server) addWriteTools(ms *mcp.Server) {
	addTool(s, ms, &mcp.Tool{
		Name: "update_document",
		Description: "Rename a document (a tab of a resource), hide it from players or show it to them, reorder the tabs (rank) or set full width. Showing a document checks its whole content with the spoiler guard first. " +
			"For a timeline document, calendar_id sets its calendar and sources sets the timelines it chains ([] clears them); the chained lanes and events are checked by the spoiler guard first.",
		Annotations: write("Update document", true, true),
	}, func(in UpdateDocumentIn) string { return in.Project }, serial(s, s.updateDocument))
	addTool(s, ms, &mcp.Tool{
		Name:        "delete_document",
		Description: "Delete a document (a tab of a resource) with its content. It waits in the project's trash; restore_document brings it back. Use dry_run to see what would go.",
		Annotations: write("Delete document", true, false),
	}, func(in DeleteDocumentIn) string { return in.Project }, serial(s, s.deleteDocument))
	addTool(s, ms, &mcp.Tool{
		Name: "restore_document",
		Description: "Restore a deleted document (tab) in its old place, with its content. With the spoiler guard on, a restored visible document is hidden at once, " +
			"checked, and shown again only if it passes. To restore a deleted resource, use restore_resource.",
		Annotations: write("Restore document", false, false),
	}, func(in RestoreDocumentIn) string { return in.Project }, serial(s, s.restoreDocument))
	addTool(s, ms, &mcp.Tool{
		Name:        "assign_block_ids",
		Description: "Give an id to every block of a page that lacks one (pages written in the app before block ids existed). Content doesn't change. Run it once before read_block, update_block and the other block tools on such a page.",
		Annotations: write("Assign block ids", false, true),
	}, func(in AssignBlockIDsIn) string { return in.Project }, serial(s, s.assignBlockIDs))
	addTool(s, ms, &mcp.Tool{
		Name: "create_resource",
		Description: "Create a resource (wiki entry), optionally with its first page as LK Markdown, or with 1-5 documents of any type (page, map, time, board, blank). " +
			"Can set its place in the sidebar (after or before a sibling), icon, lock and banner. Its content is checked by the spoiler guard unless it is created hidden.",
		Annotations: write("Create resource", false, false),
	}, func(in CreateResourceIn) string { return in.Project }, serial(s, s.createResource))
	addTool(s, ms, &mcp.Tool{
		Name: "create_resources",
		Description: "Create 1-100 resources (wiki entries) in one batch, in order, each with the fields create_resource takes. The batch counts as one write against the rate limit, " +
			"and nothing is created if any item is invalid. Each visible resource is checked by the spoiler guard.",
		Annotations: write("Create resources", false, false),
	}, func(in CreateResourcesIn) string { return in.Project }, serial(s, s.createResources))
	addTool(s, ms, &mcp.Tool{
		Name: "update_resource",
		Description: "Change a resource: rename it, set its tags, aliases, icon, lock, banner or permissions, hide or show it, move it (parent_id or move_to_root), " +
			"or reorder it among its siblings in the sidebar (after or before a sibling id; list_resources shows the order). Only the fields given change. " +
			"Showing a hidden resource, or giving players (MEMBER) access, checks everything it would show with the spoiler guard first.",
		Annotations: write("Update resource", true, true),
	}, func(in UpdateResourceIn) string { return in.Project }, serial(s, s.updateResource))
	addTool(s, ms, &mcp.Tool{
		Name:        "edit_page",
		Description: "Replace a page with edited LK Markdown. Call read_page first and pass its version as base_version and the whole edited page as markdown; blocks left out are deleted. Use dry_run to see what would be kept, changed, added and removed.",
		Annotations: write("Edit page", true, false),
	}, func(in EditPageIn) string { return in.Project }, serial(s, s.editPage))
	addTool(s, ms, &mcp.Tool{
		Name: "auto_link",
		Description: "Link entry names on a page: turn each plain-text occurrence of another entry's name or alias into a mention (a link to that entry). " +
			"By default only the first occurrence of each entry is linked, and entries the page already mentions are skipped. Matching is case-sensitive and whole-word; " +
			"names shared by several entries, hidden entries on a visible page, and names in bold or other formatted text are reported, not linked. " +
			"The page's text doesn't change, and each new mention is labelled with the text it replaces so players see it. Use dry_run first to see the links it would make.",
		Annotations: write("Auto-link page", false, true),
	}, func(in AutoLinkIn) string { return in.Project }, serial(s, s.autoLink))
	addTool(s, ms, &mcp.Tool{
		Name: "repair_mentions",
		Description: "Fix mentions (links to entries) that players see as blank. LegendKeeper's reader shows a mention's label, and mentions written by older versions of lk-mcp have none until the page is opened in the app. " +
			"This gives each unlabelled mention its entry's current name as its label and changes nothing else, inside :::secret blocks too. Give resource_id for one entry's pages, or all: true for the whole project, hidden pages included. " +
			"With all it only reports unless confirm: true is passed, and it checks 100 pages a call: pass the next_after it returns as after to continue. " +
			"It reports each page it fixed and any mention ids whose entry no longer exists.",
		Annotations: write("Repair mentions", false, true),
	}, func(in RepairMentionsIn) string { return in.Project }, serial(s, s.repairMentions))
	addTool(s, ms, &mcp.Tool{
		Name: "set_property",
		Description: "Create or update a property by exact title (or property_id): in a resource's sidebar, or with document_id and block_id in an infobox on a page. " +
			"Give markdown (a text field), rows (key-value, replacing all rows), or property_markdown for any kind (meter, links, collection, image, embed, map, ...) as get_resource shows it. " +
			"Can hide or show it, hide its title, move it (rank) or place a new one (after or before).",
		Annotations: write("Set property", true, true),
	}, func(in SetPropertyIn) string { return in.Project }, serial(s, s.setProperty))
	addTool(s, ms, &mcp.Tool{
		Name:        "delete_property",
		Description: "Delete a property by exact title or by property_id, from a resource's sidebar or (with document_id and block_id) an infobox on a page.",
		Annotations: write("Delete property", true, false),
	}, func(in DeletePropertyIn) string { return in.Project }, serial(s, s.deleteProperty))
	addTool(s, ms, &mcp.Tool{
		Name: "set_row",
		Description: "Add or change one key-value row: in a sidebar keyValue property (resource_id, property_id), a keyValue block on a page (document_id, block_id), " +
			"or a keyValue property of an infobox (document_id, block_id, property_id). Matches an existing row by row_id or key; otherwise adds one (placed with after or before). " +
			"The value is inline LK Markdown. Other rows are untouched.",
		Annotations: write("Set row", false, true),
	}, func(in SetRowIn) string { return in.Project }, serial(s, s.setRow))
	addTool(s, ms, &mcp.Tool{
		Name:        "delete_row",
		Description: "Delete one key-value row, by row_id or exact key, from a sidebar keyValue property, a keyValue block, or an infobox's keyValue property (targeted as for set_row).",
		Annotations: write("Delete row", true, false),
	}, func(in DeleteRowIn) string { return in.Project }, serial(s, s.deleteRow))
	addTool(s, ms, &mcp.Tool{
		Name:        "create_document",
		Description: "Add a page or blank document (a tab) to a resource, optionally with the page's content as LK Markdown.",
		Annotations: write("Create document", false, false),
	}, func(in CreateDocumentIn) string { return in.Project }, serial(s, s.createDocument))
	addTool(s, ms, &mcp.Tool{
		Name: "upload_image",
		Description: "Upload a local JPEG, PNG, GIF or WebP file to the project's asset library and return its URL, for image blocks, properties and banners. " +
			"The ideal page banner is 1920x600 (3.2:1): when you make or choose banner art, get it at that shape first, and it needs no fitting. " +
			"For banner art of any other shape, pass banner_fit: a banner is drawn at the page's full width and at most 300 pixels tall, so art that is not very wide loses its top and bottom " +
			"(a 16:9 image shows a third of its height on a wide screen). Its bottom 40% also fades under the page title, and LegendKeeper serves it at most 1920 pixels wide. " +
			"banner_fit whole keeps all of the image on a 1920x600 canvas over a blurred fill, and is the usual choice; banner_fit crop fills that canvas, cutting what overhangs around focus_x and focus_y. " +
			"The canvas is the banner's shape on a laptop, which shows all of it; a wider screen still cuts some of its top and bottom. " +
			"Use dry_run to see what would be cut.",
		Annotations: write("Upload image", false, false),
	}, func(in UploadImageIn) string { return in.Project }, serial(s, s.uploadImage))
	addTool(s, ms, &mcp.Tool{
		Name: "delete_asset",
		Description: "Delete an asset (an image, map image, audio file or folder) from the project's asset library, for example the old version after uploading a replacement image. " +
			"Deleting a folder deletes everything inside it. Pages that already show a deleted image keep it, but its URL can't be added anywhere new. Needs an ADMIN key. Use dry_run to see what would go.",
		Annotations: write("Delete asset", true, true),
	}, func(in DeleteAssetIn) string { return in.Project }, serial(s, s.deleteAsset))
	addTool(s, ms, &mcp.Tool{
		Name:        "delete_resource",
		Description: "Delete a resource with its documents and properties. A resource with children needs cascade, which deletes them too. Use dry_run to see what would go; restore_resource undoes it.",
		Annotations: write("Delete resource", true, false),
	}, func(in DeleteResourceIn) string { return in.Project }, serial(s, s.deleteResource))
	addTool(s, ms, &mcp.Tool{
		Name:        "restore_resource",
		Description: "Restore a deleted resource and the descendants deleted with it. Its content is checked by the spoiler guard right after; anything flagged is hidden from players at once.",
		Annotations: write("Restore resource", false, true),
	}, func(in RestoreResourceIn) string { return in.Project }, serial(s, s.restoreResource))
}

// serial runs h holding the server's write lock. MCP tool calls run
// concurrently, and a write tool's guard decision rests on what it read
// (a target's hidden flag, the content an unhide shows): without the lock
// an edit_page on a hidden resource could be checked as hidden, an
// update_resource could unhide it after scanning the old content, and the
// edit would land on a visible page unchecked. Holding one lock from a
// write tool's first read to its last write makes each check-then-write
// atomic with respect to every other write tool of this server.
func serial[In, Out any](s *server, h func(context.Context, *lk.Client, In) (toolResult[Out], error)) func(context.Context, *lk.Client, In) (toolResult[Out], error) {
	return func(ctx context.Context, c *lk.Client, in In) (toolResult[Out], error) {
		s.writeMu.Lock()
		defer s.writeMu.Unlock()
		return h(ctx, c, in)
	}
}

// DryRunArg is the dry_run parameter every write tool takes.
type DryRunArg struct {
	DryRun bool `json:"dry_run,omitempty" jsonschema:"check and describe the change without writing anything"`
}

// UpdateDocumentIn is update_document's input.
type UpdateDocumentIn struct {
	ProjectArg
	DryRunArg
	ResourceID string  `json:"resource_id"`
	DocumentID string  `json:"document_id"`
	Name       *string `json:"name,omitempty" jsonschema:"the new name"`
	IsHidden   *bool   `json:"is_hidden,omitempty" jsonschema:"true hides the document from players; false shows it"`
	CalendarID *string `json:"calendar_id,omitempty" jsonschema:"a timeline document's calendar (list_calendars); its dates and names show on the timeline"`
	// Sources is a pointer so that [] (clear the chain) differs from
	// omitted.
	Sources     *[]SourceOut `json:"sources,omitempty" jsonschema:"the timelines a timeline document chains, in order, replacing the list; [] clears it. Their lanes and events are checked by the spoiler guard unless this timeline is hidden"`
	Rank        *string      `json:"rank,omitempty" jsonschema:"the tab order: a rank string; tabs sort by rank as plain strings (get_resource shows each tab's rank)"`
	IsFullWidth *bool        `json:"is_full_width,omitempty" jsonschema:"true lays the document out full width"`
}

// DocumentOut describes a document after a write (or, with dry_run, as it
// would be).
type DocumentOut struct {
	ResourceID string `json:"resource_id"`
	DocumentID string `json:"document_id"`
	Name       string `json:"name"`
	Type       string `json:"type"`
	Hidden     bool   `json:"hidden"`
	DryRun     bool   `json:"dry_run,omitempty"`
}

func findDoc(r *lk.Resource, id string) (*lk.Document, error) {
	for i := range r.Documents {
		if r.Documents[i].ID == id {
			return &r.Documents[i], nil
		}
	}
	return nil, fmt.Errorf("resource %q (%s) has no document %s", r.Name, r.ID, id)
}

func (s *server) updateDocument(ctx context.Context, c *lk.Client, in UpdateDocumentIn) (toolResult[DocumentOut], error) {
	var zero toolResult[DocumentOut]
	if in.Name == nil && in.IsHidden == nil && in.CalendarID == nil && in.Sources == nil && in.Rank == nil && in.IsFullWidth == nil {
		return zero, errors.New("nothing to change: give name, is_hidden, calendar_id, sources, rank or is_full_width")
	}
	r, err := c.Resources.Get(ctx, in.ResourceID)
	if err != nil {
		return zero, err
	}
	d, err := findDoc(r, in.DocumentID)
	if err != nil {
		return zero, err
	}
	out := DocumentOut{ResourceID: r.ID, DocumentID: d.ID, Name: d.Name, Type: string(d.Type), Hidden: d.IsHidden, DryRun: in.DryRun}
	var u lk.DocumentUpdate
	var did []string
	if in.Name != nil && *in.Name != d.Name {
		u.Name, out.Name = lk.Some(*in.Name), *in.Name
		did = append(did, fmt.Sprintf("rename %q to %q", d.Name, *in.Name))
	}
	if in.IsHidden != nil && *in.IsHidden != d.IsHidden {
		u.IsHidden, out.Hidden = lk.Some(*in.IsHidden), *in.IsHidden
		did = append(did, map[bool]string{true: "hide it from players", false: "show it to players"}[*in.IsHidden])
	}
	if in.Rank != nil && *in.Rank != d.Rank {
		if *in.Rank == "" {
			return zero, errors.New("rank is empty: give a rank string")
		}
		u.Rank = lk.Some(*in.Rank)
		did = append(did, fmt.Sprintf("set its tab rank to %q", *in.Rank))
	}
	if in.IsFullWidth != nil && *in.IsFullWidth != d.IsFullWidth {
		u.IsFullWidth = lk.Some(*in.IsFullWidth)
		did = append(did, map[bool]string{true: "make it full width", false: "make it normal width"}[*in.IsFullWidth])
	}
	// Calendar and chain belong to timeline documents. Resources.Get
	// leaves out a document's sources, so read the document itself.
	var calendar *lk.Calendar
	var newSources []lk.DocRef
	if in.CalendarID != nil || in.Sources != nil {
		if d.Type != lk.DocumentTime {
			return zero, fmt.Errorf("calendar_id and sources need a timeline (time) document; %q (%s) is a %s document", d.Name, d.ID, d.Type)
		}
		full, err := c.Documents.Get(ctx, lk.DocRef{ResourceID: r.ID, DocumentID: d.ID})
		if err != nil {
			return zero, err
		}
		if in.CalendarID != nil && *in.CalendarID != full.CalendarID {
			if *in.CalendarID == "" {
				return zero, errors.New("calendar_id is empty: give a calendar id from list_calendars")
			}
			// The calendar must exist; a custom one's spec is checked
			// below, as the timeline shows its names.
			for cal, err := range c.Calendars.All(ctx) {
				if err != nil {
					return zero, err
				}
				if cal.ID == *in.CalendarID {
					calendar = &cal
					break
				}
			}
			if calendar == nil {
				return zero, fmt.Errorf("no calendar %q. Hint: list_calendars lists the ids", *in.CalendarID)
			}
			u.CalendarID = lk.Some(*in.CalendarID)
			did = append(did, fmt.Sprintf("set its calendar to %q (%s)", calendar.Spec.Name, calendar.ID))
		}
		if in.Sources != nil {
			newSources = make([]lk.DocRef, 0, len(*in.Sources))
			for _, src := range *in.Sources {
				if src.ResourceID == "" || src.DocumentID == "" {
					return zero, errors.New("each source needs resource_id and document_id")
				}
				newSources = append(newSources, lk.DocRef{ResourceID: src.ResourceID, DocumentID: src.DocumentID})
			}
			if !slices.Equal(newSources, full.Sources) {
				u.Sources = lk.Some(newSources)
				if len(newSources) == 0 {
					did = append(did, "clear its chained timelines")
				} else {
					did = append(did, fmt.Sprintf("chain %d timeline(s)", len(newSources)))
				}
			} else {
				newSources = nil
			}
		}
	}
	if len(did) == 0 {
		return toolResult[DocumentOut]{out: out, text: fmt.Sprintf("Document %q (%s) already matches; nothing to change.", d.Name, d.ID)}, nil
	}
	// The guard checks what players would see: nothing when the resource
	// or the document stays hidden; the name, and when the document is
	// being shown, its whole page; a newly set custom calendar's spec; and
	// the lanes and events of newly chained timelines (X-GUARD-08).
	if !r.IsHidden && !out.Hidden {
		visible := map[string]any{"name": out.Name}
		if d.IsHidden && !s.cfg.GuardOff {
			content, err := documentContent(ctx, c, r, d)
			if err != nil {
				return zero, err
			}
			content["name"] = out.Name
			visible = content
		}
		if calendar != nil {
			// The new calendar replaces the one documentContent read.
			delete(visible, "calendar")
			if !lk.IsBuiltinCalendar(calendar.ID) {
				visible["calendar"] = calendar.Spec
			}
		}
		if len(newSources) > 0 && !s.cfg.GuardOff {
			chain, err := chainContent(ctx, c, newSources)
			if err != nil {
				return zero, err
			}
			visible["sources"] = chain
		}
		if err := s.check(visible); err != nil {
			return zero, err
		}
	} else if len(newSources) > 0 && !s.cfg.GuardOff {
		// A hidden timeline that a visible one chains shows its own
		// chain to players through it (red-team review, X-GUARD-08).
		via, err := chainedIntoVisible(ctx, c, lk.DocRef{ResourceID: r.ID, DocumentID: d.ID})
		if err != nil {
			return zero, err
		}
		if via != nil {
			chain, err := chainContent(ctx, c, newSources)
			if err != nil {
				return zero, err
			}
			if err := s.check(map[string]any{"sources": chain}); err != nil {
				return zero, err
			}
		}
	}
	summary := strings.Join(did, " and ")
	if in.DryRun {
		return toolResult[DocumentOut]{out: out, text: fmt.Sprintf("Dry run: would %s (document %s of %q). Nothing was written.", summary, d.ID, r.Name)}, nil
	}
	nd, err := c.Documents.Update(ctx, lk.DocRef{ResourceID: r.ID, DocumentID: d.ID}, u)
	if err != nil {
		return zero, err
	}
	out.Name, out.Hidden, out.Type = nd.Name, nd.IsHidden, string(nd.Type)
	return toolResult[DocumentOut]{out: out, text: fmt.Sprintf("Did %s: document %q (%s) of %q.", summary, nd.Name, nd.ID, r.Name)}, nil
}
