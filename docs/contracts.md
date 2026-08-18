# JSON Contracts

## Canonical 계약

- `schemas/feasible_candidate_set.schema.json`
- `schemas/monitoring_snapshot.schema.json`
- `schemas/current_deployment.schema.json`
- `schemas/optimization_decision.schema.json`

모든 계약의 버전은 `1.0`이다. Go struct tag, 의미 검증, schema contract test가 이 파일들과 함께 변경돼야 한다.

## FeasibleCandidateSet

A가 hard constraint를 이미 검증한 후보군이다. B는 후보를 다시 배치 가능성 필터링하지 않고 static feature와 비용을 soft score로 사용한다. candidate `resourceId`는 요청 안에서 유일해야 한다.

## MonitoringSnapshot

`profiles`는 snapshot 시점의 최신 profile이며 resource별 최대 하나다. `history`는 각 관측에 개별 `observedAt`을 갖는다. 동일 `(resourceId, observedAt)`은 current/history 경계를 포함해 중복될 수 없다.

동적 metric은 부분 누락을 표현하기 위해 선택적이다. `resourceId`, `sampleCount`, `stale`은 관측을 해석하기 위한 핵심 metadata이므로 필수다.

## CurrentDeployment

`deployedResourceId`, 1 이상의 `replicaCount`, 선택적 `lastScaledAt`을 갖는다. scaling 이력은 이 resource만 사용한다.

## OptimizationDecision

첫 ranking 항목이 추천 후보다. `confidence`와 `fallbackUsed`도 첫 항목을 반영한다. 각 ranking 항목은 하위 점수, 사유, 경고, Dynamic Profile을 포함할 수 있다. 계산할 수 없는 하위 점수는 JSON `null`이다.

## 알 수 없는 필드와 오류

입력의 unknown field는 호환성 있는 무시가 아니라 계약 오류다. MVP 단계에서는 공급자와 소비자가 schema drift를 조기에 발견하는 것이 silent acceptance보다 안전하다. CLI는 오류를 stderr에 기록하고 1 또는 사용법 오류 2로 종료한다.

