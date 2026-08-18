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

`windowSeconds`는 1~86,400초, 관측 하나의 `sampleCount`는 0~10,000,000으로 제한한다. 이는 모델의 이론적 한계가 아니라 MVP 운영 guardrail이다. 하루보다 긴 집계 window는 현재의 scaling 연속성 의미와 맞지 않으며, 천만 건을 넘는 단일 window 표본은 원시 count 대신 사전 집계를 사용해야 한다. 구현은 이 상한과 별개로 총 sample 합산과 duration 변환도 overflow 여부를 검사한다.

## CurrentDeployment

`deployedResourceId`, 1 이상의 `replicaCount`, 선택적 `lastScaledAt`을 갖는다. scaling 이력은 이 resource만 사용한다.

CurrentDeployment가 존재해도 snapshot의 `profiles`에 deployed resource의 현재 관측이 없으면 과거 history만으로 상태를 추정하지 않는다. Ranking은 다른 후보의 관측으로 계속 계산하지만 scaling은 `KEEP`과 `MISSING_CURRENT_DEPLOYMENT_PROFILE`을 반환한다. 현재 profile이 stale이거나 metric이 전혀 없으면 동일하게 history-only scaling을 금지하고 `NO_USABLE_CURRENT_DEPLOYMENT_PROFILE`을 반환한다.

## OptimizationDecision

첫 ranking 항목이 추천 후보다. `confidence`와 `fallbackUsed`도 첫 항목을 반영한다. 각 ranking 항목은 하위 점수, 사유, 경고, Dynamic Profile을 포함할 수 있다. 계산할 수 없는 하위 점수는 JSON `null`이다.

## 알 수 없는 필드와 오류

입력의 unknown field는 호환성 있는 무시가 아니라 계약 오류다. MVP 단계에서는 공급자와 소비자가 schema drift를 조기에 발견하는 것이 silent acceptance보다 안전하다. CLI는 오류를 stderr에 기록하고 1 또는 사용법 오류 2로 종료한다.

JSON property 이름은 대소문자를 정확히 구분한다. 예를 들어 `SchemaVersion`과 `ResourceId`는 각각 `schemaVersion`, `resourceId`의 별칭으로 허용하지 않는다. 이는 `encoding/json`의 기본 case-insensitive fallback보다 엄격한 정책이다.
