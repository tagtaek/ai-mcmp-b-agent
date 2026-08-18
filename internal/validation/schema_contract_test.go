package validation

import (
	"encoding/json"
	"os"
	"reflect"
	"sort"
	"testing"

	"ai-mcmp-b-agent/internal/domain"
)

func TestSchemaTopLevelContractsMatchGoRequiredFields(t *testing.T) {
	tests := []struct {
		path     string
		required []string
	}{
		{"../../schemas/feasible_candidate_set.schema.json", []string{"schemaVersion", "requestId", "observedAt", "requirement", "candidates"}},
		{"../../schemas/monitoring_snapshot.schema.json", []string{"schemaVersion", "observedAt", "windowSeconds", "profiles"}},
		{"../../schemas/current_deployment.schema.json", []string{"schemaVersion", "deployedResourceId", "replicaCount"}},
		{"../../schemas/optimization_decision.schema.json", []string{"schemaVersion", "requestId", "decision", "recommendedShape", "ranking", "policy", "confidence", "fallbackUsed", "decisionReasons"}},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			document := loadSchema(t, test.path)
			if document["additionalProperties"] != false {
				t.Fatalf("top-level additionalProperties = %#v, want false", document["additionalProperties"])
			}
			got := stringSlice(t, document["required"])
			want := append([]string(nil), test.required...)
			sort.Strings(got)
			sort.Strings(want)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("required = %v, want %v", got, want)
			}
			properties := object(t, document["properties"])
			version := object(t, properties["schemaVersion"])
			if version["const"] != domain.SchemaVersion1 {
				t.Fatalf("schemaVersion const = %#v, want %q", version["const"], domain.SchemaVersion1)
			}
		})
	}
}

func TestCandidateSchemaEnumsMatchGoPolicyConstants(t *testing.T) {
	document := loadSchema(t, "../../schemas/feasible_candidate_set.schema.json")
	properties := object(t, document["properties"])
	requirement := object(t, properties["requirement"])
	requirementProperties := object(t, requirement["properties"])
	workload := object(t, requirementProperties["workloadType"])
	if workload["const"] != domain.WorkloadInference {
		t.Fatalf("workload const = %#v", workload["const"])
	}
	objective := object(t, requirementProperties["objective"])
	got := stringSlice(t, objective["enum"])
	want := []string{domain.ObjectiveBalanced, domain.ObjectivePerformance, domain.ObjectiveCost}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("objective enum = %v, want %v", got, want)
	}
}

func TestMonitoringSchemaMakesOnlyCoreMetadataRequiredForPartialTelemetry(t *testing.T) {
	document := loadSchema(t, "../../schemas/monitoring_snapshot.schema.json")
	definitions := object(t, document["$defs"])
	profile := object(t, definitions["profile"])
	observation := object(t, definitions["observation"])
	assertStringsEqual(t, stringSlice(t, profile["required"]), []string{"resourceId", "sampleCount", "stale"})
	assertStringsEqual(t, stringSlice(t, observation["required"]), []string{"resourceId", "observedAt", "sampleCount", "stale"})
	if profile["additionalProperties"] != false || observation["additionalProperties"] != false {
		t.Fatal("monitoring profile definitions must reject additional properties")
	}
}

func TestOutputSchemaSpecifiesShapeAndSubScoreFields(t *testing.T) {
	document := loadSchema(t, "../../schemas/optimization_decision.schema.json")
	properties := object(t, document["properties"])
	shape := object(t, properties["recommendedShape"])
	assertStringsEqual(t, stringSlice(t, shape["required"]), []string{
		"nodeCount", "minCpuCores", "minMemoryGb", "acceleratorType", "acceleratorCount", "minAcceleratorMemoryGb",
	})
	ranking := object(t, properties["ranking"])
	items := object(t, ranking["items"])
	rankingProperties := object(t, items["properties"])
	subScores := object(t, rankingProperties["subScores"])
	assertStringsEqual(t, stringSlice(t, subScores["required"]), []string{
		"staticSuitability", "availability", "performance", "costEfficiency", "reliability",
	})
	if shape["additionalProperties"] != false || subScores["additionalProperties"] != false {
		t.Fatal("recommendedShape and subScores must reject additional properties")
	}
}

func TestMonitoringSchemaNumericGuardrailsMatchGoConstants(t *testing.T) {
	document := loadSchema(t, "../../schemas/monitoring_snapshot.schema.json")
	properties := object(t, document["properties"])
	window := object(t, properties["windowSeconds"])
	if window["maximum"] != float64(domain.MaxMonitoringWindowSeconds) {
		t.Fatalf("windowSeconds maximum = %#v, want %d", window["maximum"], domain.MaxMonitoringWindowSeconds)
	}

	definitions := object(t, document["$defs"])
	for _, definitionName := range []string{"profile", "observation"} {
		definition := object(t, definitions[definitionName])
		definitionProperties := object(t, definition["properties"])
		sampleCount := object(t, definitionProperties["sampleCount"])
		if sampleCount["maximum"] != float64(domain.MaxMonitoringSampleCount) {
			t.Fatalf("%s sampleCount maximum = %#v, want %d", definitionName, sampleCount["maximum"], domain.MaxMonitoringSampleCount)
		}
	}
}

func loadSchema(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return document
}

func object(t *testing.T, value any) map[string]any {
	t.Helper()
	result, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("value %#v is not an object", value)
	}
	return result
}

func stringSlice(t *testing.T, value any) []string {
	t.Helper()
	raw, ok := value.([]any)
	if !ok {
		t.Fatalf("value %#v is not an array", value)
	}
	result := make([]string, len(raw))
	for index, item := range raw {
		text, ok := item.(string)
		if !ok {
			t.Fatalf("array item %#v is not a string", item)
		}
		result[index] = text
	}
	return result
}

func assertStringsEqual(t *testing.T, got, want []string) {
	t.Helper()
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("strings = %v, want %v", got, want)
	}
}
