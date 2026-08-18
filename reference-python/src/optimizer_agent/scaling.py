from __future__ import annotations

from datetime import datetime
from typing import Any


def _parse_time(value: str) -> datetime:
    return datetime.fromisoformat(value.replace("Z", "+00:00"))


def _scale_out(profile: dict[str, Any], max_latency_ms: float, high_queue: int) -> bool:
    return (
        float(profile["gpuUtilization"]) >= 0.85
        or float(profile["gpuMemoryUtilization"]) >= 0.90
        or float(profile["latencyP95Ms"]) > max_latency_ms
        or int(profile.get("queueLength", 0)) > high_queue
    )


def _scale_in(profile: dict[str, Any], max_latency_ms: float, low_queue: int) -> bool:
    return (
        float(profile["gpuUtilization"]) <= 0.30
        and float(profile["latencyP95Ms"]) <= max_latency_ms
        and int(profile.get("queueLength", 0)) <= low_queue
    )


def decide_operation(
    current: dict[str, Any] | None,
    history: list[dict[str, Any]],
    max_latency_ms: float,
    observed_at: str,
    high_queue: int = 10,
    low_queue: int = 1,
    cooldown_seconds: int = 600,
) -> tuple[str, list[str]]:
    if not current or not current.get("deployedResourceId"):
        return "DEPLOY", ["NO_CURRENT_DEPLOYMENT"]

    last_scaled_at = current.get("lastScaledAt")
    if last_scaled_at:
        elapsed = (_parse_time(observed_at) - _parse_time(last_scaled_at)).total_seconds()
        if elapsed < cooldown_seconds:
            return "KEEP", ["SCALING_COOLDOWN_ACTIVE"]

    valid = [p for p in history if not p.get("stale", False)]
    if len(valid) >= 3 and all(_scale_out(p, max_latency_ms, high_queue) for p in valid[-3:]):
        return "SCALE_OUT", ["SUSTAINED_OVERLOAD_3_WINDOWS"]
    if len(valid) >= 5 and all(_scale_in(p, max_latency_ms, low_queue) for p in valid[-5:]):
        return "SCALE_IN", ["SUSTAINED_UNDERUTILIZATION_5_WINDOWS"]
    return "KEEP", ["NO_SCALING_THRESHOLD_MET"]

