package acontract

import (
	"strings"
	"testing"
)

func TestDecodeSelectionReportReturnsExplicitErrors(t *testing.T) {
	tests := []struct {
		name string
		json string
		want string
	}{
		{"malformed JSON", `{`, "decode A selection report"},
		{"unknown top-level field", `{"profile_id":"p","surprise":true}`, "unknown field"},
		{"case mismatch", `{"Profile_ID":"p"}`, "does not exactly match"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			defer func() {
				if recovered := recover(); recovered != nil {
					t.Fatalf("DecodeSelectionReport() panicked: %v", recovered)
				}
			}()
			_, err := DecodeSelectionReport(strings.NewReader(test.json))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want substring %q", err, test.want)
			}
		})
	}
}
