// Package democli provides the executable boundary for Demo Integration
// Contract v0.1 without changing the existing canonical JSON CLI.
package democli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"ai-mcmp-b-agent/internal/acontract"
	"ai-mcmp-b-agent/internal/adapter"
	"ai-mcmp-b-agent/internal/demoadapter"
	"ai-mcmp-b-agent/internal/policy"
	"ai-mcmp-b-agent/internal/service"
)

func Run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("demo-integration", flag.ContinueOnError)
	flags.SetOutput(stderr)
	profilePath := flags.String("a-profile", "", "A ApplicationProfile request JSON path")
	responsePath := flags.String("a-response", "", "A /select response JSON path")
	observedAtText := flags.String("observed-at", "", "explicit RFC3339 demo observation time")
	outputPath := flags.String("output", "", "optional new output JSON path; stdout when omitted")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "error: unexpected positional arguments: %v\n", flags.Args())
		return 2
	}
	if *profilePath == "" || *responsePath == "" || *observedAtText == "" {
		fmt.Fprintln(stderr, "error: --a-profile, --a-response, and --observed-at are required")
		flags.Usage()
		return 2
	}
	observedAt, err := time.Parse(time.RFC3339, *observedAtText)
	if err != nil {
		fmt.Fprintf(stderr, "error: parse --observed-at as RFC3339: %v\n", err)
		return 2
	}

	profile, err := acontract.DecodeProfileFile(*profilePath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	report, err := acontract.DecodeSelectionReportFile(*responsePath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	adapted, err := demoadapter.Adapt(profile, report, observedAt, demoadapter.DefaultPolicy())
	if err != nil {
		fmt.Fprintf(stderr, "error: adapt A response: %v\n", err)
		return 1
	}
	for _, warning := range adapted.Warnings {
		fmt.Fprintf(stderr, "warning: %s\n", warning)
	}

	decision, err := service.Optimize(adapted.CandidateSet, adapted.Monitoring, nil, policy.DefaultConfig())
	if err != nil {
		fmt.Fprintf(stderr, "error: optimize adapted A response: %v\n", err)
		return 1
	}
	if *outputPath == "" {
		if err := adapter.Encode(stdout, decision); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
		return 0
	}
	if err := encodeNewFile(*outputPath, decision); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	return 0
}

func encodeNewFile(path string, value any) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("create new output %s: %w", path, err)
	}
	if err := adapter.Encode(file, value); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}
