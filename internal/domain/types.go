package domain

import "time"

const (
	SchemaVersion1       = "1.0"
	WorkloadInference    = "INFERENCE"
	ObjectiveBalanced    = "BALANCED"
	ObjectivePerformance = "PERFORMANCE"
	ObjectiveCost        = "COST"

	// These are operational guardrails for one monitoring observation, not
	// workload-model limits. They keep time conversion and aggregation bounded.
	MaxMonitoringWindowSeconds = 86_400
	MaxMonitoringSampleCount   = 10_000_000
)

const (
	DecisionDeploy              = "DEPLOY"
	DecisionKeep                = "KEEP"
	DecisionScaleOut            = "SCALE_OUT"
	DecisionScaleIn             = "SCALE_IN"
	DecisionNoFeasibleCandidate = "NO_FEASIBLE_CANDIDATE"
)

type FeasibleCandidateSet struct {
	SchemaVersion     string             `json:"schemaVersion"`
	RequestID         string             `json:"requestId"`
	ObservedAt        time.Time          `json:"observedAt"`
	Requirement       Requirement        `json:"requirement"`
	Candidates        []Candidate        `json:"candidates"`
	ExcludedResources []ExcludedResource `json:"excludedResources,omitempty"`
}

type Requirement struct {
	WorkloadType     string           `json:"workloadType"`
	Objective        string           `json:"objective"`
	HardConstraints  HardConstraints  `json:"hardConstraints"`
	ServiceObjective ServiceObjective `json:"serviceObjective"`
}

type HardConstraints struct {
	MinCPUCores    *int     `json:"minCpuCores"`
	MinMemoryGB    *float64 `json:"minMemoryGb"`
	GPUCount       *int     `json:"gpuCount"`
	MinGPUMemoryGB *float64 `json:"minGpuMemoryGb"`
}

type ServiceObjective struct {
	MaxLatencyMS     *float64 `json:"maxLatencyMs"`
	MinThroughputRPS *float64 `json:"minThroughputRps"`
	MaxHourlyCost    *float64 `json:"maxHourlyCost"`
}

type Candidate struct {
	ResourceID     string         `json:"resourceId"`
	Resource       Resource       `json:"resource"`
	StaticFeatures StaticFeatures `json:"staticFeatures"`
}

type Resource struct {
	CPUCores         *int     `json:"cpuCores"`
	MemoryTotalGB    *float64 `json:"memoryTotalGb"`
	GPUModel         string   `json:"gpuModel"`
	GPUCount         *int     `json:"gpuCount"`
	GPUMemoryTotalGB *float64 `json:"gpuMemoryTotalGb"`
	HourlyCost       *float64 `json:"hourlyCost"`
}

type StaticFeatures struct {
	CPUHeadroom      *float64 `json:"cpuHeadroom"`
	MemoryHeadroom   *float64 `json:"memoryHeadroom"`
	GPUCompatibility *float64 `json:"gpuCompatibility"`
	OverProvisioning *float64 `json:"overProvisioning"`
}

type ExcludedResource struct {
	ResourceID string   `json:"resourceId"`
	Reasons    []string `json:"reasons,omitempty"`
}

type MonitoringSnapshot struct {
	SchemaVersion string                  `json:"schemaVersion"`
	ObservedAt    time.Time               `json:"observedAt"`
	WindowSeconds *int                    `json:"windowSeconds"`
	Profiles      []MonitoringProfile     `json:"profiles"`
	History       []MonitoringObservation `json:"history,omitempty"`
}

// MonitoringProfile keeps metrics optional because partial telemetry is a
// supported state. Pointers distinguish a missing field from a measured zero.
type MonitoringProfile struct {
	ResourceID            string   `json:"resourceId"`
	CPUUtilization        *float64 `json:"cpuUtilization,omitempty"`
	MemoryUtilization     *float64 `json:"memoryUtilization,omitempty"`
	GPUUtilization        *float64 `json:"gpuUtilization,omitempty"`
	GPUMemoryUtilization  *float64 `json:"gpuMemoryUtilization,omitempty"`
	LatencyP95MS          *float64 `json:"latencyP95Ms,omitempty"`
	ThroughputRPS         *float64 `json:"throughputRps,omitempty"`
	QueueLength           *int     `json:"queueLength,omitempty"`
	FailureRate           *float64 `json:"failureRate,omitempty"`
	DeploymentSuccessRate *float64 `json:"deploymentSuccessRate,omitempty"`
	SampleCount           *int     `json:"sampleCount"`
	Stale                 *bool    `json:"stale"`
}

type MonitoringObservation struct {
	MonitoringProfile
	ObservedAt time.Time `json:"observedAt"`
}

type CurrentDeployment struct {
	SchemaVersion      string     `json:"schemaVersion"`
	DeployedResourceID string     `json:"deployedResourceId"`
	ReplicaCount       *int       `json:"replicaCount"`
	LastScaledAt       *time.Time `json:"lastScaledAt,omitempty"`
}

type MetricStats struct {
	Mean *float64 `json:"mean,omitempty"`
	Max  *float64 `json:"max,omitempty"`
	P95  *float64 `json:"p95,omitempty"`
}

type DynamicProfile struct {
	ResourceID            string      `json:"resourceId"`
	LatestObservedAt      *time.Time  `json:"latestObservedAt,omitempty"`
	ValidObservationCount int         `json:"validObservationCount"`
	ExcludedStaleCount    int         `json:"excludedStaleCount"`
	ExcludedUnusableCount int         `json:"excludedUnusableCount"`
	CPUUtilization        MetricStats `json:"cpuUtilization"`
	MemoryUtilization     MetricStats `json:"memoryUtilization"`
	GPUUtilization        MetricStats `json:"gpuUtilization"`
	GPUMemoryUtilization  MetricStats `json:"gpuMemoryUtilization"`
	LatencyP95MS          MetricStats `json:"latencyP95Ms"`
	ThroughputRPS         MetricStats `json:"throughputRps"`
	QueueLength           MetricStats `json:"queueLength"`
	FailureRate           MetricStats `json:"failureRate"`
	DeploymentSuccessRate MetricStats `json:"deploymentSuccessRate"`
	QueueTrendPerWindow   *float64    `json:"queueTrendPerWindow,omitempty"`
	SaturationRatio       *float64    `json:"saturationRatio,omitempty"`
	DataCompleteness      float64     `json:"dataCompleteness"`
	Freshness             float64     `json:"freshness"`
	SampleAdequacy        float64     `json:"sampleAdequacy"`
	TotalSampleCount      int         `json:"totalSampleCount"`
	Confidence            float64     `json:"confidence"`
}

type SubScores struct {
	StaticSuitability *float64 `json:"staticSuitability"`
	Availability      *float64 `json:"availability"`
	Performance       *float64 `json:"performance"`
	CostEfficiency    *float64 `json:"costEfficiency"`
	Reliability       *float64 `json:"reliability"`
}

type RankingItem struct {
	Rank           int             `json:"rank"`
	ResourceID     string          `json:"resourceId"`
	FinalScore     float64         `json:"finalScore"`
	SubScores      SubScores       `json:"subScores"`
	Reasons        []string        `json:"reasons"`
	Warnings       []string        `json:"warnings"`
	Confidence     float64         `json:"confidence"`
	FallbackUsed   bool            `json:"fallbackUsed"`
	DynamicProfile *DynamicProfile `json:"dynamicProfile,omitempty"`
	RawFinalScore  float64         `json:"-"`
}

type RecommendedShape struct {
	NodeCount              int     `json:"nodeCount"`
	MinCPUCores            int     `json:"minCpuCores"`
	MinMemoryGB            float64 `json:"minMemoryGb"`
	AcceleratorType        string  `json:"acceleratorType"`
	AcceleratorCount       int     `json:"acceleratorCount"`
	MinAcceleratorMemoryGB float64 `json:"minAcceleratorMemoryGb"`
}

type PolicyDescriptor struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type OptimizationDecision struct {
	SchemaVersion    string           `json:"schemaVersion"`
	RequestID        string           `json:"requestId"`
	Decision         string           `json:"decision"`
	RecommendedShape RecommendedShape `json:"recommendedShape"`
	Ranking          []RankingItem    `json:"ranking"`
	Policy           PolicyDescriptor `json:"policy"`
	Confidence       float64          `json:"confidence"`
	FallbackUsed     bool             `json:"fallbackUsed"`
	DecisionReasons  []string         `json:"decisionReasons"`
}
