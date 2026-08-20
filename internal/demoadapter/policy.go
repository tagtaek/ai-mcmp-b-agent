package demoadapter

import (
	"fmt"
	"math"

	"ai-mcmp-b-agent/internal/domain"
)

const (
	DemoContractVersion             = "0.1"
	DemoDefaultObjective            = domain.ObjectiveBalanced
	DemoDefaultOverProvisioning     = 0.5
	DemoHardConstraintCompatibility = 1.0
	DemoMonitoringWindowSeconds     = 300
	DemoNoAcceleratorModel          = "NONE"
)

const (
	WarningObjectiveDefaulted        = "DEMO_OBJECTIVE_DEFAULTED_BALANCED"
	WarningOverProvisioningDefaulted = "DEMO_OVER_PROVISIONING_DEFAULTED"
	WarningADatasheetIgnored         = "A_DATASHEET_MONITORING_IGNORED"
	WarningStaticFallback            = "DEMO_EMPTY_MONITORING_STATIC_FALLBACK"
	WarningMaxLatencyOmitted         = "DEMO_MAX_LATENCY_OMITTED"
	WarningMinThroughputOmitted      = "DEMO_MIN_THROUGHPUT_OMITTED"
	WarningMaxHourlyCostOmitted      = "DEMO_MAX_HOURLY_COST_OMITTED"
	WarningNoGPUModelDefaulted       = "DEMO_NO_GPU_MODEL_DEFAULTED_NONE"
)

type Policy struct {
	DefaultObjective        string
	DefaultOverProvisioning float64
	GPUCompatibility        float64
	MonitoringWindowSeconds int
	NoAcceleratorModel      string
}

func DefaultPolicy() Policy {
	return Policy{
		DefaultObjective:        DemoDefaultObjective,
		DefaultOverProvisioning: DemoDefaultOverProvisioning,
		GPUCompatibility:        DemoHardConstraintCompatibility,
		MonitoringWindowSeconds: DemoMonitoringWindowSeconds,
		NoAcceleratorModel:      DemoNoAcceleratorModel,
	}
}

func (p Policy) Validate() error {
	if p.DefaultObjective != domain.ObjectiveBalanced {
		return fmt.Errorf("demo default objective must be %q", domain.ObjectiveBalanced)
	}
	if !normalized(p.DefaultOverProvisioning) {
		return fmt.Errorf("demo default overProvisioning must be finite and between 0 and 1")
	}
	if !normalized(p.GPUCompatibility) {
		return fmt.Errorf("demo GPU compatibility must be finite and between 0 and 1")
	}
	if p.MonitoringWindowSeconds < 1 || p.MonitoringWindowSeconds > domain.MaxMonitoringWindowSeconds {
		return fmt.Errorf("demo monitoring window must be between 1 and %d", domain.MaxMonitoringWindowSeconds)
	}
	if p.NoAcceleratorModel == "" {
		return fmt.Errorf("demo no-accelerator model token must not be empty")
	}
	return nil
}

func normalized(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0) && value >= 0 && value <= 1
}
