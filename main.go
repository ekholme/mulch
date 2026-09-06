// package main executes the commands from the CLI
package main

import (
	"flag"
	"os"
	"fmt"
)

func main() {
	buildCmd := flag.NewFlagSet("build", flag.ExitOnError)
	serveCmd := flag.NewFlagSet("serve", flag.ExitOnError)

	//build options
	buildContentDir := buildCmd.String("content", "content", "Directory containing content.")
	buildOutputDir := buildCmd.String("out", "public", "Directory where output should be saved")
	buildDrafts := buildCmd.Bool("drafts", false, "Include draft pages in output?")

	//serve options
	servePort := serveCmd.Int("port", 8080, "Port to serve the local site on")
	serveContentDir := serveCmd.String("content", "content", "Directory containing content.")
	serveOutputDir := serveCmd.String("out", "public", "Directory where output should be saved")
	serveDrafts := serveCmd.Bool("drafts", false, "Include draft pages in output?")

	//ensure there's a subcommand provided
	if len(os.Args) < 2 {
		fmt.Println("Provide either `build` or `serve` as a subcommand")
		fmt.Fprintln(os.Stderr, "Provide either `build` or `serve` as a subcommand")
		os.Exit(1)
	}

	switch os.Args[1] {
	case "build":
		buildCmd.Parse(os.Args[2:])
		runBuild(*buildContentDir, *buildOutputDir, *buildDrafts)

	case "serve":
		serveCmd.Parse(os.Args[2:])
		runServe(*serveContentDir, *serveOutputDir, *serveDrafts, *servePort)

	//TODO -- write help command

	default:
		fmt.Printf("Error: unknown command: %s\n", os.Args[1])
		os.Exit(2)
	}
	
}

func runBuild(input string, output string, drafts bool) error {
	fmt.Println("Mulch: building digital garden")
	fmt.Printf("Source: %s\n", input)
	fmt.Printf("Output: %s\n", output)
	fmt.Printf("Including drafts: %t\n", drafts)

	return nil
} 

func runServe(input string, output string, drafts bool, port int)  error {

	err := runBuild(input, output, drafts)

	if err != nil {
		return err
	}

	fmt.Println("Mulch: serving local site")
	fmt.Printf("Serving local site at http://localhost:%d\n", port)

	return nil
}

func printErr(err error) {
	fmt.Fprintf(os.Stderr, "Error: %s", err.Error())
}
