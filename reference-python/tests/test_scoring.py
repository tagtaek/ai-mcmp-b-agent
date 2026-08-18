from copy import deepcopy

from optimizer_agent.policies import WEIGHTS
from optimizer_agent.scoring import performance
from optimizer_agent.service import optimize


def test_policy_weights_sum_to_one():
    assert all(sum(weights.values()) == 1.0 for weights in WEIGHTS.values())


def test_balanced_policy_ranks_healthy_candidate_first(candidates, monitoring):
    result = optimize(candidates, monitoring)
    assert result["ranking"][0]["resourceId"] in {"vm-a", "vm-b"}
    assert result["decision"] == "DEPLOY"


def test_performance_policy_prefers_high_performance_vm(candidates, monitoring):
    data = deepcopy(candidates)
    data["requirement"]["objective"] = "PERFORMANCE"
    result = optimize(data, monitoring)
    assert result["ranking"][0]["resourceId"] == "vm-a"


def test_cost_policy_rewards_low_cost_vm(candidates, monitoring):
    data = deepcopy(candidates)
    data["requirement"]["objective"] = "COST"
    result = optimize(data, monitoring)
    order = [item["resourceId"] for item in result["ranking"]]
    assert order.index("vm-c") < order.index("vm-a")


def test_high_load_lowers_ranking(candidates, monitoring):
    result = optimize(candidates, monitoring)
    order = [item["resourceId"] for item in result["ranking"]]
    assert order.index("vm-c") > order.index("vm-b")


def test_sla_violation_is_penalized():
    objective = {"maxLatencyMs": 500, "minThroughputRps": 10}
    healthy = {"latencyP95Ms": 400, "throughputRps": 12}
    violating = {"latencyP95Ms": 1000, "throughputRps": 12}
    assert performance(violating, objective) < performance(healthy, objective)


def test_missing_profile_uses_static_fallback(candidates, monitoring):
    result = optimize(candidates, monitoring)
    vm_e = next(item for item in result["ranking"] if item["resourceId"] == "vm-e")
    assert "MISSING_DYNAMIC_PROFILE" in vm_e["warnings"]
    assert "STATIC_FALLBACK_USED" in vm_e["warnings"]
    assert vm_e["confidence"] == 0.45


def test_same_input_is_deterministic(candidates, monitoring):
    assert optimize(candidates, monitoring) == optimize(candidates, monitoring)


def test_empty_candidate_set_returns_explicit_decision(candidates, monitoring):
    data = deepcopy(candidates)
    data["candidates"] = []
    result = optimize(data, monitoring)
    assert result["decision"] == "NO_FEASIBLE_CANDIDATE"
    assert result["ranking"] == []

