# Implementation Walkthrough

## 전체 요청에서 출력까지

1. `cmd/optimizer-agent/main.go`가 process argument와 stdout/stderr를 `appcli.Run`에 넘긴다.
2. `appcli.Run`이 필수 flag를 확인하고 JSON 파일을 adapter로 읽는다.
3. adapter는 unknown field와 두 번째 JSON 값을 거부한다.
4. `service.Optimize`가 policy 설정과 세 입력 객체를 의미 검증한다.
5. profiler가 current profile과 history를 resource별로 묶고 시간순으로 정렬한다.
6. profiler가 stale/unusable 관측을 제외하고 통계·freshness·confidence를 계산한다.
7. scorer가 candidate마다 정적 적합도, 가용성, 성능, 비용, 안정성을 계산한다.
8. 누락값이 있으면 사용 가능한 metric과 하위 점수의 가중치를 재정규화한다.
9. ranking이 반올림 전 finalScore로 정렬하고 resourceId로 동점을 해소한다.
10. scaling policy가 현재 배포 resource의 최신 연속 관측만으로 KEEP/SCALE_OUT/SCALE_IN을 판단한다.
11. service가 추천 shape, ranking 1위 confidence, decision reason을 출력 객체로 조립한다.
12. adapter가 들여쓰기된 결정적 JSON을 stdout 또는 파일에 쓴다.

## 핵심 함수 입력과 출력

### `adapter.DecodeStrict[T]`

- 입력: JSON `io.Reader`
- 출력: 타입 `T` 또는 decode error
- 경계: 파일 형식만 담당하며 업무 의미는 검증하지 않는다.

### `validation.CandidateSet`, `Monitoring`, `CurrentDeployment`

- 입력: decode된 domain 값
- 출력: nil 또는 JSON path가 포함된 error
- 책임: 지원 버전, enum, 필수값, 범위, 중복, 시간 순서

### `profiling.BuildAll`

- 입력: MonitoringSnapshot, ServiceObjective, Policy Config
- 출력: `map[resourceId]DynamicProfile`
- 책임: 이력 구성, 통계, trend, saturation, completeness, freshness, sample adequacy, confidence

### `scoring.ScoreCandidate`

- 입력: Candidate, 선택적 DynamicProfile, ServiceObjective, objective 이름
- 출력: 아직 rank가 배정되지 않은 RankingItem
- 책임: 하위 점수와 finalScore, warning/reason, fallback 여부

### `scoring.Rank`

- 입력: RankingItem slice
- 출력: 같은 slice를 결정적으로 정렬하고 rank를 부여

### `decision.DecideScaling`

- 입력: 선택적 CurrentDeployment, MonitoringSnapshot, ServiceObjective, Policy Config
- 출력: operation, reason 목록, error
- 책임: cooldown, resource filtering, 연속성, 3/5구간 조건

### `service.Optimize`

- 입력: 세 계약 객체와 Config
- 출력: OptimizationDecision 또는 error
- 책임: 순서를 조립하고 최종 계약을 만든다. 개별 수식은 직접 소유하지 않는다.

## Scorer와 ScalingPolicy를 분리한 이유

Ranking은 모든 후보를 상대 비교하지만 scaling은 현재 배포 하나의 시간적 증거를 검사한다. 예를 들어 `vm-c`가 높은 부하라서 ranking이 내려가는 것은 정상이다. 그러나 현재 배포가 `vm-b`라면 `vm-c`의 부하는 `vm-b` SCALE_OUT의 근거가 될 수 없다. Python 참고 구현은 history resource를 필터링하지 않아 이 경계를 침범했다. Go 구현은 별도 패키지와 별도 입력 선택으로 이를 구조적으로 막는다.

## `monitoring_normal.json` 처리 추적

### 1. Decode와 Validation

- 후보 5개, 현재 profile 4개를 읽는다.
- `vm-e`는 profile이 없지만 이는 유효한 동적 데이터 누락 상태다.
- schemaVersion, 후보 ID 유일성, metric 범위를 검사한다.

### 2. Dynamic Profile

normal fixture는 resource마다 현재 관측 하나이므로 평균·최댓값·P95가 모두 같은 값이다. `vm-a`의 GPU 사용률은 세 통계가 모두 0.25다. 최신 timestamp가 snapshot과 같아 freshness 1, sampleCount 150이므로 sample adequacy 1, 여덟 scoring metric이 모두 있어 completeness 1이다.

`vm-e`는 timeline 자체가 없어 DynamicProfile이 없고 candidate confidence는 0이다.

### 3. Candidate Scoring

`vm-b` 예:

- static suitability: 0.945
- availability: 0.462
- performance: 1
- cost efficiency: 0.366667
- reliability: 0.98
- BALANCED final score: 0.7789

`vm-e`는 static과 cost만 계산하고 두 정책 가중치를 재정규화한다. finalScore에는 누락 penalty가 없지만 두 warning, `fallbackUsed=true`, confidence 0이 붙는다.

### 4. Ranking

반올림 전 점수로 `vm-a`, `vm-b`, `vm-e`, `vm-d`, `vm-c` 순서가 된다. 출력용 점수는 최대 6자리로 반올림한다.

### 5. Scaling

current fixture는 `vm-b`를 가리킨다. normal fixture에는 `vm-b`의 현재 관측 한 개뿐이므로 3/5 연속 조건을 만들 수 없다. cooldown은 이미 지났지만 지속 조건이 없어 KEEP이다.

### 6. Output

최종 confidence는 전체 평균이 아니라 추천 1위 `vm-a`의 1이다. `fallbackUsed`도 `vm-a`의 false다. 상세 예상 JSON은 `testdata/golden/normal.json`에 고정돼 있다.

## 오류 흐름

어느 단계든 error가 발생하면 service는 부분 결과를 출력하지 않는다. CLI는 `error: ...`를 stderr에 쓰고 non-zero로 종료한다. panic은 programming invariant 위반 외에는 계약 처리에 사용하지 않는다.

