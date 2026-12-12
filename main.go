// terp: one local-AI platform for reviewing, fixing, documenting, securing and
// discovering your infrastructure. See https://jwklijnsma.github.io/terp/
package main

import (
	"os"

	"github.com/jwklijnsma/terp/app/console"
)

// version is set at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	os.Exit(console.Run(os.Args[1:], version, os.Stdout, os.Stderr))
}
