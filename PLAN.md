# mulch — design & build plan

A minimalist static site generator for an Obsidian digital garden, written in Go.
The guiding principle for every decision below is **simplicity**: the smallest
thing that does the job, the fewest dependencies, one binary, no client-side
framework unless a feature truly needs it.

## 1. What it does

```
content/ (Markdown notes)  ──mulch build──▶  public/ (static HTML + assets)
```

- Parse CommonMark Markdown to HTML.
- Understand Obsidian `[[wikilinks]]`, `[[target|alias]]`, `[[target#heading]]`.
- Read YAML frontmatter.
- Render pages through Go `html/template`.
- Compute **backlinks** (the defining feature of a digital garden).
- Emit a plain folder of files that can be hosted anywhere.

Explicit non-goals for v1: plugins, themes, config-file sprawl, graph view,
embeds beyond images, incremental builds, Obsidian canvas/dataview. (Tag pages
and client-side search were deferred from v1 and have since been added; see
§12.)

## 2. Decisions already made

| Area          | Choice                                              | Why |
|---------------|----------------------------------------------------|-----|
| Output        | Pure static generator                              | Matches current Quartz deploy; no server to host |
| Markdown      | `github.com/yuin/goldmark`                          | CommonMark-correct, AST is extensible, one maintained dep |
| Wikilinks     | Custom goldmark extension (in-repo)                 | ~150 lines; avoids another dependency; full control |
| Frontmatter   | `gopkg.in/yaml.v3`                                  | Ubiquitous, handles tag/alias lists we'd get wrong by hand |
| Templates     | stdlib `html/template`, defaults embedded via `embed` | No dep; user can override by dropping files in `templates/` |
| Styling       | One hand-written `static/style.css`                 | No CSS build step |
| CLI           | stdlib `flag` + `os.Args` subcommand switch         | No CLI framework needed for two commands |
| htmx          | Not used                                            | Search is a ~150-line plain script over a build-time JSON index (§12) |
| Last updated  | `last_updated` frontmatter, else one `git log` over the content dir, else file mtime | CI clones reset mtimes; one `git log` pass costs milliseconds; runs the `git` binary if present (no Go dependency) and is skipped silently without it |
| Math          | `github.com/wyatt915/treeblood`: LaTeX → MathML at build time | Browsers render MathML natively, so math needs no JavaScript (KaTeX/MathJax were the alternative). Pure Go, no transitive deps |

Total runtime dependencies: **three** (`goldmark`, `yaml.v3`, and `treeblood`
for math, added after v1).

## 3. Pipeline

The build is a few sequential passes over an in-memory list of pages. A personal
garden is a few thousand files at most, so everything fits in memory and a full
rebuild is the only build mode.

1. **Discover.** Walk `content/` for `*.md`. For each file, read it, split
   frontmatter from body, and construct a `Page` with its source path, output
   URL, slug, and title. Skip `draft: true` unless `--drafts` is passed.
2. **Index.** Build `map[key]*Page` for link resolution. Keys: the note's slug,
   its filename without extension (lowercased), and any `aliases` from
   frontmatter. Detect and warn on collisions; first one wins.
3. **Render bodies.** Run each page's Markdown body through goldmark. The
   wikilink extension is configured with a resolver closure over the index, so
   `[[Foo]]` becomes `<a href="/foo/">Foo</a>` (or a `broken-link` span +
   warning if unresolved). While rendering, record each page's outbound internal
   links.
4. **Backlinks.** Invert the outbound-link graph to get, for every page, the set
   of pages that link to it.
5. **Render pages.** Execute `base.html` + `page.html` with the page's HTML body,
   backlinks, tags, and frontmatter. Write to `public/<path>/index.html`.
6. **Index & 404.** Render `index.html` (home page — from `content/index.md` if
   present, plus a list of all notes) and a static `404.html`.
7. **Assets.** Copy `static/` (embedded defaults, then the project's own
   `static/` on top) into `public/`.

## 4. URLs and slugs

- `content/foo/bar.md` → URL `/foo/bar/` → file `public/foo/bar/index.html`
  (pretty URLs, no `.html` in links).
- `content/index.md` → `/` → `public/index.html`.
- Slugify: lowercase, spaces and `_` → `-`, drop characters outside
  `[a-z0-9-/]`, collapse repeats. Directory structure is preserved.
- `slug:` in frontmatter overrides the computed slug.
- `--base-url` prefixes absolute links for hosting under a subpath.

## 5. Wikilink extension

A self-contained package: `internal/markdown`.

- **Inline parser** triggers on `[[`. Grammar:
  `[[` target [ `#` fragment ] [ `|` label ] `]]`, plus a leading `!` for
  embeds. Produces an AST node `WikiLink{Target, Fragment, Label, Embed}`.
- **Renderer** for that node calls an injected
  `Resolver func(target string) (url string, ok bool)`:
  - resolved → `<a href="{url}#{fragment}">{label or target}</a>`
  - unresolved → `<span class="broken-link">{label or target}</span>` and the
    build logs `WARN broken wikilink [[target]] in <file>`.
- **Embeds** (`![[...]]`): v1 handles image targets only (`![[pic.png]]` →
  `<img>`); note-transclusion is logged as unsupported and left as a link.
  Full transclusion is a later milestone.
- Resolution rules (kept deliberately dumb): exact slug match → filename match
  (case-insensitive) → alias match → fail. No "shortest unique path" logic
  unless real notes need it.
- Heading fragments assume goldmark's auto-generated heading IDs
  (`parser.WithAutoHeadingID()`).

## 6. Templates

Embedded defaults in `templates/`, overridable per-file by the user's project:

| File         | Purpose |
|--------------|---------|
| `base.html`  | HTML skeleton, `<head>`, site nav, `{{ block "main" . }}` |
| `page.html`  | One note: title, rendered body, tags, **backlinks** section |
| `index.html` | Home page: optional `index.md` body + list of all notes |
| `404.html`   | Not-found page |

Template data is a small struct: `Site` (title, base URL) + `Page` (title, HTML
body, slug, tags, date, backlinks, raw frontmatter map). Content HTML is passed
as `template.HTML` (goldmark output; the notes are the author's own).

Added after v1: `tags.html` (the tag tree at `/tags/`) and `tag.html` (one
page per tag; see §12).

## 7. Project layout

```
mulch/
  main.go                 # CLI: parse args, dispatch build / serve
  go.mod
  README.md  PLAN.md  LICENSE  .gitignore
  internal/
    garden/
      build.go            # the pipeline in section 3
      page.go             # Page struct, discovery, slug/URL rules
      frontmatter.go      # split `---` block, yaml.Unmarshal
      links.go            # outbound collection + backlink inversion
      serve.go            # `mulch serve`: build + http.FileServer
    markdown/
      markdown.go         # goldmark config, Render(body, resolver) entry
      wikilink.go         # extension: inline parser + AST node + renderer
      wikilink_test.go
  templates/              # embedded defaults (base, page, index, 404)
  static/style.css        # embedded default stylesheet
  testdata/
    garden/               # sample notes for the golden test
    expected/             # expected public/ output
```

Two packages beyond `main`: `garden` (orchestration) and `markdown` (the
reusable, unit-testable parser bits).

## 8. CLI

```
mulch build   [--content ./content] [--out ./public] [--base-url ""] [--drafts]
mulch serve   [--content ./content] [--out ./public] [--port 8080]
```

- `build` runs the pipeline once and prints a one-line summary
  (`N pages, M assets, K broken links, 42ms`).
- `serve` runs `build`, then serves `--out` with `http.FileServer` and a
  clean-URL handler (maps `/foo/` to `/foo/index.html`). No file watching in
  v1; re-run to rebuild. Watch + live-reload is a stretch goal (§10).

## 9. Milestones

Each is a small, reviewable, independently useful step.

1. **Skeleton.** `main.go` with arg dispatch; `build`/`serve` stubs; `embed`
   wiring for `templates/` and `static/`.
2. **Passthrough build.** Discover `content/`, mirror directory structure to
   `public/`, copy assets. No Markdown yet.
3. **Markdown + frontmatter + templates.** goldmark render, YAML split, pretty
   URLs, `base.html` + `page.html`. Output is a real (link-less) site.
4. **Wikilinks.** `internal/markdown` extension, the note index, resolution and
   broken-link reporting.
5. **Backlinks.** Link graph, backlinks section in `page.html`.
6. **Home page + 404.** `index.html` list page; static `404.html`.
7. **serve.** `http.FileServer` + clean URLs.
8. **Polish.** Default CSS, `--base-url`, `--drafts`, friendly errors, README
   usage section, golden test over `testdata/garden/`.

After milestone 8 the tool fully replaces the current Quartz setup.

## 10. Deferred / stretch (not v1)

- `mulch serve --watch` with live reload (adds `fsnotify`, or mtime polling to
  stay dependency-free).
- Note transclusion `![[note]]`.
- RSS/Atom feed.
- Inline `#tags` in note bodies (only frontmatter tags are read today).
- Graph view, incremental builds, config file.

## 11. Testing

- **Unit:** slugify, frontmatter split, wikilink parser (table-driven),
  link resolution, backlink inversion.
- **Golden:** build `testdata/garden/` and diff against `testdata/expected/`.
- Keep it to the standard `testing` package.

## 12. Tags and search (added after v1)

**Tags.** Frontmatter tags are split on `/` into a tree (`buildTags` in
`tags.go`): `baking/sourdough` creates `#baking` and its child, matched
case-insensitively, each segment slugified. Every node gets a page at
`/tags/<slug>/` listing its own notes and then a section per descendant, and
`/tags/` shows the whole tree. A note's tag links to its *top-level* tag page,
anchored at the nested tag's section (`Tag.SectionURL`), so one click shows the
whole family. Tag slugs are reserved before `uniqueSlugs` runs, so a note that
would overwrite a tag page is renumbered with a warning.

**Search.** The build writes `search.json` (title, URL, tags, plain text of
each note; equations left out) and the default `static/search.js` filters it
in the browser: every term must match, title hits rank above tag hits above
body hits, top ten shown. The index is fetched on first focus, so pages that
never search pay nothing. This is the one exception to "no client-side JS": a
static site has no other way to search. The form is `hidden` until the script
runs, so without JS nothing is broken, just absent.
