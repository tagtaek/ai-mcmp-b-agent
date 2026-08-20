package main

import (
	"os"

	"ai-mcmp-b-agent/internal/democli"
)

func main() {
	os.Exit(democli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
