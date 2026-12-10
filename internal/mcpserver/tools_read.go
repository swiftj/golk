package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/swiftj/golk/lk"
	"github.com/swiftj/golk/lk/blocks"
	"github.com/swiftj/golk/lk/markdown"
)

func (s *server) addReadTools(ms *mcp.Server) {
	s.addListProjects(ms)
	addTool(s, ms, &mcp.Tool{
		Name:        "read_page",
		Description: "Read a page document as LK Markdown, with the version to pass to edit_page. Omit document_id for the resource's first page.",
		Annotations: readOnly("Read page"),
	}, func(in ReadPageIn) string { return in.Project }, s.readPage)
	addTool(s, ms, &mcp.Tool{
		Name: "search",
		Description: "Search the wiki by resource name, alias and page content. Returns the best matches first, one line per hit: " +
			"the resource and, for a content match, the document that matched. Use read_page on a hit to read it.",
		Annotations: readOnly("Search"),
	}, func(in SearchIn) string { return in.Project }, s.search)
	addTool(s, ms, &mcp.Tool{
		Name: "list_resources",
		Description: "List resources (wiki entries) one page at a time: id, name, tags, hidden flag and documents. " +
			"Pass parent_id for one resource's children, or root for the top level; neither lists the whole project. " +
			"When next_cursor is returned, call again with it (and the same filters) for the next page.",
		Annotations: readOnly("List resources"),
	}, func(in ListResourcesIn) string { return in.Project }, func(ctx context.Context, c *lk.Client, in ListResourcesIn) (toolResult[ListResourcesOut], error) {
		return s.listResources(ctx, c, in)
	})
	addTool(s, ms, &mcp.Tool{
		Name: "get_resource",
		Description: "Get one resource's metadata (name, parent, tags, aliases, hidden and locked flags), its documents, " +
			"and its sidebar properties as LK Markdown. Properties marked isHidden are DM-only.",
		Annotations: readOnly("Get resource"),
	}, func(in GetResourceIn) string { return in.Project }, s.getResource)
	addTool(s, ms, &mcp.Tool{
		Name:        "list_tags",
		Description: "List the project's tags with the number of resources that carry each, most used first. Needs an admin key.",
		Annotations: readOnly("List tags"),
	}, func(in ListTagsIn) string { return in.Project }, s.listTags)
	addTool(s, ms, &mcp.Tool{
		Name: "list_assets",
		Description: "List the asset library one page at a time: images, map images, audio and folders, with id, name, type, URL, " +
			"pixel size and hidden flag. Omit folder_id for the root; pass a folder's id to list inside it. " +
			"When next_cursor is returned, call again with it (and the same filters) for the next page.",
		Annotations: readOnly("List assets"),
	}, func(in ListAssetsIn) string { return in.Project }, func(ctx context.Context, c *lk.Client, in ListAssetsIn) (toolResult[ListAssetsOut], error) {
		return s.listAssets(ctx, c, in)
	})
}

// ProjectInfo is one configured project.
type ProjectInfo struct {
	Name        string `json:"name"`
	ProjectID   string `json:"project_id,omitempty"`
	ProjectName string `json:"project_name,omitempty"`
	Default     bool   `json:"default,omitempty"`
	Error       string `json:"error,omitempty"`
}

// ListProjectsOut is list_projects' output.
type ListProjectsOut struct {
	Projects []ProjectInfo `json:"projects"`
	ReadOnly bool          `json:"read_only"`
	// Guard is "on", "off", or "off (no terms file)".
	Guard string `json:"guard"`
}

func (s *server) guardState() string {
	switch {
	case s.noTerms:
		return "off (no terms file)"
	case s.cfg.GuardOff:
		return "off"
	}
	return "on"
}

func (s *server) addListProjects(ms *mcp.Server) {
	mcp.AddTool(ms, &mcp.Tool{
		Name:        "list_projects",
		Description: "List the configured LegendKeeper projects (pass a name as project to other tools), and whether writes are enabled and guarded.",
		Annotations: readOnly("List projects"),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, ListProjectsOut, error) {
		start := time.Now()
		out := ListProjectsOut{Projects: []ProjectInfo{}, ReadOnly: s.cfg.ReadOnly, Guard: s.guardState()}
		var b strings.Builder
		for _, name := range s.cfg.Projects() {
			pi := ProjectInfo{Name: name, Default: name == DefaultProject}
			c, _, err := s.projects.client(name)
			var p *lk.Project
			if err == nil {
				p, err = c.Project(ctx)
			}
			if err != nil {
				pi.Error = explain(err).Error()
				fmt.Fprintf(&b, "- %s: error: %s\n", name, pi.Error)
			} else {
				pi.ProjectID, pi.ProjectName = p.ID, p.Name
				fmt.Fprintf(&b, "- %s: %s (%s)\n", name, p.Name, p.ID)
			}
			out.Projects = append(out.Projects, pi)
		}
		if len(out.Projects) == 0 {
			b.WriteString("No project is configured: set LEGENDKEEPER_API_KEY in the server's environment.\n")
		}
		fmt.Fprintf(&b, "read-only: %t; spoiler guard: %s", out.ReadOnly, out.Guard)
		s.log.InfoContext(ctx, "tool call", "tool", "list_projects", "project", "all", "duration", time.Since(start), "ok", true)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: b.String()}}}, out, nil
	})
}

// ReadPageIn is read_page's input.
type ReadPageIn struct {
	ProjectArg
	ResourceID string `json:"resource_id" jsonschema:"the resource (wiki entry) id"`
	DocumentID string `json:"document_id,omitempty" jsonschema:"a page document of the resource; omit for its first page"`
	IDs        bool   `json:"ids,omitempty" jsonschema:"write {#id} on every block (rarely needed: edit_page keeps ids without them)"`
}

// PageInfo identifies a page and its version.
type PageInfo struct {
	ResourceID     string `json:"resource_id"`
	ResourceName   string `json:"resource_name"`
	ResourceHidden bool   `json:"resource_hidden,omitempty"`
	DocumentID     string `json:"document_id"`
	DocumentName   string `json:"document_name"`
	DocumentHidden bool   `json:"document_hidden,omitempty"`
	Version        string `json:"version"`
}

// pageDoc finds the page document a call means: docID, or the resource's
// first page document.
func pageDoc(r *lk.Resource, docID string) (*lk.Document, error) {
	for i := range r.Documents {
		d := &r.Documents[i]
		// A blank document becomes a page on its first write.
		isPage := d.Type == lk.DocumentPage || d.Type == lk.DocumentBlank
		if docID == "" && isPage || docID != "" && d.ID == docID {
			if !isPage {
				return nil, fmt.Errorf("document %s of %q is a %s document, not a page", d.ID, r.Name, d.Type)
			}
			return d, nil
		}
	}
	if docID == "" {
		return nil, fmt.Errorf("resource %q (%s) has no page document", r.Name, r.ID)
	}
	return nil, fmt.Errorf("resource %q (%s) has no document %s", r.Name, r.ID, docID)
}

func (s *server) readPage(ctx context.Context, c *lk.Client, in ReadPageIn) (toolResult[PageInfo], error) {
	var zero toolResult[PageInfo]
	r, err := c.Resources.Get(ctx, in.ResourceID)
	if err != nil {
		return zero, err
	}
	d, err := pageDoc(r, in.DocumentID)
	if err != nil {
		return zero, err
	}
	ref := lk.DocRef{ResourceID: r.ID, DocumentID: d.ID}
	db, err := c.Documents.GetBlocks(ctx, ref)
	if err != nil {
		return zero, err
	}
	md, err := markdown.ToMarkdown(db.Blocks, markdown.ToOptions{IDs: in.IDs})
	if err != nil {
		return zero, err
	}
	info := PageInfo{
		ResourceID: r.ID, ResourceName: r.Name, ResourceHidden: r.IsHidden,
		DocumentID: d.ID, DocumentName: d.Name, DocumentHidden: d.IsHidden, Version: db.Version,
	}
	return toolResult[PageInfo]{out: info, text: pageHeader(info) + "\n\n" + md}, nil
}

// pageHeader is the one-line description of a page that starts a tool's
// text output.
func pageHeader(p PageInfo) string {
	var hidden []string
	if p.ResourceHidden {
		hidden = append(hidden, "resource hidden from players")
	}
	if p.DocumentHidden {
		hidden = append(hidden, "document hidden from players")
	}
	h := fmt.Sprintf("%s › %s (resource %s, document %s, version %s)", p.ResourceName, p.DocumentName, p.ResourceID, p.DocumentID, p.Version)
	if len(hidden) > 0 {
		h += " [" + strings.Join(hidden, "; ") + "]"
	}
	return h
}

// maxQuery is the longest search query the API takes (lk.SearchParams).
const maxQuery = 500

// SearchIn is search's input.
type SearchIn struct {
	ProjectArg
	Query string `json:"query" jsonschema:"text to find in resource names, aliases and page content (1-500 characters)"`
	Limit int    `json:"limit,omitempty" jsonschema:"number of hits, 1-100; omit for the server default (32)"`
}

// SearchHitOut is one search hit. DocumentID is empty when the resource
// matched by name or alias.
type SearchHitOut struct {
	ResourceID   string `json:"resource_id"`
	ResourceName string `json:"resource_name"`
	DocumentID   string `json:"document_id,omitempty"`
	DocumentName string `json:"document_name,omitempty"`
}

// SearchOut is search's output.
type SearchOut struct {
	Hits []SearchHitOut `json:"hits"`
}

func (s *server) search(ctx context.Context, c *lk.Client, in SearchIn) (toolResult[SearchOut], error) {
	var zero toolResult[SearchOut]
	if strings.TrimSpace(in.Query) == "" {
		return zero, fmt.Errorf("query is empty. Hint: pass the text to search for")
	}
	if n := utf8.RuneCountInString(in.Query); n > maxQuery {
		return zero, fmt.Errorf("query is %d characters; the limit is %d. Hint: search for a shorter phrase", n, maxQuery)
	}
	if err := checkPageLimit(in.Limit); err != nil {
		return zero, err
	}
	p, err := c.Search.Search(ctx, lk.SearchParams{Query: in.Query, Limit: in.Limit})
	if err != nil {
		return zero, err
	}
	out := SearchOut{Hits: []SearchHitOut{}}
	var b strings.Builder
	for _, h := range p.Items {
		hit := SearchHitOut{ResourceID: h.Resource.ID, ResourceName: h.Resource.Name}
		fmt.Fprintf(&b, "- %s (%s)", h.Resource.Name, h.Resource.ID)
		if d := h.Document; d != nil {
			hit.DocumentID, hit.DocumentName = d.ID, d.Name
			fmt.Fprintf(&b, " › %s (%s)", d.Name, d.ID)
		}
		b.WriteString("\n")
		out.Hits = append(out.Hits, hit)
	}
	if len(out.Hits) == 0 {
		fmt.Fprintf(&b, "No results for %q.", in.Query)
	} else {
		fmt.Fprintf(&b, "%d result(s).", len(out.Hits))
	}
	return toolResult[SearchOut]{out: out, text: b.String()}, nil
}

// ListResourcesIn is list_resources' input.
type ListResourcesIn struct {
	ProjectArg
	ParentID string `json:"parent_id,omitempty" jsonschema:"list this resource's direct children"`
	Root     bool   `json:"root,omitempty" jsonschema:"list only top-level resources (not with parent_id)"`
	Cursor   string `json:"cursor,omitempty" jsonschema:"next_cursor from the previous call, with the same filters"`
	Limit    int    `json:"limit,omitempty" jsonschema:"page size, 1-100; omit for the server default (50)"`
}

// DocSummaryOut is a document of a resource.
type DocSummaryOut struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Type   string `json:"type"`
	Hidden bool   `json:"hidden,omitempty"`
	// Rank orders the tabs (update_document rank); FullWidth is the
	// document's full-width layout.
	Rank      string `json:"rank,omitempty"`
	FullWidth bool   `json:"full_width,omitempty"`
	// CalendarID is a timeline's calendar.
	CalendarID string `json:"calendar_id,omitempty"`
}

// ResourceItemOut is one resource of list_resources.
type ResourceItemOut struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	ParentID    string          `json:"parent_id,omitempty"`
	Tags        []string        `json:"tags,omitempty"`
	Hidden      bool            `json:"hidden,omitempty"`
	HasChildren bool            `json:"has_children,omitempty"`
	Documents   []DocSummaryOut `json:"documents"`
	// Rank orders siblings in the sidebar: compare as plain strings.
	Rank      string `json:"rank,omitempty"`
	IconGlyph string `json:"icon_glyph,omitempty"`
	IconColor string `json:"icon_color,omitempty"`
	IconShape string `json:"icon_shape,omitempty"`
	IconSize  string `json:"icon_size,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// ListResourcesOut is list_resources' output.
type ListResourcesOut struct {
	Resources  []ResourceItemOut `json:"resources"`
	HasMore    bool              `json:"has_more,omitempty"`
	NextCursor string            `json:"next_cursor,omitempty"`
}

func (s *server) listResources(ctx context.Context, c *lk.Client, in ListResourcesIn) (toolResult[ListResourcesOut], error) {
	var zero toolResult[ListResourcesOut]
	if in.Root && in.ParentID != "" {
		return zero, fmt.Errorf("pass parent_id or root, not both")
	}
	if err := checkPageLimit(in.Limit); err != nil {
		return zero, err
	}
	params := lk.ResourceListParams{ParentID: in.ParentID, Limit: in.Limit, Cursor: in.Cursor}
	if in.Root {
		params.ParentID = lk.ParentRoot
	}
	p, err := c.Resources.List(ctx, params)
	if err != nil {
		return zero, err
	}
	out := ListResourcesOut{Resources: []ResourceItemOut{}, HasMore: p.HasMore, NextCursor: p.NextCursor}
	var b strings.Builder
	items := p.Items
	if params.ParentID != "" {
		// Siblings in sidebar order: by rank as plain strings (G§Resource
		// order). Only one parent's children share an order.
		items = slices.Clone(items)
		slices.SortStableFunc(items, func(a, b lk.ResourceListItem) int { return strings.Compare(a.Rank, b.Rank) })
		b.WriteString("In sidebar order (by rank):\n")
	}
	for _, r := range items {
		it := ResourceItemOut{ID: r.ID, Name: r.Name, ParentID: r.ParentID, Tags: r.Tags, Hidden: r.IsHidden,
			HasChildren: r.HasChildren, Documents: []DocSummaryOut{}, Rank: r.Rank,
			IconGlyph: r.IconGlyph, IconColor: r.IconColor, IconShape: string(r.IconShape), IconSize: string(r.IconSize)}
		if !r.UpdatedAt.IsZero() {
			it.UpdatedAt = r.UpdatedAt.Format(time.RFC3339)
		}
		fmt.Fprintf(&b, "- %s (%s) rank %s%s", r.Name, r.ID, orDash(r.Rank), listFlags(flagIf(r.IsHidden, "hidden"), flagIf(r.HasChildren, "has children")))
		if r.IconGlyph != "" {
			fmt.Fprintf(&b, " icon %s", r.IconGlyph)
		}
		if len(r.Tags) > 0 {
			fmt.Fprintf(&b, " tags: %s;", strings.Join(r.Tags, ", "))
		}
		var docs []string
		for _, d := range r.Documents {
			it.Documents = append(it.Documents, DocSummaryOut{ID: d.ID, Name: d.Name, Type: string(d.Type)})
			docs = append(docs, fmt.Sprintf("%s (%s, %s)", d.Name, d.Type, d.ID))
		}
		if len(docs) > 0 {
			fmt.Fprintf(&b, " docs: %s", strings.Join(docs, ", "))
		}
		b.WriteString("\n")
		out.Resources = append(out.Resources, it)
	}
	pagedFooter(&b, len(out.Resources), "resource(s)", p.NextCursor, p.HasMore)
	return toolResult[ListResourcesOut]{out: out, text: b.String()}, nil
}

// GetResourceIn is get_resource's input.
type GetResourceIn struct {
	ProjectArg
	ResourceID string `json:"resource_id" jsonschema:"the resource (wiki entry) id"`
}

// PropertySummaryOut identifies a sidebar property; its content is only in the
// text output.
type PropertySummaryOut struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Title  string `json:"title,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}

// ResourceAncestorOut is an ancestor of a resource.
type ResourceAncestorOut struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GetResourceOut is get_resource's output.
type GetResourceOut struct {
	ID         string                `json:"id"`
	Name       string                `json:"name"`
	ParentID   string                `json:"parent_id,omitempty"`
	Ancestors  []ResourceAncestorOut `json:"ancestors,omitempty"`
	Tags       []string              `json:"tags"`
	Aliases    []string              `json:"aliases"`
	Hidden     bool                  `json:"hidden,omitempty"`
	Locked     bool                  `json:"locked,omitempty"`
	Documents  []DocSummaryOut       `json:"documents"`
	Properties []PropertySummaryOut  `json:"properties"`
	Rank       string                `json:"rank,omitempty"`
	IconGlyph  string                `json:"icon_glyph,omitempty"`
	IconColor  string                `json:"icon_color,omitempty"`
	IconShape  string                `json:"icon_shape,omitempty"`
	IconSize   string                `json:"icon_size,omitempty"`
	ImageURL   string                `json:"image_url,omitempty"`
	// PropertyBarOpen is whether the property sidebar starts open. It is
	// read-only: the API rejects writes, so only the app changes it (DECISIONS.md D-024).
	PropertyBarOpen bool       `json:"property_bar_open"`
	Banner          *BannerOut `json:"banner,omitempty"`
	// Cover is read-only: no API write takes it (DECISIONS.md D-026).
	Cover *CoverOut `json:"cover,omitempty"`
	// Permissions are access levels by role or user id (0 no access, 1 can
	// read, 2 can edit, 3 full access, 4 defer to role, 5 inherit).
	Permissions map[string]int `json:"permissions,omitempty"`
}

// BannerOut is a resource's banner.
type BannerOut struct {
	Enabled   bool    `json:"enabled"`
	URL       string  `json:"url"`
	YPosition float64 `json:"y_position"`
}

// CoverOut is a resource's cover image.
type CoverOut struct {
	ID         string    `json:"id"`
	Type       string    `json:"type"`
	DocumentID string    `json:"document_id,omitempty"`
	URL        string    `json:"url"`
	Origin     []float64 `json:"origin,omitempty"`
	Scale      *float64  `json:"scale,omitempty"`
}

func (s *server) getResource(ctx context.Context, c *lk.Client, in GetResourceIn) (toolResult[GetResourceOut], error) {
	var zero toolResult[GetResourceOut]
	if in.ResourceID == "" {
		return zero, fmt.Errorf("resource_id is empty. Hint: find it with search or list_resources")
	}
	r, err := c.Resources.Get(ctx, in.ResourceID)
	if err != nil {
		return zero, err
	}
	out := GetResourceOut{ID: r.ID, Name: r.Name, ParentID: r.ParentID, Tags: stringsOrEmpty(r.Tags), Aliases: stringsOrEmpty(r.Aliases),
		Hidden: r.IsHidden, Locked: r.IsLocked, Documents: []DocSummaryOut{}, Properties: []PropertySummaryOut{}}
	var b strings.Builder
	fmt.Fprintf(&b, "%s (resource %s)%s\n", r.Name, r.ID, listFlags(flagIf(r.IsHidden, "hidden from players"), flagIf(r.IsLocked, "locked")))
	if len(r.Ancestors) > 0 {
		var path []string
		for _, a := range r.Ancestors {
			out.Ancestors = append(out.Ancestors, ResourceAncestorOut{ID: a.ID, Name: a.Name})
			path = append(path, fmt.Sprintf("%s (%s)", a.Name, a.ID))
		}
		fmt.Fprintf(&b, "Parent path: %s\n", strings.Join(path, " › "))
	} else if r.ParentID != "" {
		fmt.Fprintf(&b, "Parent: %s\n", r.ParentID)
	} else {
		b.WriteString("Parent: none (top level)\n")
	}
	if len(r.Tags) > 0 {
		fmt.Fprintf(&b, "Tags: %s\n", strings.Join(r.Tags, ", "))
	}
	if len(r.Aliases) > 0 {
		fmt.Fprintf(&b, "Aliases: %s\n", strings.Join(r.Aliases, ", "))
	}
	out.Rank, out.IconGlyph, out.IconColor, out.IconShape, out.IconSize, out.ImageURL =
		r.Rank, r.IconGlyph, r.IconColor, string(r.IconShape), string(r.IconSize), r.ImageURL
	out.PropertyBarOpen = r.ShowPropertyBar
	fmt.Fprintf(&b, "Sidebar rank: %s\n", orDash(r.Rank))
	if r.IconGlyph != "" || r.IconShape != "" {
		fmt.Fprintf(&b, "Icon: glyph %s, colour %s, shape %s, size %s\n", orDash(r.IconGlyph), orDash(r.IconColor), orDash(string(r.IconShape)), orDash(string(r.IconSize)))
	}
	if r.ImageURL != "" {
		fmt.Fprintf(&b, "Image: %s\n", r.ImageURL)
	}
	if r.Banner != nil {
		out.Banner = &BannerOut{Enabled: r.Banner.Enabled, URL: r.Banner.URL, YPosition: r.Banner.YPosition}
		fmt.Fprintf(&b, "Banner: %s (enabled %t, y %g%%)\n", r.Banner.URL, r.Banner.Enabled, r.Banner.YPosition)
	}
	if cv := r.Cover; cv != nil {
		out.Cover = &CoverOut{ID: cv.ID, Type: cv.Type, DocumentID: cv.DocumentID, URL: cv.URL, Origin: cv.Origin}
		if sc, ok := cv.Scale.Get(); ok {
			out.Cover.Scale = &sc
		}
		fmt.Fprintf(&b, "Cover (read-only): %s\n", cv.URL)
	}
	if len(r.Permissions) > 0 {
		out.Permissions = map[string]int{}
		var ps []string
		for k, v := range r.Permissions {
			out.Permissions[k] = int(v)
			ps = append(ps, fmt.Sprintf("%s=%d", k, v))
		}
		slices.Sort(ps)
		fmt.Fprintf(&b, "Permissions (0 none, 1 read, 2 edit, 3 full, 4 role, 5 inherit): %s\n", strings.Join(ps, ", "))
	}
	fmt.Fprintf(&b, "Property sidebar: %s by default (set only in the LegendKeeper app; the API can't change it)\n",
		map[bool]string{true: "open", false: "closed"}[r.ShowPropertyBar])
	b.WriteString("Documents (tabs, in order):\n")
	docs := slices.Clone(r.Documents)
	slices.SortStableFunc(docs, func(a, b lk.Document) int { return strings.Compare(a.Rank, b.Rank) })
	for _, d := range docs {
		out.Documents = append(out.Documents, DocSummaryOut{ID: d.ID, Name: d.Name, Type: string(d.Type), Hidden: d.IsHidden,
			Rank: d.Rank, FullWidth: d.IsFullWidth, CalendarID: d.CalendarID})
		fmt.Fprintf(&b, "- %s (%s, %s) rank %s%s\n", d.Name, d.Type, d.ID, orDash(d.Rank),
			listFlags(flagIf(d.IsHidden, "hidden from players"), flagIf(d.IsFullWidth, "full width")))
	}
	if len(r.Documents) == 0 {
		b.WriteString("- none\n")
	}
	var hidden []string
	for _, p := range r.Properties {
		po := propertySummary(p)
		out.Properties = append(out.Properties, po)
		if po.Hidden {
			hidden = append(hidden, fmt.Sprintf("%s (%s)", orDash(po.Title), po.ID))
		}
	}
	if len(r.Properties) == 0 {
		b.WriteString("Sidebar properties: none.")
		return toolResult[GetResourceOut]{out: out, text: b.String()}, nil
	}
	md, err := markdown.ToMarkdown(blocks.List{&blocks.InfoboxBlock{Rows: r.Properties}}, markdown.ToOptions{})
	if err != nil {
		return zero, err
	}
	fmt.Fprintf(&b, "Sidebar properties (%d), as LK Markdown; isHidden marks DM-only content:\n", len(r.Properties))
	if len(hidden) > 0 {
		fmt.Fprintf(&b, "Hidden from players: %s\n", strings.Join(hidden, ", "))
	} else {
		b.WriteString("Hidden from players: none (every property is player-visible)\n")
	}
	b.WriteString("\n" + md)
	return toolResult[GetResourceOut]{out: out, text: b.String()}, nil
}

// propertyOut describes a property without its content.
func propertySummary(p blocks.Property) PropertySummaryOut {
	po := PropertySummaryOut{ID: p.NodeID(), Kind: string(p.Kind())}
	if e := p.PropertyEnvelope(); e != nil {
		po.Title = e.Title.Or("")
		po.Hidden = e.IsHidden.Or(false)
		return po
	}
	if rp, ok := p.(*blocks.RawProperty); ok {
		var v struct {
			Title    string `json:"title"`
			IsHidden bool   `json:"isHidden"`
		}
		_ = json.Unmarshal(rp.JSON, &v)
		po.Title, po.Hidden = v.Title, v.IsHidden
	}
	return po
}

func stringsOrEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ListTagsIn is list_tags' input.
type ListTagsIn struct {
	ProjectArg
}

// TagCountOut is a tag and how many resources carry it.
type TagCountOut struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// ListTagsOut is list_tags' output.
type ListTagsOut struct {
	Tags []TagCountOut `json:"tags"`
}

func (s *server) listTags(ctx context.Context, c *lk.Client, _ ListTagsIn) (toolResult[ListTagsOut], error) {
	var zero toolResult[ListTagsOut]
	p, err := c.Tags.List(ctx)
	if err != nil {
		return zero, err
	}
	out := ListTagsOut{Tags: []TagCountOut{}}
	var b strings.Builder
	for _, t := range p.Items {
		out.Tags = append(out.Tags, TagCountOut{Tag: t.Tag, Count: t.Count})
		fmt.Fprintf(&b, "- %s (%d)\n", t.Tag, t.Count)
	}
	fmt.Fprintf(&b, "%d tag(s).", len(out.Tags))
	return toolResult[ListTagsOut]{out: out, text: b.String()}, nil
}

// ListAssetsIn is list_assets' input.
type ListAssetsIn struct {
	ProjectArg
	FolderID string `json:"folder_id,omitempty" jsonschema:"list this folder's direct contents; omit for the root"`
	Cursor   string `json:"cursor,omitempty" jsonschema:"next_cursor from the previous call, with the same folder_id and limit"`
	Limit    int    `json:"limit,omitempty" jsonschema:"page size, 1-100; omit for the server default (50)"`
}

// AssetItemOut is one asset.
type AssetItemOut struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	FolderID string `json:"folder_id,omitempty"`
	URL      string `json:"url,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	Hidden   bool   `json:"hidden,omitempty"`
	// Description is the asset's description.
	Description string `json:"description,omitempty"`
}

func assetItem(a lk.Asset) AssetItemOut {
	return AssetItemOut{ID: a.ID, Name: a.Name, Type: string(a.Type), FolderID: a.FolderID,
		URL: a.URL, Width: a.Width, Height: a.Height, Hidden: a.IsHidden, Description: a.Description}
}

func assetLine(b *strings.Builder, a lk.Asset) {
	fmt.Fprintf(b, "- %s (%s) %s", a.Name, a.ID, a.Type)
	if a.Width > 0 && a.Height > 0 {
		fmt.Fprintf(b, " %dx%d", a.Width, a.Height)
	}
	b.WriteString(listFlags(flagIf(a.IsHidden, "hidden")))
	if a.URL != "" {
		fmt.Fprintf(b, " %s", a.URL)
	}
	if a.Description != "" {
		fmt.Fprintf(b, " — %s", a.Description)
	}
	b.WriteString("\n")
}

// ListAssetsOut is list_assets' output.
type ListAssetsOut struct {
	Assets     []AssetItemOut `json:"assets"`
	HasMore    bool           `json:"has_more,omitempty"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

func (s *server) listAssets(ctx context.Context, c *lk.Client, in ListAssetsIn) (toolResult[ListAssetsOut], error) {
	var zero toolResult[ListAssetsOut]
	if err := checkPageLimit(in.Limit); err != nil {
		return zero, err
	}
	params := lk.AssetListParams{FolderID: in.FolderID, Limit: in.Limit, Cursor: in.Cursor}
	p, err := c.Assets.List(ctx, params)
	if err != nil {
		return zero, err
	}
	out := ListAssetsOut{Assets: []AssetItemOut{}, HasMore: p.HasMore, NextCursor: p.NextCursor}
	var b strings.Builder
	for _, a := range p.Items {
		out.Assets = append(out.Assets, assetItem(a))
		assetLine(&b, a)
	}
	pagedFooter(&b, len(out.Assets), "asset(s)", p.NextCursor, p.HasMore)
	return toolResult[ListAssetsOut]{out: out, text: b.String()}, nil
}
