# Review Questions and Answers

## Architecture

### 1. 이 에이전트의 한 문장 책임은 무엇인가?

A가 hard constraint로 만든 후보군을 동적 상태와 soft objective로 순위화하고 현재 배포의 운영 동작을 결정한다.

### 2. 전체 실행 흐름은 무엇인가?

CLI → JSON Adapter → Validation → Dynamic Profiler → Scorer → Ranking → ScalingPolicy → OptimizationService → JSON Output이다.

### 3. service 패키지는 수식을 직접 계산하는가?

아니다. 검증, profiling, scoring, ranking, scaling의 호출 순서와 결과 조립을 담당한다.

### 4. 외부 cloud 호출은 어디에 있는가?

없다. 이번 MVP는 판단 JSON까지만 만들며 VM 생성·삭제는 범위 밖이다.

## Go 구조

### 5. `internal`을 사용한 이유는?

현재 패키지가 외부 공개 SDK가 아니라 한 executable의 내부 구현임을 Go import 규칙으로 명확히 하기 위해서다.

### 6. `cmd/optimizer-agent`에는 왜 코드가 거의 없는가?

process 종료만 담당하게 하여 CLI 동작을 `appcli.Run`에서 writer와 argument를 주입해 테스트할 수 있게 했다.

### 7. Go 버전과 재현 방법은?

Go 1.26.5를 go.mod와 CI에 고정하고 로컬에서는 `/home/icns/taek/tools/go1.26.5`와 `GOTOOLCHAIN=local`을 사용한다.

### 8. 외부 dependency가 없는 이유는?

계약과 CLI가 아직 작아 표준 라이브러리로 충분하며 dependency와 학습 표면을 줄이기 위해서다.

## JSON 계약

### 9. unknown field는 어떻게 처리하는가?

`DisallowUnknownFields`로 거부하고 CLI stderr에 오류를 출력한다.

### 10. 왜 unknown field를 무시하지 않는가?

초기 기관 계약에서 오타와 schema drift가 조용히 누락되는 위험이 forward compatibility보다 크기 때문이다.

### 11. 0과 누락 metric을 어떻게 구분하는가?

동적 metric을 pointer로 표현한다. 0을 가리키는 pointer는 실측 0이고 nil은 측정 없음이다.

### 12. history timestamp는 어디에 있는가?

각 history 항목의 `observedAt`에 있다. current profile은 snapshot의 `observedAt`을 상속한다.

### 13. 어떤 중복을 거부하는가?

candidate resourceId, current profile resourceId, history/current 전체의 `(resourceId, observedAt)` 중복을 거부한다.

### 14. Schema와 Go 검증의 정합성은 어떻게 지키는가?

schema contract test가 필수 필드·버전·enum을 Go 상수와 비교하고 fixture가 strict decoder와 validator를 통과하거나 의도대로 실패하는지 검사한다.

## Scoring

### 15. 다섯 하위 점수는 무엇인가?

Static Suitability, Availability, Performance, Cost Efficiency, Reliability다.

### 16. Availability에서 GPU memory 가중치가 가장 큰 이유는?

추론 workload가 GPU memory 부족에 민감하다는 초기 baseline 가정 때문이다. 실측 후 변경 가능한 policy다.

### 17. SLA 위반 latency는 어떻게 처리하는가?

latency ratio로 기본 점수를 낮추고 SLA 위반일 때 최소 0.4인 추가 penalty factor를 곱한다.

### 18. 비용이 maxHourlyCost와 같으면 cost score는?

`1-cost/maxCost`이므로 0이다.

### 19. 가중치 합을 왜 exact equality로 검사하지 않는가?

십진 소수 합이 이진 float에서 1.0000000000000002처럼 표현될 수 있어 `1e-9` tolerance가 필요하다.

### 20. 부분 누락 final score는 어떻게 계산하는가?

없는 하위 점수의 항을 제거하고 남은 정책 가중치 합으로 weighted sum을 나눈다.

### 21. fallback candidate에 점수 penalty가 있는가?

없다. warning, fallbackUsed, confidence로만 데이터 부족을 드러낸다.

## Dynamic Profiling

### 22. P95 방식은 무엇인가?

정렬 후 `ceil(0.95N)-1` index의 nearest-rank 값이다.

### 23. Queue trend의 단위는?

최소제곱 선형 기울기로 계산한 window당 queueLength 변화량이다.

### 24. stale 관측은 평균에서 0으로 취급하는가?

아니다. 집계 대상에서 완전히 제외하고 excludedStaleCount를 증가시킨다.

### 25. saturationRatio 분모는 무엇인가?

GPU, GPU memory, latency, queue 중 하나 이상 있어 포화 여부를 평가할 수 있는 유효 구간 수다.

### 26. freshness는 어떻게 계산하는가?

최신 유효 관측 age가 0이면 1이고 `2×windowSeconds`에서 0이 되도록 선형 감소시킨다.

### 27. confidence의 세 요소는?

동적 scoring metric 완전성 40%, freshness 30%, sample adequacy 30%다.

## Ranking과 결정성

### 28. 정렬에는 출력 반올림 점수를 쓰는가?

아니다. 반올림 전 raw score를 쓴다.

### 29. raw score도 완전히 같으면 어떻게 하는가?

resourceId 사전순으로 정렬한다.

### 30. 같은 입력이 같은 JSON을 만드는 근거는?

현재 시각이나 난수를 읽지 않고, map iteration 결과로 ranking을 만들지 않으며, 명시적 sort와 struct 기반 JSON encoding을 사용한다.

## Scaling

### 31. Scorer와 ScalingPolicy가 분리된 핵심 이유는?

Scorer는 모든 후보의 상대 품질을 비교하지만 scaling은 현재 배포 하나의 지속 상태를 판단하기 때문이다.

### 32. 다른 VM의 과부하가 현재 VM SCALE_OUT을 유발할 수 있는가?

없다. deployedResourceId의 timeline만 사용한다.

### 33. 연속 관측의 기본 정의는?

인접 timestamp gap이 `0.8~1.2 × windowSeconds` 범위인 최신 suffix다.

### 34. stale window를 제거한 양옆 값은 이어지는가?

보통 gap이 두 window가 되어 최대 1.2배를 넘으므로 이어지지 않는다.

### 35. 한 번의 GPU spike 결과는?

최근 3개 모두 과부하가 아니므로 KEEP이다.

### 36. Scale-in에서 latency가 누락되면?

안전 증거가 부족하므로 KEEP이다.

### 37. Cooldown은 언제 적용되는가?

lastScaledAt 이후 600초 미만이면 다른 조건보다 먼저 KEEP한다.

### 38. 최신 history가 너무 오래됐으면?

snapshot과의 gap이 최대 연속 허용 간격보다 크면 `LATEST_OBSERVATION_NOT_FRESH`로 KEEP한다.

## 테스트와 디버깅

### 39. 대표 네 golden case는 무엇인가?

normal KEEP, overloaded SCALE_OUT, underutilized SCALE_IN, partial fallback KEEP이다.

### 40. Python test가 한 개 실패했던 이유는?

정책 합을 tolerance가 아닌 `==1.0`으로 비교했기 때문이다.

### 41. Schema 오류와 semantic 오류의 차이는?

unknown field나 JSON 형식은 adapter에서, 지원하지 않는 version·중복·범위·미래 시각은 validation에서 잡힌다.

### 42. 테스트 실패 시 먼저 볼 순서는?

실패한 test 이름 → fixture → validation/profiler output → subScores → raw final score → decisionReasons 순서가 효율적이다.

### 43. 새 objective를 추가하려면 무엇을 바꿔야 하는가?

domain 상수, policy weights, candidate/output schema enum, schema contract test, ranking fixture test와 README를 함께 바꾼다.

### 44. Queue threshold를 바꾸려면?

`policy.Config` 기본값과 관련 scaling test, assumptions/formulas 문서를 함께 변경한다.

### 45. 이 프로젝트를 자기 경험으로 설명하려면 최소 무엇을 할 수 있어야 하는가?

흐름을 직접 그리고, 후보 하나를 손으로 계산하고, scaling 연속성과 fallback 설계를 설명하고, test 실패를 추적하며, 정책 변경을 코드·schema·test에 안전하게 반영할 수 있어야 한다.
