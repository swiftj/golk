# Fetched sources

| Field | Value |
|---|---|
| Fetch date | 2026-12-10 (`openapi.json`); 2026-10-23 (the three guide pages) |
| `openapi.json` source | https://www.legendkeeper.com/api/v3/openapi.json |
| `openapi` (spec dialect) | 3.1.0 |
| `info.version` | 3.0.0 |
| `openapi.json` sha256 | `b8f18cc9c6fe1f8a44568084738da83fec00a854dab8606023dafd9bd289ea6e` |
| `sdk-guide.md` source | https://www.legendkeeper.com/developers/guide/ |
| `style-guide.md` source | https://www.legendkeeper.com/developers/style/ |
| `quickstart.md` source | https://www.legendkeeper.com/developers/quickstart/ |

`openapi.json` is stored byte-for-byte as served; never reformat it.

The three Markdown files were converted from the HTML pages with
`github.com/JohannesKaufmann/html-to-markdown/v2` (a throwaway tool, not a
repo dependency). Only the page's `<main>` element was converted; navigation,
scripts and buttons were stripped. Treat them as read-only copies — re-fetch
rather than hand-edit.

Verify:

```sh
shasum -a 256 docs/legendkeeper/openapi.json
```
