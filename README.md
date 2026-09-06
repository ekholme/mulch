# mulch

A minimalist static site generator for [Obsidian](https://obsidian.md)-style
digital gardens, written in Go.

`mulch` reads a folder of Markdown notes and emits a plain folder of static HTML
you can host anywhere. It is intentionally small: Markdown parsing, `[[wikilinks]]`,
and Go `html/template` rendering, with no client-side framework by default.

## Status

Early development. See [PLAN.md](PLAN.md) for the design and roadmap.

## Goals

- **Simple.** One binary, a handful of files, few dependencies.
- **Fast.** A full rebuild of a personal garden should take well under a second.
- **Obsidian-friendly.** Understands `[[wikilinks]]`, `[[link|alias]]`, and
  YAML frontmatter without extra configuration.
- **Portable output.** Produces static files only. Deploy to GitHub Pages,
  Netlify, a plain web server, or anything else.

## Non-goals

- Plugin systems, themes marketplaces, or configuration for its own sake.
- Dynamic server features, comments, or analytics.
- Full Obsidian compatibility (canvas, dataview, embeds beyond images/notes).

## Usage (planned)

```sh
mulch build   # render ./content into ./public
mulch serve   # build, then preview at localhost with live reload
```

## Requirements

- Go 1.27 or newer (to build).

## License

MIT. See [LICENSE](LICENSE).
