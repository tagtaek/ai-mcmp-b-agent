// Package acontract defines the external JSON DTOs emitted and consumed by
// AI-MCMP A at the Demo Integration Contract v0.1 boundary.
//
// These DTOs deliberately remain separate from B's domain model. Fields that
// the demo does not consume are retained as RawMessage values so the adapter
// can decode the pinned A snapshot without treating A's telemetry as B data.
package acontract

import "encoding/json"

type ProfileDocument struct {
	ApplicationProfile  ApplicationProfile `json:"application_profile"`
	ModelRecommendation json.RawMessage    `json:"model_recommendation"`
}

type ApplicationProfile struct {
	ProfileID    string          `json:"profile_id"`
	AppID        string          `json:"app_id"`
	AppVersion   string          `json:"app_version"`
	Workload     Workload        `json:"workload"`
	Requirements Requirements    `json:"requirements"`
	Analysis     json.RawMessage `json:"analysis"`
}

type Workload struct {
	TaskType       string  `json:"task_type"`
	RequestPattern string  `json:"request_pattern"`
	ExpectedRPS    float64 `json:"expected_rps"`
}

type Requirements struct {
	Compute     ComputeRequirements     `json:"compute"`
	Accelerator AcceleratorRequirements `json:"accelerator"`
	Deployment  json.RawMessage         `json:"deployment"`
	SLO         SLORequirements         `json:"slo"`
	Cost        CostRequirements        `json:"cost"`
}

type ComputeRequirements struct {
	CPUCoresMin   *int `json:"cpu_cores_min"`
	MemoryMiBMin  *int `json:"memory_mib_min"`
	StorageGiBMin *int `json:"storage_gib_min"`
}

type AcceleratorRequirements struct {
	Required              *bool   `json:"required"`
	Type                  *string `json:"type"`
	CountMin              *int    `json:"count_min"`
	MemoryMiBMinPerDevice *int    `json:"memory_mib_min_per_device"`
}

type SLORequirements struct {
	LatencyP95MsMax  *float64 `json:"latency_p95_ms_max"`
	ThroughputRPSMin *float64 `json:"throughput_rps_min"`
}

type CostRequirements struct {
	Currency       string   `json:"currency"`
	CostPerHourMax *float64 `json:"cost_per_hour_max"`
}

type SelectionReport struct {
	ProfileID  string              `json:"profile_id"`
	Provider   string              `json:"provider"`
	Region     string              `json:"region"`
	Validation ValidationResult    `json:"validation"`
	Candidates []Candidate         `json:"candidates"`
	Excluded   []ExcludedCandidate `json:"excluded"`
	Summary    json.RawMessage     `json:"summary"`
}

type ValidationResult struct {
	Valid                    *bool           `json:"valid"`
	Errors                   []string        `json:"errors"`
	Warnings                 []string        `json:"warnings"`
	Footprint                *ModelFootprint `json:"footprint"`
	CostCapInCatalogCurrency *float64        `json:"cost_cap_in_catalog_currency"`
}

type ModelFootprint struct {
	ModelID            string   `json:"model_id"`
	ParamsB            *float64 `json:"params_b"`
	Precision          string   `json:"precision"`
	BytesPerParam      float64  `json:"bytes_per_param"`
	WeightsGiB         float64  `json:"weights_gib"`
	KVCacheGiB         float64  `json:"kv_cache_gib"`
	TotalGPUMemGiB     float64  `json:"total_gpu_mem_gib"`
	PerDeviceGPUMemGiB float64  `json:"per_device_gpu_mem_gib"`
	RequiredGPUCount   int      `json:"required_gpu_count"`
	TensorParallelSize int      `json:"tensor_parallel_size"`
	CPUCores           int      `json:"cpu_cores"`
	RAMGiB             float64  `json:"ram_gib"`
	Notes              []string `json:"notes"`
}

type Candidate struct {
	Spec       VMSpec          `json:"spec"`
	Monitoring json.RawMessage `json:"monitoring"`
	Features   json.RawMessage `json:"features"`
}

type VMSpec struct {
	ProviderName        string   `json:"provider_name"`
	RegionName          string   `json:"region_name"`
	CSPSpecName         string   `json:"csp_spec_name"`
	SpecID              string   `json:"spec_id"`
	VCPU                *int     `json:"vcpu"`
	MemoryGiB           *float64 `json:"memory_gib"`
	StorageGiB          *int     `json:"storage_gib"`
	CostPerHour         *float64 `json:"cost_per_hour"`
	Currency            string   `json:"currency"`
	Architecture        string   `json:"architecture"`
	AcceleratorType     string   `json:"accelerator_type"`
	AcceleratorModel    string   `json:"accelerator_model"`
	AcceleratorCount    *int     `json:"accelerator_count"`
	AcceleratorMemoryGB *float64 `json:"accelerator_memory_gb"`
	NetworkGbps         *float64 `json:"network_gbps"`
	BareMetal           *bool    `json:"bare_metal"`
	InfraType           string   `json:"infra_type"`
	Description         string   `json:"description"`
}

type ExcludedCandidate struct {
	SpecID            string   `json:"spec_id"`
	CSPSpecName       string   `json:"csp_spec_name"`
	FailedConstraints []string `json:"failed_constraints"`
	Reasons           []string `json:"reasons"`
}
