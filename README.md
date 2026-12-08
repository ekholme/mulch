# mulch

A minimalist static site generator for [Obsidian](https://obsidian.md)-style
digital gardens, written in Go.

`mulch` reads a folder of Markdown notes and emits a plain folder of static HTML
you can host anywhere. It is intentionally small: Markdown parsing, `[[wikilinks]]`,
and Go `html/template` rendering, with no client-side framework (one small
script powers search).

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

## Usage

```sh
go install github.com/ekholme/mulch@latest

mulch build   # render ./content into ./public
mulch serve   # build, then preview at http://localhost:8080
```

Flags (both commands):

| Flag          | Default    | Meaning |
|---------------|------------|---------|
| `--content`   | `content`  | Folder of Markdown notes (dotfolders like `.obsidian` are skipped) |
| `--out`       | `public`   | Where the site is written |
| `--base-url`  | `""`       | Path prefix when hosting under a subpath, e.g. `/garden` |
| `--drafts`    | `false`    | Include notes with `draft: true` |
| `--port`      | `8080`     | `serve` only |

`serve` does not watch for changes yet; re-run it to rebuild.

### Notes

- `content/foo/My Note.md` becomes `/foo/my-note/`; letters in any script are
  kept (`Café.md` becomes `/café/`). `content/index.md` is the home page; its
  `title` is used as the site title. If two notes would get the same URL, the
  later one gets a numbered URL (`my-note-2`) and a warning.
- Links: `[[Note]]`, `[[Note|label]]`, `[[Note#Heading]]`, `[[#Heading]]`.
  Targets match a note's path, its file name (case-insensitive), or one of its
  `aliases`. Unresolved links are reported and rendered as
  `<span class="broken-link">`.
- Ordinary Markdown links and images with relative paths, such as
  `[x](Other%20Note.md#Heading)` or `![](../attachments/pic.png)`, are
  rewritten to the published URL. A path is looked up relative to the note
  first, then like a wikilink. Unresolved ones are reported and get
  `class="broken-link"`.
- `%%comments%%` are removed (except inside code) and never published.
- Math: `$inline$`, and `$$display$$` either inside a paragraph or on lines
  of its own. It becomes MathML when the site is built, which browsers
  display without any JavaScript. As in Obsidian, `$5 and $10` is not math,
  and `\$` is a literal dollar sign. `\newcommand` definitions carry over to
  later equations in the same note. Invalid TeX is reported and shown as code.
- `![[image.png]]` embeds an image from anywhere in the content folder. Other
  files in the content folder are copied to the output unchanged.
- Frontmatter: `title`, `tags`, `aliases`, `date`, `last_updated`, `draft`,
  `slug`. A note whose frontmatter is not valid YAML is skipped with a warning.
- Every note shows when it was last updated: its `last_updated` date if set;
  otherwise, if the content folder is in a git repository, the date of the
  note's last commit; otherwise (or if the note has uncommitted changes) the
  file's modification time. To deploy from CI, fetch the full history, or
  every note shows the same date. A shallow clone is detected and reported.
  With GitHub Actions:

  ```yaml
  - uses: actions/checkout@v4
    with:
      fetch-depth: 0      # full history, for commit dates
      filter: blob:none   # but skip old file contents, which aren't needed
  ```
- Every note gets a "Linked from" (backlinks) section.
- Tags: frontmatter `tags` (with or without `#`) link to tag pages under
  `/tags/`. Nested tags work as in Obsidian: `baking/sourdough` also creates
  `#baking`. A tag page lists its own notes, then a section for each nested
  tag; clicking `#baking/sourdough` on a note opens the `#baking` page at its
  sourdough section. `/tags/` lists every tag as a tree. Tags match
  case-insensitively. A note whose URL would clash with a tag page is moved
  (`tags-2`) with a warning.
- Search: a search box in the header filters every note by title, tags and
  text as you type (`/` focuses it; arrows and Enter pick a result). The build
  writes the index to `search.json`, and `search.js` (the only JavaScript
  mulch ships) loads it the first time the box is used. Without JavaScript the
  box is hidden.

### Customizing

The default templates (`base.html`, `page.html`, `index.html`, `404.html`,
`tags.html`, `tag.html`), `style.css` and `search.js` are built into the binary. To override one, put a file with the
same name in a `templates/` or `static/` folder next to your content folder.
See [`templates/`](templates) for the data each template receives.

## Requirements

- Go 1.27 or newer (to build).

## Development

Common tasks are in the [`justfile`](justfile); run `just` to list them.
`just check` runs the formatting check, `go vet` and the tests, and
`just serve` previews the sample garden in `testdata/`. [just](https://just.systems)
is optional: each recipe is a plain `go` command.

## License

MIT. See [LICENSE](LICENSE).
