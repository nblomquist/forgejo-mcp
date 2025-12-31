package main

import (
	"codeberg.org/goern/forgejo-mcp/v2/cmd"
)

var (
	Version = "2.4.2-projectdiscontent"
)

func main() {
	cmd.Execute(Version)
}
