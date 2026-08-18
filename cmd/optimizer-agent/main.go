package main

import (
	"os"

	"ai-mcmp-b-agent/internal/appcli"
)

func main() {
	os.Exit(appcli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
