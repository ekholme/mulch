# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

mulch is a minimalist static site generator for Obsidian-style digital gardens (Go, stdlib + `goldmark` + `yaml.v3` + `treeblood` for math). `PLAN.md` holds the design, decisions, and deferred features; `README.md` documents user-facing behavior (flags, link syntax, frontmatter keys). Simplicity is the governing principle: avoid new dependencies, config options, or client-side JS unless a feature truly needs them (see PLAN.md §2 and §10 before adding scope).

## Commands

Tasks are in the `justfile` (`just` lists them); each is a thin wrapper over the `go` command it prints.

```sh
just check                                    # gofmt check + go vet + all tests; run before committing
just test                                     # go test ./...
just test -run TestGolden ./internal/garden   # single test (arguments replace ./...)
just golden                                   # regenerate testdata/expected, then review the diff
just build                                    # ./mulch binary (ignored by git); `just install` puts it in ~/.local/bin
just sample [--drafts]                        # build the sample garden into ./public
just serve [port]                             # build and preview the sample garden
just fmt / just clean
```

## Architecture

- `main.go` — CLI (`build` / `serve` via stdlib `flag` subcommands). It embeds the repo-root `templates/` and `static/` with `//go:embed` and passes them into `garden.Config` as `fs.FS`. Those root folders are therefore both the shipped defaults *and* what the golden test renders with.
- `internal/garden` — orchestration. `Build` in `build.go` runs the numbered pipeline from PLAN.md §3 entirely in memory: discover (`page.go`) → link index (`links.go`) → render bodies → backlinks → page templates → home/404 → copy assets. `serve.go` builds then serves the output with clean-URL handling.
- `internal/markdown` — goldmark configuration plus the in-repo wikilink extension (`wikilink.go`). It knows nothing about pages: link resolution is injected per render as a `Resolver` closure (built by `index.resolver` in `links.go`) passed through the goldmark parser context. The resolver is also how the garden records outbound links for backlinks and counts broken links.

Key behaviors that span files:

- Link resolution order: slug → lowercased file name → lowercased alias; non-Markdown files in the content dir are indexed as assets (by full path and basename) for `![[image]]` embeds. Key collisions warn and the first page in source order wins.
- Templates/static overrides come from `templates/` and `static/` in the *parent of the content dir* (`Config.ProjectDir`), layered on top of the embedded defaults per file.
- Slugs keep letters in any script (`Café` → `café`; percent-encoded when written into HTML). `uniqueSlugs` runs after discovery so no two pages share an output path: only `content/index.md` is home (`Page.home`), and empty or colliding slugs get `note`, `-2`, … with a warning.
- A note with invalid YAML frontmatter is skipped with a warning (`errFrontmatter`, counted in `Stats.Skipped`) rather than aborting the build or being published, since the broken block may contain `draft: true`.
- `%%comments%%` are stripped in `internal/markdown/comments.go` before goldmark parses the body (except inside fenced code and code spans), so they are never published and links in them don't count.
- Relative Markdown links and images (`[x](Note.md)`, `![](pic.png)`) are rewritten by an AST transformer in `internal/markdown/mdlinks.go`. It reuses the wikilink `Resolver`, passing a `WikiLink` with `Relative: true`; the garden resolver tries the path relative to the note's folder (`index.bySource`, assets) before the normal wikilink lookup. They feed backlinks and broken-link counts like wikilinks.
- Math (`internal/markdown/math.go`): a block parser for `$$` lines and an inline parser for `$x$`/`$$x$$` convert TeX to MathML with `treeblood` at parse time; one `treeblood` document per note (stored in the parser context) so `\newcommand` macros carry over. treeblood writes attributes from Go maps in random order, so `sortAttributes` normalizes its output: without that, builds (and the golden test) are not reproducible. Invalid TeX is reported through `Render`'s `warn` argument and rendered as `<code class="math-error">`.
- Tags (`internal/garden/tags.go`): frontmatter tags form a tree split on `/`; tag pages live at `/tags/<slug>/` (templates `tags.html`, `tag.html`). Their slugs are passed to `uniqueSlugs` as reserved before notes get slugs, so a note never overwrites a tag page. Note tag links use `Tag.SectionURL` (top-level tag page + `#nested/slug` anchor).
- Search (`internal/garden/search.go`, `static/search.js`): the build writes `search.json` from each note's rendered HTML reduced to plain text; `search.js` is the only client-side JS and the search form stays `hidden` without it.
- Last-updated dates (`setUpdated` in `build.go`, `gitdates.go`): `last_updated` frontmatter, else the file's last commit from a single `git log -z --name-only --relative` over the content dir (files with uncommitted changes excluded), else mtime. Shallow clones warn and fall back. `TestGolden` builds from a temp copy with pinned mtimes so its output doesn't depend on git or checkout time.
- `--base-url` is normalized once (`normalizeBaseURL`) and baked into every page/asset URL via `pageURL`/`assetURL`.
- Warnings go to `Config.Log` (stderr by default) and are counted in `Stats`; tests capture them with a buffer.

## Testing

Standard `testing` package only. `TestGolden` builds `testdata/garden/content` and diffs every file against `testdata/expected/`; it also asserts exact page/asset/broken-link counts. Any change to templates, `static/style.css`, rendering, or the sample garden changes golden output: run with `-update`, then review the diff in `testdata/expected/` before committing. `testdata/garden/content` deliberately includes a draft note, a `.obsidian/` folder (must be skipped), and broken links.
