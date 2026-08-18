package adapter

import (
	"strings"
	"testing"

	"ai-mcmp-b-agent/internal/domain"
)

func TestDecodeStrictRejectsUnknownFieldsAtNestedLevels(t *testing.T) {
	input := `{
      "schemaVersion":"1.0",
      "observedAt":"2026-08-14T10:00:00+09:00",
      "windowSeconds":300,
      "profiles":[{"resourceId":"vm-a","sampleCount":1,"stale":false,"surprise":1}]
    }`
	_, err := DecodeStrict[domain.MonitoringSnapshot](strings.NewReader(input))
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("DecodeStrict() error = %v, want unknown field error", err)
	}
}

func TestDecodeStrictRejectsMultipleTopLevelJSONValues(t *testing.T) {
	_, err := DecodeStrict[domain.CurrentDeployment](strings.NewReader(`{} {}`))
	if err == nil || !strings.Contains(err.Error(), "multiple top-level") {
		t.Fatalf("DecodeStrict() error = %v, want multiple top-level error", err)
	}
}
