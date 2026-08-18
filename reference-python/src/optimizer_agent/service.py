from __future__ import annotations

from typing import Any

from .policies import WEIGHTS
from .scaling import decide_operation
from .scoring import score_candidate


def _recommended_shape(requirement: dict[str, Any]) -> dict[str, Any]:
    hard = requirement["hardConstraints"]
    return {
        "nodeCount": 1,
        "minCpuCores": hard["minCpuCores"],
        "minMemoryGb": hard["minMemoryGb"],
        "acceleratorType": "NVIDIA_GPU" if hard.get("gpuCount", 0) else "NONE",
        "acceleratorCount": hard.get("gpuCount", 0),
        "minAcceleratorMemoryGb": hard.get("minGpuMemoryGb", 0),
    }


def optimize(
    candidates_input: dict[str, Any],
    monitoring_input: dict[str, Any],
    current_deployment: dict[str, Any] | None = None,
) -> dict[str, Any]:
    requirement = candidates_input["requirement"]
    if requirement.get("workloadType") != "INFERENCE":
        raise ValueError("MVP supports INFERENCE workloads only")
    policy_name = requirement.get("objective", "BALANCED")
    if policy_name not in WEIGHTS:
        raise ValueError(f"Unsupported objective: {policy_name}")

    candidates = candidates_input.get("candidates", [])
    if not candidates:
        return {
            "schemaVersion": "1.0",
            "requestId": candidates_input["requestId"],
            "decision": "NO_FEASIBLE_CANDIDATE",
            "recommendedShape": _recommended_shape(requirement),
            "ranking": [],
            "policy": {"name": policy_name, "version": "1.0"},
            "confidence": 0.0,
            "decisionReasons": ["EMPTY_FEASIBLE_CANDIDATE_SET"],
        }

    profiles = {p["resourceId"]: p for p in monitoring_input.get("profiles", [])}
    objective = requirement["serviceObjective"]
    ranking = [
        score_candidate(candidate, profiles.get(candidate["resourceId"]), objective, policy_name)
        for candidate in candidates
    ]
    ranking.sort(key=lambda item: (-item["finalScore"], item["resourceId"]))
    for index, item in enumerate(ranking, 1):
        item["rank"] = index

    deployed_id = (current_deployment or {}).get("deployedResourceId")
    history = monitoring_input.get("history", [])
    if deployed_id and not history and deployed_id in profiles:
        history = [profiles[deployed_id]]
    decision, decision_reasons = decide_operation(
        current_deployment,
        history,
        float(objective["maxLatencyMs"]),
        monitoring_input["observedAt"],
    )
    confidence = sum(item["confidence"] for item in ranking) / len(ranking)
    return {
        "schemaVersion": "1.0",
        "requestId": candidates_input["requestId"],
        "decision": decision,
        "recommendedShape": _recommended_shape(requirement),
        "ranking": ranking,
        "policy": {"name": policy_name, "version": "1.0"},
        "confidence": round(confidence, 6),
        "decisionReasons": decision_reasons,
    }

