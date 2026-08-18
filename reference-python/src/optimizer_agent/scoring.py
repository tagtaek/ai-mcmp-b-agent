from __future__ import annotations

from typing import Any

from .policies import WEIGHTS


def clamp(value: float, minimum: float = 0.0, maximum: float = 1.0) -> float:
    return max(minimum, min(maximum, value))


def _mean(values: list[float]) -> float:
    return sum(values) / len(values) if values else 0.0


def static_suitability(features: dict[str, Any]) -> float:
    compatibility = clamp(float(features.get("gpuCompatibility", 1.0)))
    headroom = _mean(
        [
            clamp(float(features.get("cpuHeadroom", 0.0)) / 1.0),
            clamp(float(features.get("memoryHeadroom", 0.0)) / 1.0),
        ]
    )
    over_provisioning = clamp(float(features.get("overProvisioning", 0.0)))
    return clamp(0.5 * compatibility + 0.4 * headroom + 0.1 * (1 - over_provisioning))


def availability(profile: dict[str, Any]) -> float:
    return clamp(
        0.15 * (1 - clamp(float(profile["cpuUtilization"])))
        + 0.20 * (1 - clamp(float(profile["memoryUtilization"])))
        + 0.30 * (1 - clamp(float(profile["gpuUtilization"])))
        + 0.35 * (1 - clamp(float(profile["gpuMemoryUtilization"])))
    )


def performance(profile: dict[str, Any], objective: dict[str, Any]) -> float:
    max_latency = float(objective["maxLatencyMs"])
    min_throughput = float(objective["minThroughputRps"])
    observed_latency = max(float(profile["latencyP95Ms"]), 1e-9)
    observed_throughput = max(float(profile["throughputRps"]), 0.0)
    latency_score = clamp(max_latency / observed_latency)
    throughput_score = clamp(observed_throughput / max(min_throughput, 1e-9))
    score = 0.60 * latency_score + 0.40 * throughput_score
    if observed_latency > max_latency:
        score *= max(0.4, max_latency / observed_latency)
    return clamp(score)


def cost_efficiency(hourly_cost: float, max_hourly_cost: float | None) -> float:
    if hourly_cost < 0:
        raise ValueError("hourlyCost cannot be negative")
    if max_hourly_cost is None or max_hourly_cost <= 0:
        return 1 / (1 + hourly_cost)
    return clamp(1 - hourly_cost / max_hourly_cost)


def reliability(profile: dict[str, Any]) -> float:
    return clamp(
        0.60 * clamp(float(profile["deploymentSuccessRate"]))
        + 0.40 * (1 - clamp(float(profile["failureRate"])))
    )


def score_candidate(
    candidate: dict[str, Any],
    profile: dict[str, Any] | None,
    service_objective: dict[str, Any],
    policy_name: str,
) -> dict[str, Any]:
    weights = WEIGHTS[policy_name]
    scores: dict[str, float | None] = {
        "staticSuitability": static_suitability(candidate.get("staticFeatures", {})),
        "availability": None,
        "performance": None,
        "costEfficiency": cost_efficiency(
            float(candidate["resource"]["hourlyCost"]),
            service_objective.get("maxHourlyCost"),
        ),
        "reliability": None,
    }
    warnings: list[str] = []
    reasons: list[str] = []

    usable_profile = profile is not None and not profile.get("stale", False)
    if usable_profile:
        scores["availability"] = availability(profile)
        scores["performance"] = performance(profile, service_objective)
        scores["reliability"] = reliability(profile)
        if float(profile["latencyP95Ms"]) <= float(service_objective["maxLatencyMs"]):
            reasons.append("P95_LATENCY_WITHIN_SLA")
        else:
            warnings.append("LATENCY_SLA_VIOLATION")
        if float(profile["deploymentSuccessRate"]) >= 0.95:
            reasons.append("HIGH_DEPLOYMENT_SUCCESS_RATE")
    else:
        warnings.extend(["MISSING_DYNAMIC_PROFILE", "STATIC_FALLBACK_USED"])

    available = {name: value for name, value in scores.items() if value is not None}
    effective_weight = sum(weights[name] for name in available)
    final_score = sum(weights[name] * float(value) for name, value in available.items()) / effective_weight

    if float(candidate["resource"]["hourlyCost"]) <= float(service_objective.get("maxHourlyCost", float("inf"))):
        reasons.append("COST_WITHIN_OBJECTIVE")
    reasons.append("HARD_CONSTRAINTS_PREVALIDATED_BY_A")

    data_confidence = 0.45 if not usable_profile else clamp(min(1.0, float(profile.get("sampleCount", 0)) / 100))
    return {
        "resourceId": candidate["resourceId"],
        "finalScore": round(final_score, 6),
        "subScores": {name: None if value is None else round(float(value), 6) for name, value in scores.items()},
        "reasons": reasons,
        "warnings": warnings,
        "confidence": round(data_confidence, 6),
    }

