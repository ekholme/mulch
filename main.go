// package main executes the commands from the CLI
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"

	"github.com/ekholme/mulch/internal/garden"
)

// Default templates and stylesheet, compiled into the binary. A project can
// override any of them by putting a file of the same name in its own
// templates/ or static/ folder (next to the content folder).
//
//go:embed templates static
var defaults embed.FS

const usage = `mulch: build a static site from a folder of Obsidian-style Markdown notes.

Usage:
  mulch build [flags]   render the content folder into the output folder
  mulch serve [flags]   build, then preview the site locally
  mulch help            show this message

Run "mulch build -h" or "mulch serve -h" for each command's flags.
`

func main() {
	buildCmd := flag.NewFlagSet("build", flag.ExitOnError)
	serveCmd := flag.NewFlagSet("serve", flag.ExitOnError)

	//build options
	buildContentDir := buildCmd.String("content", "content", "Directory containing content.")
	buildOutputDir := buildCmd.String("out", "public", "Directory where output should be saved")
	buildBaseURL := buildCmd.String("base-url", "", `Path prefix when hosting under a subpath, e.g. "/garden"`)
	buildDrafts := buildCmd.Bool("drafts", false, "Include draft pages in output?")

	//serve options
	servePort := serveCmd.Int("port", 8080, "Port to serve the local site on")
	serveContentDir := serveCmd.String("content", "content", "Directory containing content.")
	serveOutputDir := serveCmd.String("out", "public", "Directory where output should be saved")
	serveBaseURL := serveCmd.String("base-url", "", `Path prefix when hosting under a subpath, e.g. "/garden"`)
	serveDrafts := serveCmd.Bool("drafts", false, "Include draft pages in output?")

	//ensure there's a subcommand provided
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	var err error
	switch os.Args[1] {
	case "build":
		buildCmd.Parse(os.Args[2:])
		err = runBuild(newConfig(*buildContentDir, *buildOutputDir, *buildBaseURL, *buildDrafts))

	case "serve":
		serveCmd.Parse(os.Args[2:])
		err = runServe(newConfig(*serveContentDir, *serveOutputDir, *serveBaseURL, *serveDrafts), *servePort)

	case "help", "-h", "-help", "--help":
		fmt.Print(usage)

	default:
		fmt.Fprintf(os.Stderr, "Error: unknown command: %s\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}

	if err != nil {
		printErr(err)
		os.Exit(1)
	}
}

func newConfig(content, out, baseURL string, drafts bool) garden.Config {
	return garden.Config{
		ContentDir: content,
		OutDir:     out,
		BaseURL:    baseURL,
		Drafts:     drafts,
		Templates:  sub("templates"),
		Static:     sub("static"),
	}
}

func sub(dir string) fs.FS {
	f, err := fs.Sub(defaults, dir)
	if err != nil {
		panic(err) // only possible if the embed directive is wrong
	}
	return f
}

func runBuild(cfg garden.Config) error {
	stats, err := garden.Build(cfg)
	if err != nil {
		return err
	}
	fmt.Println(stats)
	return nil
}

func runServe(cfg garden.Config, port int) error {
	return garden.Serve(cfg, fmt.Sprintf(":%d", port))
}

func printErr(err error) {
	fmt.Fprintf(os.Stderr, "Error: %s\n", err.Error())
}
