# AI-MCMP Optimizer Agent

AI-MCMP 과제의 경희대학교 B 파트인 **동적 최적화 에이전트**의 규칙 기반 MVP다.

```text
FeasibleCandidateSet + MonitoringSnapshot + CurrentDeployment(optional)
→ 후보 점수·순위 + DEPLOY/KEEP/SCALE_OUT/SCALE_IN
```

## MVP 범위

- 추론 워크로드와 단일 응용
- A가 Hard constraint 필터링을 완료한 VM 후보
- 정적 적합도, 동적 가용성, SLA 성능, 비용, 안정성 점수
- `BALANCED`, `PERFORMANCE`, `COST` 정책
- 동적 데이터 누락 시 정적·비용 기반 fallback
- 연속 관측 기반 Scale-out/in 및 10분 cooldown
- 실제 클라우드 제어 없이 JSON 입출력만 제공

## 구성

```text
schemas/      A-B 입출력 JSON Schema
fixtures/     VM 5개와 모니터링 Mock 데이터
src/          점수화, 정책, 스케일링, 서비스, CLI
tests/        결정적 동작과 안전장치 테스트
```

## 실행

Python 3.11 이상과 `uv` 사용을 권장한다.

```bash
uv sync
uv run optimizer-agent \
  --candidates fixtures/candidates.json \
  --monitoring fixtures/monitoring_normal.json
```

현재 배포 상태를 함께 제공할 수 있다.

```bash
uv run optimizer-agent \
  --candidates fixtures/candidates.json \
  --monitoring fixtures/monitoring_normal.json \
  --current fixtures/current_deployment.json \
  --output decision.json
```

## 테스트

```bash
uv run pytest
```

## 점수화

모든 하위 점수는 0~1 범위다. 정책별 가중치 합은 1이며 시작 시 검증한다.

| 하위 점수 | BALANCED | PERFORMANCE | COST |
|---|---:|---:|---:|
| 정적 적합도 | 0.30 | 0.20 | 0.20 |
| 동적 가용성 | 0.20 | 0.25 | 0.15 |
| SLA 성능 | 0.25 | 0.40 | 0.15 |
| 비용 효율 | 0.15 | 0.05 | 0.40 |
| 안정성 | 0.10 | 0.10 | 0.10 |

동적 프로파일이 없거나 `stale=true`이면 동적 항목을 제외하고 남은 가중치를 재정규화한다. 이때 confidence를 낮추고 `MISSING_DYNAMIC_PROFILE`, `STATIC_FALLBACK_USED` 경고를 출력한다.

## 스케일링 규칙

- Scale-out: 최근 3개 유효 구간 모두에서 GPU 85% 이상, GPU 메모리 90% 이상, SLA 지연 초과 또는 Queue 10 초과 중 하나
- Scale-in: 최근 5개 유효 구간 모두에서 GPU 30% 이하, SLA 이내, Queue 1 이하
- Cooldown: 직전 스케일링 후 10분 동안 `KEEP`
- 현재 배포가 없으면 `DEPLOY`

## 팀 합의가 필요한 사항

- A가 계산하는 `cpuHeadroom`, `memoryHeadroom`, `overProvisioning`의 정확한 정의
- 모니터링 데이터의 실제 공급자, 보존 기간과 stale 판정 기준
- Queue 상·하한 및 scaling 연속 구간 수
- B가 특정 VM 순위를 공식 출력할지 중립적 형상만 출력할지
- Replica 권장 수의 책임 경계
- `UPDATE` 의미와 실행 주체
- 실제 서비스 형태와 API 프레임워크

이 값들은 현재 MVP의 명시적인 baseline이며 실제 측정 결과와 기관 합의 후 버전업한다.

