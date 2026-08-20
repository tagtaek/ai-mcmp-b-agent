# AI-MCMP B Dynamic Optimizer Agent

AI-MCMP에서 A가 생성한 실행 가능 후보를 동적 상태, SLA, 비용, 운영 이력으로 점수화하고 `DEPLOY`, `KEEP`, `SCALE_OUT`, `SCALE_IN`을 결정하는 Go MVP다. 실제 VM을 생성하거나 삭제하지 않으며 JSON 입력과 JSON 출력만 제공한다.

```text
CLI
→ strict JSON adapter
→ semantic validation
→ dynamic profiler
→ candidate scorer
→ deterministic ranking
→ scaling policy
→ optimization service
→ JSON output
```

## 범위

포함:

- INFERENCE 단일 워크로드
- Domain Model과 엄격한 JSON 입출력
- JSON Schema 1.0과 Go 의미 검증
- BALANCED, PERFORMANCE, COST 정책
- Dynamic Profile 평균·최댓값·nearest-rank P95·Queue trend·포화 비율
- 부분 누락 가중치 재정규화와 명시적 fallback
- 추천 후보 기준 confidence
- 연속 관측, hysteresis, cooldown 기반 scaling
- table-driven unit test와 CLI golden test

제외:

- UPDATE
- REST API
- 실제 VM 생성·삭제와 외부 API
- 학습 워크로드 정책
- ML 예측과 Feedback Updater

## 개발 환경

- Go `1.26.5`
- 로컬 설치: `/home/icns/taek/tools/go1.26.5`
- `go.mod` 및 CI도 `1.26.5`로 고정
- 외부 Go dependency 없음

현재 셸에서 사용하려면 다음처럼 적용한다.

```bash
export PATH="/home/icns/taek/tools/go1.26.5/bin:$PATH"
export GOTOOLCHAIN=local
go version
```

`GOROOT`는 설정하지 않는다. 실행 중인 Go가 설치 위치를 자동으로 인식한다.

## 실행

현재 배포가 없으면 `DEPLOY`를 반환한다.

```bash
go run ./cmd/optimizer-agent \
  --candidates fixtures/candidates.json \
  --monitoring fixtures/monitoring_normal.json
```

현재 배포를 포함하면 scaling 판단까지 수행한다.

```bash
go run ./cmd/optimizer-agent \
  --candidates fixtures/candidates.json \
  --monitoring fixtures/monitoring_overloaded.json \
  --current fixtures/current_deployment.json
```

`--output decision.json`을 지정하면 stdout 대신 파일로 기록한다. 실패하면 설명 가능한 오류를 stderr로 출력하고 non-zero code를 반환한다.

## A→B Demo Integration v0.1

A `main@ec71f61`의 ApplicationProfile과 `/select` 응답을 기존 B Optimization Service에 연결하는 시연 전용 Adapter가 있다. A datasheet의 가짜 사용률 0은 버리고 `profiles: []`로 정적 fallback을 수행한다.

고정 fixture 실행:

```bash
go run ./cmd/demo-integration \
  --a-profile fixtures/demo/a-profile-candidates.json \
  --a-response fixtures/demo/a-response-candidates.json \
  --observed-at 2026-08-14T01:00:00Z
```

실제 A 서버 시작과 호출까지 포함한 재현:

```bash
./scripts/run-demo.sh
```

출력 ranking에는 `MISSING_DYNAMIC_PROFILE`, `STATIC_FALLBACK_USED`, `confidence: 0`이 명시된다. 세부 매핑, warning, 한계, production 재합의 항목은 [Demo Integration Contract v0.1](docs/demo-integration.md)에 있다.

## JSON 정책

- `schemaVersion`은 `1.0`만 허용한다.
- 알 수 없는 필드는 중첩 객체를 포함해 거부한다.
- JSON 문서 뒤의 두 번째 값도 거부한다.
- 필수 핵심값의 누락과 `null`은 거부한다.
- 선택적 필드와 동적 metric의 누락 또는 `null`은 “값 없음”으로 처리한다.
- 후보 `resourceId`, 현재 profile `resourceId`, history의 `(resourceId, observedAt)` 중복을 거부한다.
- history와 `lastScaledAt`은 snapshot보다 미래일 수 없다.
- 숫자의 범위와 지원 workload/objective를 의미 검증한다.

Schema 파일은 문서 전용으로 방치하지 않는다. 테스트가 schema의 필수 필드·상수·enum과 Go 검증 상수를 비교하고, 정상·거부 fixture를 Go decoder와 validator에 통과시킨다. 외부 JSON Schema framework는 사용하지 않는다.

## Dynamic Profile

resource별 current profile과 history를 결합하고 timestamp 오름차순으로 정렬한다. current profile의 timestamp는 `MonitoringSnapshot.observedAt`이며 history는 각 항목의 `observedAt`을 사용한다.

- `stale=true`는 집계에서 제외
- metric이 하나도 없는 관측은 unusable로 제외
- 각 metric의 평균, 최댓값, nearest-rank P95
- Queue trend는 시간에 대한 최소제곱 선형 기울기이며 단위는 “window당 queue 변화량”
- 포화 비율은 평가 가능한 구간 중 scale-out 조건 하나 이상을 만족한 구간 비율
- freshness 유효 범위는 기본 `2 × windowSeconds`
- sample adequacy 기준은 유효 관측 표본 합계 100개

후보 confidence baseline:

```text
0.40 × dataCompleteness
+ 0.30 × freshness
+ 0.30 × sampleAdequacy
```

최종 decision confidence는 전체 후보 평균이 아니라 `ranking[0].confidence`다.

## 부분 누락과 fallback

Availability, Performance, Reliability 각각에서 제공된 metric만 사용하고 해당 내부 가중치를 다시 합계 1로 정규화한다. 이후 계산 가능한 하위 점수만으로 정책 가중치도 다시 정규화한다.

부분 누락 또는 전체 누락이면 다음을 출력한다.

- `fallbackUsed: true`
- `MISSING_DYNAMIC_PROFILE`
- `STATIC_FALLBACK_USED`
- 낮아진 candidate confidence

누락 자체를 finalScore에서 감점하는 hidden penalty는 없다. 누락 후보를 정상 후보보다 강제로 내리는 정책은 향후 `NO_PENALTY`/`DEMOTE_FALLBACK` 같은 명시적 정책 옵션으로만 추가하며, 현재는 팀 합의사항이다.

## Scaling baseline

- 현재 `deployedResourceId`의 관측만 사용
- stale 제외, timestamp 정렬, 중복·미래 시각 거부
- 최근 관측으로 끝나는 실제 연속 suffix만 사용
- 연속 간격 기본값: `0.8 × windowSeconds` 이상 `1.2 × windowSeconds` 이하
- SCALE_OUT: 연속 3구간 모두 과부하
- SCALE_IN: 연속 5구간 모두 저부하
- cooldown: 600초
- 한 번의 spike, 끊긴 이력, 오래된 최신 관측은 KEEP
- Scale-in 필수 안전 지표가 누락되면 KEEP

연속 허용 비율은 코드의 `policy.Config`에 있으며 실제 수집기의 지터를 측정한 뒤 조정한다.

## 결정성과 숫자

- 계산은 반올림하지 않은 `float64`로 수행
- 가중치 합 tolerance는 `1e-9`
- 정렬도 반올림 전 점수 사용
- 완전 동점은 `resourceId` 오름차순
- JSON의 점수·confidence·집계 통계는 최대 소수점 6자리로 반올림
- JSON 숫자는 의미 없는 뒤쪽 0을 보존하지 않는다. 예: `1.000000`은 `1`
- 네 대표 CLI 출력은 `testdata/golden`에 고정

## 검증

```bash
gofmt -w ./cmd ./internal
go vet ./...
go test ./...
```

대표 fixture:

- `monitoring_normal.json`: KEEP
- `monitoring_overloaded.json`: SCALE_OUT
- `monitoring_underutilized.json`: SCALE_IN
- `monitoring_partial.json`: fallback 명시
- `monitoring_stale.json`: stale로 연속성이 끊겨 KEEP

## 복기 자료

권장 순서는 다음과 같다.

1. `docs/implementation-walkthrough.md`
2. `docs/architecture.md`
3. `docs/contracts.md`
4. `docs/formulas.md`
5. `docs/decision-log.md`
6. `docs/python-to-go-differences.md`
7. `docs/review-questions.md`
8. `docs/review-plan.md`
9. 핵심 코드와 테스트

`reference-python`은 원본 MVP의 읽기 전용 참고 스냅샷이다. 루트 `schemas`, `fixtures`, Go 코드가 현재의 canonical 구현이다.
