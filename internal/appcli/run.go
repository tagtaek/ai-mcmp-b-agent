package appcli

import (
	"flag"
	"fmt"
	"io"

	"ai-mcmp-b-agent/internal/adapter"
	"ai-mcmp-b-agent/internal/domain"
	"ai-mcmp-b-agent/internal/policy"
	"ai-mcmp-b-agent/internal/service"
)

func Run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("optimizer-agent", flag.ContinueOnError)
	flags.SetOutput(stderr)
	candidatesPath := flags.String("candidates", "", "FeasibleCandidateSet JSON path")
	monitoringPath := flags.String("monitoring", "", "MonitoringSnapshot JSON path")
	currentPath := flags.String("current", "", "optional CurrentDeployment JSON path")
	outputPath := flags.String("output", "", "optional output JSON path; stdout when omitted")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "error: unexpected positional arguments: %v\n", flags.Args())
		return 2
	}
	if *candidatesPath == "" || *monitoringPath == "" {
		fmt.Fprintln(stderr, "error: --candidates and --monitoring are required")
		flags.Usage()
		return 2
	}

	candidates, err := adapter.DecodeFile[domain.FeasibleCandidateSet](*candidatesPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	monitoring, err := adapter.DecodeFile[domain.MonitoringSnapshot](*monitoringPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	var current *domain.CurrentDeployment
	if *currentPath != "" {
		value, err := adapter.DecodeFile[domain.CurrentDeployment](*currentPath)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		current = &value
	}

	result, err := service.Optimize(candidates, monitoring, current, policy.DefaultConfig())
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if *outputPath != "" {
		if err := adapter.EncodeFile(*outputPath, result); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		return 0
	}
	if err := adapter.Encode(stdout, result); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	return 0
}
