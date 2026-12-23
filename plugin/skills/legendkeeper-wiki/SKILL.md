---
name: legendkeeper-wiki
description: Read and edit a LegendKeeper world wiki through the lk-mcp tools. Use when the user asks to look up, create, update, reorder, reorganise, hide or delete wiki entries (resources), their pages, blocks, tabs, sidebar properties, infoboxes, tags, icons, images or assets in LegendKeeper, manage the project's members and invites, read or post in the project chat, or mentions their campaign wiki, DM notes or spoilers.
---

# LegendKeeper wiki

The DM's players read this wiki. Never let DM-only content reach a page players can see, and never overwrite the DM's own edits.

## The model

- A **resource** is a wiki entry in the sidebar. It has a name, tags, aliases, a parent (resources nest), and one or more **documents**, which are its tabs.
- A document is a **page** (text blocks), a **map**, a **time** document (a timeline) or a **board**. A **blank** document becomes whichever kind is written to it first.
- **Sidebar properties** sit beside the page, such as a key-value "Stats" box or a text field.
- **Hidden** content is DM-only: a hidden resource (all of it), a hidden document, a hidden property or infobox row, and anything inside a `:::secret` block. "Hidden" is not inherited; each resource and document has its own flag.

## Finding things

- `search` finds text in names, aliases and pages. `list_resources` walks the tree (pass `parent_id`). `get_resource` shows a resource's documents, tags and properties.
- `read_page` returns a page as LK Markdown with its `version`. `list_tags` and `list_assets` list tags and images.
- Every tool takes an optional `project` when several projects are configured. `list_projects` lists them and says whether the spoiler guard is on. Without `project` a tool works in the main one, so pass it on every call for any other. A project is added in the extension's settings with its own API key; you can't add one by id.

## Editing a page

1. `read_page` the page and keep its `version`.
2. Change the Markdown it returned, keeping everything you aren't changing exactly as it was, including `lk-raw` fences and `::unsupported` lines. They hold content Markdown can't show, and deleting them deletes it.
3. `edit_page` with `base_version` set to that version and the **whole** edited page. Blocks you leave out are deleted.
4. If it says the page changed since it was read, someone edited it in the app. Read it again and redo the change. Never retry with a guessed version.

Use `dry_run: true` first for anything large or destructive. It reports what would change and writes nothing.

**Small edits to one block**: `read_page` with `ids: true` (or `read_block`) shows block ids. Then `insert_block`, `replace_block`, `update_block` (one field, e.g. tick a task with `patch: {checked: true}`, or `content_markdown`), `move_block` or `delete_block`, each with the page `version`. Each returns the new version for the next edit. A page written in the app long ago may need `assign_block_ids` once first.

## Ordering the sidebar and tabs

- `list_resources` with `parent_id` lists siblings in sidebar order and shows each one's `rank`.
- To reorder, `update_resource` with `after` or `before` a sibling id. To sort children alphabetically, move each one `after` the previous in turn.
- Tabs (documents) are ordered by `update_document rank`; `get_resource` shows each tab's rank.

## LK Markdown cheatsheet

Standard Markdown (CommonMark plus GFM tables, task lists and strikethrough) for paragraphs, headings, lists, quotes, code and images. LegendKeeper blocks are directives:

```
:::secret
Only the DM sees this. The Lich is not really gone.
:::

:::callout tone=warning
Beware the **Lich**.
:::

:::expand title="Rumours"
Body Markdown.
:::

:::keyvalue title=Stats
- Species :: Magic dog
:::
```

- Inline extras: `[x]{underline}`, `[x]{color=#EC4899}`, mentions `[Princess Bubblegum]{mention=<resourceId>}` and inline icons `[]{icon="fas fa-heart"}`. An inline icon names the icon the way LegendKeeper's icon picker does, with its style prefix: `fas fa-` followed by a name `find_icon` returns, such as `fas fa-dragon`. That's unlike an entry's icon glyph, which is the bare name. The server accepts any name without checking it, so a wrong one just shows nothing.
- A line that starts with `::` plus a name is a directive. Write `\::` for literal colons, and `\{` for a literal brace.
- Raw HTML and indented code blocks are errors.
- An error message names the line and how to fix it. Fix the Markdown rather than dropping content.

## Keeping DM content hidden

- **Secrets on a public page** go in a `:::secret` block.
- **A whole DM-only entry** is created with `create_resource is_hidden=true`. A DM-only tab is `create_document is_hidden=true`. A DM-only sidebar box is `set_property is_hidden=true`.
- **Showing something** (`update_resource is_hidden=false`, `update_document is_hidden=false`, `restore_resource`) first checks everything it would reveal.

## The spoiler guard

`list_projects` says whether it is on. Without a terms file it is off, and every write is allowed (full DM access). When it is on, every write is checked against the DM's list of protected terms. A write that would put one on content players can see is refused, and the error lists each term and where it is.

When a write is refused:
- **Don't** rephrase, misspell, split or abbreviate the term to get past the check. That defeats the DM's protection.
- **Do** tell the DM which term was found where, and offer to put that part in a `:::secret` block or a hidden document or resource.

## Linking entries

The API has no auto-linking: a link to another entry is a mention, `[Name]{mention=<resourceId>}`. To link the entry names already on a page, use `auto_link`, not a hand edit.

- **Write a mention as `[Name]{mention=<resourceId>}` and nothing more.** The tools add its label for you. `read_page` shows the stored form, `[Name]{mention=<id> label name="Name"}`; leave that as it is when you edit a page.
- **A mention always displays the entry's current name.** Whatever you put in the brackets is replaced by it, so don't write `[the Hells]{mention=...}` expecting players to read "the Hells". If the sentence needs other wording, write the words as plain text and put the mention elsewhere.
- **The id must be a real entry.** A write with an unknown id is refused, with the id and the line. Find ids with `search` or `list_resources`.
- **Blank links on older pages:** if players see gaps where links should be ("One of , called..."), run `repair_mentions` with `resource_id` for that entry, or with `all: true` for the whole project. With `all` it only reports until you pass `confirm: true`, and it checks 100 pages a call: pass the `next_after` it returns as `after` to continue. Show the user the dry-run report before confirming.

- Run it with `dry_run: true` first and show the user the links it would make, then run it for real. It works on one page per call.
- It links the first plain-text occurrence of each entry's name or alias, skips entries the page already mentions, and never changes the page's text. `every_occurrence` links every one, and `include_headings` includes headings. `targets` limits it to some entries.
- It reports, rather than links: names several entries share, hidden entries on a page players can see, and names in bold or other formatted text. Link those by hand with `edit_page` if the user wants them.
- When you write a new page yourself, put mentions in as you write. `auto_link` is for pages that already exist.

## Settings only the app can change

Whether a resource's **property sidebar starts open or closed** shows in `get_resource` ("Property sidebar: open/closed by default", `property_bar_open`). The LegendKeeper API can read it but not set it: it rejects the field on create and update. To change it, the DM toggles it in the LegendKeeper app. Say so plainly, and offer to list which entries are open or closed, so they know which ones to change.

## Properties and infoboxes

- `set_property` sets a sidebar property by title: `markdown` (a text field), `rows` (key-value), or `property_markdown` for **any kind**, written as `get_resource` shows it, e.g.:

  ```
  :::meter mode=bar title=Vitals
  - HP :: 3/5 icon=heart
  :::
  ```

  Use `rank` to move an existing property, and `after`/`before` to place a new one.
- With `document_id` and `block_id`, `set_property` and `delete_property` work on an **infobox** inside a page.
- `set_row` / `delete_row` change one key-value row without touching the others. They work on a sidebar property (`property_id`), a keyValue block (`document_id` + `block_id`), or an infobox property (all three).

## Icons

`icon_glyph` (on resources, map pins and timeline events) is a **Font Awesome 6** icon name: lowercase, no `fa-` prefix. Brand icons don't work.

- **Look names up with `find_icon`** rather than guessing. Search by what the icon should show (`king`, `tavern`, `ship`), or browse a category. It searches all 1,402 free icons, and every name it returns works.
- The server fixes `fa-` prefixes, capitals and old Font Awesome 5 names (`home` → `house`).
- Some good ones for a world wiki:
  - **People:** user person person-dress user-tie user-secret user-ninja user-shield hat-wizard people-group users crown
  - **Places:** chess-rook dungeon tower-observation city tree-city mountain-city house house-chimney tent campground church place-of-worship landmark monument archway bridge shop building-columns school
  - **Land and sea:** mountain mountain-sun volcano tree water globe map map-location-dot location-dot anchor ship sailboat compass
  - **Factions and faiths:** shield shield-halved flag ankh cross yin-yang star-of-david dharmachakra om peace masks-theater
  - **Creatures:** dragon horse horse-head cat dog spider crow dove fish frog paw ghost skull skull-crossbones bone
  - **Items:** hammer wand-sparkles wand-magic-sparkles bomb ring gem coins sack-dollar key scroll book book-open book-skull flask feather dice-d20
  - **Events and ideas:** fire bolt explosion snowflake sun moon star hourglass calendar-days eye heart heart-crack trophy music utensils beer-mug-empty hand-fist scale-balanced gavel
- Use one glyph and `icon_color` (`#RRGGBB`) for every resource of the same kind.

## Banners

LegendKeeper draws a banner at the page's full width and at most 300 pixels tall. An image that comes out taller loses its top and bottom; its sides are never cut. So a 16:9 image shows only a third of its height on a wide screen, and no setting in the app brings the rest back. The bottom 40% of a banner also fades under the page title, and it is served at most 1920 pixels wide.

- **The ideal banner is 1920x600 (3.2:1).** When you make, generate or choose banner art, get it at that shape before uploading: it then needs no fitting, no fill and no cut. Keep the subject in the middle of the height, since wide screens trim the top and bottom, and put no text in the image.
- **For art of any other shape, upload with `banner_fit: "whole"`.** `upload_image` then keeps all of the image on a 1920x600 canvas, the banner's shape on a laptop, and fills the space beside it with a blurred copy. A laptop shows all of it; a large monitor still cuts some of its top and bottom.
- **Use `banner_fit: "crop"` only when the user asks to fill the banner edge to edge.** It cuts what overhangs the canvas, around `focus_x` and `focus_y` (percentages of the image; default 50, 50). Use `dry_run` first and tell the user what would be cut.
- **Then set it:** `update_resource` with `banner: {url, y_position: 50}`. `y_position` is a percentage: 0 keeps the top of the image, 100 the bottom. It only matters where the image is cut.

## Other tools

- **Resources:** `create_resource` (with `page_markdown`, or `documents` of any type), `create_resources` (up to 100 at once), `update_resource` (rename, tags, aliases, icon, lock, banner, permissions, move, reorder, hide or show), `delete_resource` (`cascade` for children; dry run first) and `restore_resource`.
- **Documents:** `create_document` (page, map, time, board or blank), `update_document` (rename, hide or show, tab order, full width), `delete_document` and `restore_document`.
- **Sidebar properties:** `set_property` (by title; Markdown or rows) and `delete_property`.
- **Asset library:** `list_assets`, `get_asset`, `create_asset_folder` and `update_asset` (rename, describe, move, hide).
- **Images:** `upload_image` (from a local file path), then use the returned URL in `![alt](url)`. Only this project's asset URLs are accepted. To replace an image, upload the new one, swap its URL into the page with `edit_page`, then remove the old one with `delete_asset` (use `list_assets` to find it, and dry run first). A deleted image stays on pages that already show it, but can't be added anywhere new.

For maps, timelines, calendars, templates and boards, see the legendkeeper-worldbuilding skill.

## When a tool call hangs

Claude Desktop may ask the user to approve a tool call before it runs. lk-mcp answers in a few seconds, so a call that gets no result for minutes, often ending after about 4 minutes, is almost always an **approval prompt nobody answered** that then expired. The call never reached the server, so nothing was written.

- Don't blame the server or ask for a restart. Tell the user the call is waiting on (or expired at) their approval, ask them to approve it, and retry once they're back.
- Suggest they set the tools they use often to "Always allow" in the LegendKeeper extension's settings, so later calls don't wait.
- A real server-side failure comes back quickly as an error with a code and a request ID.

## Members and invites

`list_members` and `list_invites` show who can read the wiki. `invite_member` emails someone an invite, and `remove_member` and `revoke_invite` take access away. These change who your players are, so **always confirm with the user before inviting, removing or revoking**, and dry run first.

## Project chat

- **Reading:** `read_chat` shows the project chat, newest first. It gives each message's id, author, time and reactions, and how many messages are unread for this key. Pass `cursor` to read older messages.
- **Who reads it:** every member reads the chat, players included. So treat everything you post as player-visible.
  - Never post DM-only information.
  - Show the user the exact text and get their OK before `send_chat_message`.
  - The spoiler guard checks every message.
- **Sender:** a message you send shows in the app as sent via the API key, not as the DM.
- **Other writes:**
  - `react_to_chat_message` toggles an emoji: calling it again removes the reaction.
  - `delete_chat_message` needs an admin key; confirm with the user first.
  - `mark_chat_read` clears this key's unread count only.
- **When chat is off:** if a chat tool answers `NOT_FOUND` for the whole chat, chat is switched off for the project (LegendKeeper's panelChat feature). Only the app can turn it on.
