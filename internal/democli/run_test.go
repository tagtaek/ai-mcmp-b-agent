package democli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-mcmp-b-agent/internal/domain"
)

const fixedObservedAt = "2026-08-14T01:00:00Z"

func TestDemoCLIUsesStaticFallbackAndDeploys(t *testing.T) {
	stdout, stderr, code := runFixture("a-profile-candidates.json", "a-response-candidates.json")
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	var decision domain.OptimizationDecision
	if err := json.Unmarshal([]byte(stdout), &decision); err != nil {
		t.Fatal(err)
	}
	if decision.Decision != domain.DecisionDeploy || decision.RequestID != "profile-001" {
		t.Errorf("decision/requestId = %q/%q", decision.Decision, decision.RequestID)
	}
	if len(decision.Ranking) != 1 {
		t.Fatalf("ranking count = %d", len(decision.Ranking))
	}
	item := decision.Ranking[0]
	if !item.FallbackUsed || item.Confidence != 0 || decision.Confidence != 0 {
		t.Errorf("fallback/confidence = %v/%v/%v", item.FallbackUsed, item.Confidence, decision.Confidence)
	}
	for _, warning := range []string{"MISSING_DYNAMIC_PROFILE", "STATIC_FALLBACK_USED"} {
		if !containsString(item.Warnings, warning) {
			t.Errorf("ranking warnings %v do not contain %q", item.Warnings, warning)
		}
	}
	if !strings.Contains(stderr, "A_DATASHEET_MONITORING_IGNORED") || !strings.Contains(stderr, "DEMO_EMPTY_MONITORING_STATIC_FALLBACK") {
		t.Errorf("adapter warnings missing from stderr: %s", stderr)
	}
}

func TestDemoCLIReturnsNoFeasibleCandidate(t *testing.T) {
	stdout, stderr, code := runFixture("a-profile-no-candidates.json", "a-response-no-candidates.json")
	if code != 0 {
		t.Fatalf("Run() code = %d, stderr = %s", code, stderr)
	}
	var decision domain.OptimizationDecision
	if err := json.Unmarshal([]byte(stdout), &decision); err != nil {
		t.Fatal(err)
	}
	if decision.Decision != domain.DecisionNoFeasibleCandidate || len(decision.Ranking) != 0 {
		t.Errorf("decision/ranking = %q/%v", decision.Decision, decision.Ranking)
	}
	if strings.Contains(stderr, "DEMO_EMPTY_MONITORING_STATIC_FALLBACK") {
		t.Errorf("no-candidate path claimed static ranking fallback: %s", stderr)
	}
}

func TestDemoCLIBlocksOptimizationWhenAValidationFails(t *testing.T) {
	stdout, stderr, code := runFixture("a-profile-validation-invalid.json", "a-response-validation-invalid.json")
	if code == 0 || stdout != "" {
		t.Fatalf("code/stdout = %d/%q", code, stdout)
	}
	if !strings.Contains(stderr, "A validation failed") || strings.Contains(stderr, "optimize adapted") {
		t.Fatalf("stderr does not show pre-service block: %s", stderr)
	}
}

func TestDemoCLIRejectsMalformedAResponseWithoutPanic(t *testing.T) {
	stdout, stderr, code := runFixture("a-profile-candidates.json", "a-response-malformed.json")
	if code == 0 || stdout != "" || !strings.Contains(stderr, "decode A selection report") {
		t.Fatalf("code/stdout/stderr = %d/%q/%q", code, stdout, stderr)
	}
}

func TestDemoCLIIsDeterministic(t *testing.T) {
	firstOut, firstErr, firstCode := runFixture("a-profile-candidates.json", "a-response-candidates.json")
	secondOut, secondErr, secondCode := runFixture("a-profile-candidates.json", "a-response-candidates.json")
	if firstCode != secondCode || firstOut != secondOut || firstErr != secondErr {
		t.Fatalf("same inputs differed:\nfirst %d/%q/%q\nsecond %d/%q/%q", firstCode, firstOut, firstErr, secondCode, secondOut, secondErr)
	}
}

func TestDemoCLIWillNotOverwriteOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "decision.json")
	if err := os.WriteFile(path, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--a-profile", "../../fixtures/demo/a-profile-candidates.json",
		"--a-response", "../../fixtures/demo/a-response-candidates.json",
		"--observed-at", fixedObservedAt,
		"--output", path,
	}, &stdout, &stderr)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if code == 0 || string(data) != "keep" || !strings.Contains(stderr.String(), "file exists") {
		t.Fatalf("code/content/stderr = %d/%q/%q", code, data, stderr.String())
	}
}

func runFixture(profileName, responseName string) (string, string, int) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"--a-profile", "../../fixtures/demo/" + profileName,
		"--a-response", "../../fixtures/demo/" + responseName,
		"--observed-at", fixedObservedAt,
	}, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
