from copy import deepcopy

from optimizer_agent.service import optimize


def profile(resource_id="vm-b", **overrides):
    value = {
        "resourceId": resource_id,
        "cpuUtilization": 0.5,
        "memoryUtilization": 0.5,
        "gpuUtilization": 0.5,
        "gpuMemoryUtilization": 0.5,
        "latencyP95Ms": 350,
        "throughputRps": 12,
        "queueLength": 2,
        "failureRate": 0.01,
        "deploymentSuccessRate": 0.99,
        "sampleCount": 100,
        "stale": False,
    }
    value.update(overrides)
    return value


def test_three_overloaded_windows_scale_out(candidates, monitoring, current):
    data = deepcopy(monitoring)
    data["history"] = [profile(gpuUtilization=0.9) for _ in range(3)]
    assert optimize(candidates, data, current)["decision"] == "SCALE_OUT"


def test_five_underutilized_windows_scale_in(candidates, monitoring, current):
    data = deepcopy(monitoring)
    data["history"] = [
        profile(gpuUtilization=0.2, gpuMemoryUtilization=0.25, latencyP95Ms=250, queueLength=0)
        for _ in range(5)
    ]
    assert optimize(candidates, data, current)["decision"] == "SCALE_IN"


def test_single_spike_keeps_current_capacity(candidates, monitoring, current):
    data = deepcopy(monitoring)
    data["history"] = [profile(), profile(), profile(gpuUtilization=0.95)]
    assert optimize(candidates, data, current)["decision"] == "KEEP"


def test_cooldown_blocks_scaling(candidates, monitoring, current):
    data = deepcopy(monitoring)
    data["history"] = [profile(gpuUtilization=0.95) for _ in range(3)]
    deployment = deepcopy(current)
    deployment["lastScaledAt"] = "2026-08-14T09:55:00+09:00"
    result = optimize(candidates, data, deployment)
    assert result["decision"] == "KEEP"
    assert "SCALING_COOLDOWN_ACTIVE" in result["decisionReasons"]

