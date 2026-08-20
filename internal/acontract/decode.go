package acontract

import (
	"fmt"
	"io"
	"os"

	"ai-mcmp-b-agent/internal/adapter"
)

func DecodeProfile(reader io.Reader) (ProfileDocument, error) {
	value, err := adapter.DecodeStrict[ProfileDocument](reader)
	if err != nil {
		return ProfileDocument{}, fmt.Errorf("decode A application profile: %w", err)
	}
	return value, nil
}

func DecodeSelectionReport(reader io.Reader) (SelectionReport, error) {
	value, err := adapter.DecodeStrict[SelectionReport](reader)
	if err != nil {
		return SelectionReport{}, fmt.Errorf("decode A selection report: %w", err)
	}
	return value, nil
}

func DecodeProfileFile(path string) (ProfileDocument, error) {
	file, err := os.Open(path)
	if err != nil {
		return ProfileDocument{}, fmt.Errorf("open A application profile %s: %w", path, err)
	}
	defer file.Close()
	return DecodeProfile(file)
}

func DecodeSelectionReportFile(path string) (SelectionReport, error) {
	file, err := os.Open(path)
	if err != nil {
		return SelectionReport{}, fmt.Errorf("open A selection report %s: %w", path, err)
	}
	defer file.Close()
	return DecodeSelectionReport(file)
}
