from __future__ import annotations

WEIGHTS: dict[str, dict[str, float]] = {
    "BALANCED": {
        "staticSuitability": 0.30,
        "availability": 0.20,
        "performance": 0.25,
        "costEfficiency": 0.15,
        "reliability": 0.10,
    },
    "PERFORMANCE": {
        "staticSuitability": 0.20,
        "availability": 0.25,
        "performance": 0.40,
        "costEfficiency": 0.05,
        "reliability": 0.10,
    },
    "COST": {
        "staticSuitability": 0.20,
        "availability": 0.15,
        "performance": 0.15,
        "costEfficiency": 0.40,
        "reliability": 0.10,
    },
}


def validate_weights() -> None:
    for name, weights in WEIGHTS.items():
        if abs(sum(weights.values()) - 1.0) > 1e-9:
            raise ValueError(f"{name} policy weights must sum to 1")


validate_weights()

