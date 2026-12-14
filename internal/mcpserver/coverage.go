package mcpserver

// apiCoverage maps every operation of the LegendKeeper v3 API
// (docs/legendkeeper/openapi.json) to the lk-mcp tools that perform it,
// and each of its request fields (body and query) to the tool parameter
// that carries it, as "tool.param" ("a|b" when either does). TestCoverage
// fails when the spec has an operation or field this table doesn't map,
// or when a mapped tool or parameter doesn't exist; docs/API_COVERAGE.md is
// generated from it (D-021).
var apiCoverage = map[string]opCoverage{
	// Projects
	"listProjects": {Tools: []string{"list_projects"}, Internal: map[string]string{
		"cursor": "the SDK pages projects itself when it resolves a key's project", "limit": "as cursor"}},
	"getProject": {Tools: []string{"list_projects"}},

	// Resources
	"listResources": {Tools: []string{"list_resources"}, Fields: map[string]string{
		"cursor": "list_resources.cursor", "limit": "list_resources.limit", "parentId": "list_resources.parent_id|root"}},
	"createResource": {Tools: []string{"create_resource"}, Fields: fields("create_resource", map[string]string{
		"name": "name", "parentId": "parent_id", "tags": "tags", "aliases": "aliases", "iconGlyph": "icon_glyph", "iconColor": "icon_color",
		"iconShape": "icon_shape", "iconSize": "icon_size", "isHidden": "is_hidden", "isLocked": "is_locked", "banner": "banner", "id": "id",
		"documents": "documents|page_markdown", "after": "after", "before": "before"})},
	"createManyResources": {Tools: []string{"create_resources"}, Fields: map[string]string{"resources": "create_resources.resources"}},
	"getResource":         {Tools: []string{"get_resource"}},
	"updateResource": {Tools: []string{"update_resource"}, Fields: fields("update_resource", map[string]string{
		"name": "name", "tags": "tags", "aliases": "aliases", "iconGlyph": "icon_glyph", "iconColor": "icon_color", "iconShape": "icon_shape",
		"iconSize": "icon_size", "isHidden": "is_hidden", "isLocked": "is_locked", "banner": "banner", "permissions": "permissions"})},
	"deleteResource":  {Tools: []string{"delete_resource"}, Fields: map[string]string{"cascade": "delete_resource.cascade"}},
	"moveResource":    {Tools: []string{"update_resource"}, Fields: fields("update_resource", map[string]string{"parentId": "parent_id|move_to_root", "after": "after", "before": "before"})},
	"restoreResource": {Tools: []string{"restore_resource"}},

	// Templates
	"listTemplates": {Tools: []string{"list_templates"}, Fields: map[string]string{"cursor": "list_templates.cursor", "limit": "list_templates.limit"}},
	"saveResourceAsTemplate": {Tools: []string{"save_as_template"}, Fields: fields("save_as_template", map[string]string{
		"id": "id", "name": "name", "includeChildren": "include_children", "after": "after", "before": "before"})},
	"createResourceFromTemplate": {Tools: []string{"create_from_template"}, Fields: fields("create_from_template", map[string]string{
		"templateId": "template_id", "id": "id", "name": "name", "parentId": "parent_id", "includeChildren": "include_children", "after": "after", "before": "before"})},

	// Documents
	"listDocuments": {Tools: []string{"get_resource"}},
	"createDocument": {Tools: []string{"create_document"}, Fields: fields("create_document", map[string]string{
		"name": "name", "type": "type", "isHidden": "is_hidden", "isFullWidth": "is_full_width", "calendarId": "calendar_id"})},
	"getDocument": {Tools: []string{"read_map", "read_timeline"}},
	"updateDocument": {Tools: []string{"update_document", "set_map_image"}, Fields: map[string]string{
		"name": "update_document.name", "rank": "update_document.rank", "isHidden": "update_document.is_hidden", "isFullWidth": "update_document.is_full_width",
		"calendarId": "update_document.calendar_id", "sources": "update_document.sources", "mapImage": "set_map_image.asset_id"}},
	"deleteDocument":        {Tools: []string{"delete_document"}},
	"restoreDocument":       {Tools: []string{"restore_document"}},
	"assignBlockIds":        {Tools: []string{"assign_block_ids"}},
	"getDocumentBlocks":     {Tools: []string{"read_page"}},
	"replaceDocumentBlocks": {Tools: []string{"edit_page", "auto_link", "repair_mentions"}, Fields: map[string]string{"blocks": "edit_page.markdown"}},

	// Blocks
	"insertBlock":  {Tools: []string{"insert_block"}, Fields: fields("insert_block", map[string]string{"block": "markdown", "after": "after", "before": "before", "parent": "parent"})},
	"getBlock":     {Tools: []string{"read_block"}},
	"replaceBlock": {Tools: []string{"replace_block"}},
	"updateBlock": {Tools: []string{"update_block"}, Fields: patchFields("update_block.patch", map[string]string{"content": "update_block.patch|content_markdown"},
		"level", "align", "background", "text", "language", "checked", "title", "isTitleHidden", "fill", "tone", "icon", "color", "header", "colspan",
		"rowspan", "start", "width", "url", "alt", "provider", "layout", "display", "rows", "mode", "items", "showText", "showIcon", "showMax",
		"filter", "resourceId", "documentId", "viewport", "displayHeight")},
	"deleteBlock": {Tools: []string{"delete_block"}},
	"moveBlock":   {Tools: []string{"move_block"}, Fields: fields("move_block", map[string]string{"after": "after", "before": "before", "parent": "parent"})},

	// Sidebar properties and infobox properties
	"listProperties":      {Tools: []string{"get_resource"}},
	"createProperty":      {Tools: []string{"set_property"}},
	"getProperty":         {Tools: []string{"get_resource"}},
	"updateProperty":      {Tools: []string{"set_property"}, Fields: propertyFields},
	"deleteProperty":      {Tools: []string{"delete_property"}},
	"listBlockProperties": {Tools: []string{"read_block"}},
	"createBlockProperty": {Tools: []string{"set_property"}},
	"getBlockProperty":    {Tools: []string{"read_block"}},
	"updateBlockProperty": {Tools: []string{"set_property"}, Fields: propertyFields},
	"deleteBlockProperty": {Tools: []string{"delete_property"}},

	// Key-value rows: sidebar properties, keyValue blocks, infobox properties
	"listPropertyRows":       {Tools: []string{"get_resource"}},
	"createPropertyRow":      {Tools: []string{"set_row"}, Fields: rowCreateFields},
	"updatePropertyRow":      {Tools: []string{"set_row"}, Fields: rowUpdateFields},
	"deletePropertyRow":      {Tools: []string{"delete_row"}},
	"listBlockRows":          {Tools: []string{"read_block"}},
	"createBlockRow":         {Tools: []string{"set_row"}, Fields: rowCreateFields},
	"updateBlockRow":         {Tools: []string{"set_row"}, Fields: rowUpdateFields},
	"deleteBlockRow":         {Tools: []string{"delete_row"}},
	"listBlockPropertyRows":  {Tools: []string{"read_block"}},
	"createBlockPropertyRow": {Tools: []string{"set_row"}, Fields: rowCreateFields},
	"updateBlockPropertyRow": {Tools: []string{"set_row"}, Fields: rowUpdateFields},
	"deleteBlockPropertyRow": {Tools: []string{"delete_row"}},

	// Timelines
	"listLanes":   {Tools: []string{"read_timeline"}},
	"createLane":  {Tools: []string{"set_timeline_lane"}, Fields: fields("set_timeline_lane", map[string]string{"id": "id", "name": "name", "rank": "rank", "size": "size", "style": "style"})},
	"getLane":     {Tools: []string{"read_timeline"}},
	"updateLane":  {Tools: []string{"set_timeline_lane"}, Fields: fields("set_timeline_lane", map[string]string{"name": "name", "rank": "rank", "size": "size", "style": "style"})},
	"deleteLane":  {Tools: []string{"delete_timeline_lane"}},
	"listEvents":  {Tools: []string{"read_timeline"}, Fields: map[string]string{"cursor": "read_timeline.cursor", "limit": "read_timeline.limit"}},
	"createEvent": {Tools: []string{"set_timeline_event"}, Fields: fields("set_timeline_event", withEventFields(map[string]string{"id": "id", "type": "type"}))},
	"getEvent":    {Tools: []string{"read_timeline"}},
	"updateEvent": {Tools: []string{"set_timeline_event"}, Fields: fields("set_timeline_event", withEventFields(map[string]string{}))},
	"deleteEvent": {Tools: []string{"delete_timeline_event"}},

	// Maps
	"listFeatures":  {Tools: []string{"read_map"}, Fields: map[string]string{"type": "read_map.type"}},
	"createFeature": {Tools: []string{"set_map_feature"}, Fields: fields("set_map_feature", withFeatureFields(map[string]string{"id": "id"}))},
	"getFeature":    {Tools: []string{"read_map"}},
	"updateFeature": {Tools: []string{"set_map_feature"}, Fields: fields("set_map_feature", withFeatureFields(map[string]string{}))},
	"deleteFeature": {Tools: []string{"delete_map_feature"}},

	// Boards
	"getBoardContent":     {Tools: []string{"read_board"}},
	"listBoardShapes":     {Tools: []string{"read_board"}, Fields: map[string]string{"pageId": "read_board.page_id"}},
	"createBoardShapes":   {Tools: []string{"add_board_shapes"}, Fields: fields("add_board_shapes", map[string]string{"shapes": "shapes", "bindings": "bindings", "assets": "assets"})},
	"updateBoardShapes":   {Tools: []string{"update_board_shapes"}, Fields: map[string]string{"shapes": "update_board_shapes.shapes"}},
	"deleteBoardShapes":   {Tools: []string{"delete_board_shapes"}, Fields: map[string]string{"ids": "delete_board_shapes.ids"}},
	"replaceBoardContent": {Tools: []string{"replace_board"}, Fields: fields("replace_board", map[string]string{"shapes": "shapes", "bindings": "bindings", "assets": "assets"})},

	// Assets
	"listAssets":        {Tools: []string{"list_assets"}, Fields: fields("list_assets", map[string]string{"cursor": "cursor", "limit": "limit", "folderId": "folder_id"})},
	"createAssetFolder": {Tools: []string{"create_asset_folder"}, Fields: fields("create_asset_folder", map[string]string{"name": "name", "folderId": "folder_id"})},
	"createImageUpload": {Tools: []string{"upload_image"}, Fields: fields("upload_image", map[string]string{"contentType": "path", "contentLength": "path", "contentHash": "path"})},
	"createImageAsset":  {Tools: []string{"upload_image"}, Fields: fields("upload_image", map[string]string{"uploadKey": "path", "name": "name", "description": "description", "folderId": "folder_id"})},
	"getAsset":          {Tools: []string{"get_asset"}},
	"updateAsset":       {Tools: []string{"update_asset"}, Fields: fields("update_asset", map[string]string{"name": "name", "description": "description", "folderId": "folder_id|move_to_root", "isHidden": "is_hidden"})},
	"deleteAsset":       {Tools: []string{"delete_asset"}},

	// Members and invites
	"listMembers":  {Tools: []string{"list_members"}},
	"inviteMember": {Tools: []string{"invite_member"}, Fields: map[string]string{"email": "invite_member.email"}},
	"removeMember": {Tools: []string{"remove_member"}},
	"listInvites":  {Tools: []string{"list_invites"}},
	"revokeInvite": {Tools: []string{"revoke_invite"}},

	// Chat (D-026)
	"listChatMessages":   {Tools: []string{"read_chat"}, Fields: map[string]string{"cursor": "read_chat.cursor", "limit": "read_chat.limit"}},
	"getChatUnreadCount": {Tools: []string{"read_chat"}},
	"sendChatMessage":    {Tools: []string{"send_chat_message"}, Fields: map[string]string{"text": "send_chat_message.text"}},
	"toggleChatReaction": {Tools: []string{"react_to_chat_message"}, Fields: map[string]string{"emoji": "react_to_chat_message.emoji"}},
	"deleteChatMessage":  {Tools: []string{"delete_chat_message"}},
	"markChatRead":       {Tools: []string{"mark_chat_read"}},

	// Search, tags, calendars
	"search":         {Tools: []string{"search"}, Fields: map[string]string{"q": "search.query", "limit": "search.limit"}},
	"listTags":       {Tools: []string{"list_tags"}},
	"listCalendars":  {Tools: []string{"list_calendars", "get_calendar"}},
	"createCalendar": {Tools: []string{"create_calendar"}, AllFields: "create_calendar.spec"},
	"updateCalendar": {Tools: []string{"replace_calendar"}, AllFields: "replace_calendar.spec"},
	"deleteCalendar": {Tools: []string{"delete_calendar"}},
}

// opCoverage is how lk-mcp performs one API operation.
type opCoverage struct {
	// Tools perform the operation.
	Tools []string
	// Fields maps each request field to "tool.param" ("tool.a|b" when
	// either parameter carries it).
	Fields map[string]string
	// AllFields is the "tool.param" that carries every request field
	// (a whole calendar spec).
	AllFields string
	// Internal lists fields the SDK or server sets itself, with why.
	Internal map[string]string
}

func fields(tool string, m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = tool + "." + v
	}
	return out
}

// patchFields maps each named field to the patch parameter, plus extra.
func patchFields(param string, extra map[string]string, names ...string) map[string]string {
	out := map[string]string{}
	for _, n := range names {
		out[n] = param
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

var propertyFields = func() map[string]string {
	m := patchFields("set_property.property_markdown", map[string]string{
		"title": "set_property.title", "isTitleHidden": "set_property.is_title_hidden", "isHidden": "set_property.is_hidden",
		"rank": "set_property.rank", "children": "set_property.markdown|property_markdown", "rows": "set_property.rows|property_markdown"},
		"display", "url", "alt", "fill", "mode", "items", "showText", "showIcon", "showMax", "filter", "provider",
		"resourceId", "documentId", "viewport", "displayHeight")
	return m
}()

var rowCreateFields = fields("set_row", map[string]string{"key": "key", "content": "value", "text": "text", "before": "before", "after": "after"})

var rowUpdateFields = fields("set_row", map[string]string{"key": "new_key", "content": "value", "text": "text"})

func withEventFields(m map[string]string) map[string]string {
	for k, v := range map[string]string{"laneId": "lane_id", "name": "name", "start": "start", "end": "end", "formattedStart": "formatted_start",
		"formattedEnd": "formatted_end", "detail": "detail", "uri": "uri", "iconGlyph": "icon_glyph", "color": "color", "imageUrl": "image_url",
		"isHidden": "is_hidden", "showOnCalendar": "show_on_calendar"} {
		m[k] = v
	}
	return m
}

func withFeatureFields(m map[string]string) map[string]string {
	for k, v := range map[string]string{"name": "name", "type": "type", "pos": "pos|pixel", "uri": "uri", "parentId": "parent_id", "rank": "rank",
		"isHidden": "is_hidden", "polygon": "polygon", "polygons": "polygons", "polyline": "polyline", "visibilityRange": "visibility_range"} {
		m[k] = v
	}
	for _, k := range []string{"iconGlyph", "pinImage", "fillOpacity", "labelVisibility", "borderStyle", "fillStyle", "strokeWidth", "strokeStyle",
		"strokeOpacity", "labelSize", "iconShape", "iconSize", "iconColor", "color", "textColor", "textEffect", "textEffectColor"} {
		m[k] = "style"
	}
	return m
}
