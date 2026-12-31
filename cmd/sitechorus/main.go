// Command sitechorus controls SiteChorus sites from the terminal.
package main

import (
	"os"

	"github.com/vincentsch/sitechorus-cli/internal/cli"
)

func main() { os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
