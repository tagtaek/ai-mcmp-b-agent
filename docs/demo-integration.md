# Demo Integration Contract v0.1

이 문서는 1차 시연에서 AI-MCMP A의 `/select` 결과를 B의 기존 Optimization Service에 연결하기 위한 고정 계약이다. 장기 production 계약이 아니며 B의 canonical JSON schema를 대체하지 않는다.

## 기준 A 구현

- 저장소: `https://github.com/iIIusi0n/AI-MCMP.git`
- 브랜치: `main`
- 커밋: `ec71f61`
- 검토한 로컬 snapshot: `/home/icns/taek/AI-MCMP-main`
- 로컬 snapshot에는 `.git`이 없으며 A 소스와 데이터는 수정하지 않는다.

A의 SelectionReport에는 원래 workload와 requirements가 포함되지 않는다. 따라서 Adapter는 다음 두 문서를 함께 입력받는다.

1. A에 보낸 원본 ApplicationProfile 요청
2. 같은 요청에서 받은 A `/select` 응답

두 문서의 `profile_id`가 다르면 계약 오류다.

## 시연 흐름

```text
ApplicationProfile
→ A POST /select
→ A hard-constraint filtering
→ A external DTO decode
→ Demo A Contract Adapter
→ B FeasibleCandidateSet + empty MonitoringSnapshot
→ existing Optimization Service
→ static fallback ranking
→ DEPLOY or NO_FEASIBLE_CANDIDATE
```

A DTO는 `internal/acontract`, 변환 정책은 `internal/demoadapter`, 실행 orchestration은 `internal/democli`에 있다. B Domain Model, Candidate Scorer, Ranking, ScalingPolicy는 변경하지 않는다.

## A → B 필드 매핑

| A 요청/응답 | B Domain | 변환 |
|---|---|---|
| response `profile_id` | `requestId` | 그대로 사용 |
| request `workload.task_type=LLM_INFERENCE` | `workloadType` | `INFERENCE`로 변환 |
| A에 없는 objective | `objective` | `BALANCED` 고정 |
| request `compute.cpu_cores_min` | `minCpuCores` | 그대로 사용 |
| request `compute.memory_mib_min` | `minMemoryGb` | MiB ÷ 1024 |
| request `accelerator.count_min` | `gpuCount` | model footprint의 필요 GPU 수와 큰 값 사용 |
| request `accelerator.memory_mib_min_per_device` | `minGpuMemoryGb` | MiB ÷ 1024, 한 장당 값; footprint 필요량과 큰 값 사용 |
| request SLO | `maxLatencyMs`, `minThroughputRps` | 값이 있을 때만 전달 |
| response `validation.cost_cap_in_catalog_currency` | `maxHourlyCost` | A가 catalog 통화로 변환한 값 사용 |
| response `candidate.spec.spec_id` | `resourceId` | 그대로 사용 |
| response `spec.vcpu` | `resource.cpuCores` | 그대로 사용 |
| response `spec.memory_gib` | `resource.memoryTotalGb` | 그대로 사용 |
| response `spec.accelerator_model` | `resource.gpuModel` | 그대로 사용; CPU-only 후보는 `NONE` |
| response `spec.accelerator_count` | `resource.gpuCount` | 그대로 사용 |
| response `spec.accelerator_memory_gb` | `resource.gpuMemoryTotalGb` | 전체 GPU 메모리로 사용 |
| response `spec.cost_per_hour` | `resource.hourlyCost` | VM 한 대의 catalog 통화 시간당 가격 |
| response `excluded[].spec_id/reasons` | `excludedResources` | ID와 이유 전달 |

## 정적 특징값

모든 정규화 결과는 `[0,1]`로 clamp한다.

```text
cpuHeadroom = clamp((totalCPU - requiredCPU) / totalCPU)
memoryHeadroom = clamp((totalMemory - requiredMemory) / totalMemory)
gpuCompatibility = 1.0
overProvisioning = 0.5
```

`gpuCompatibility=1.0`은 A hard constraint를 통과한 후보라는 Demo 전제다.

Go와 Python scorer에서 overProvisioning은 값이 클수록 불리하다.

```text
staticSuitability = clamp(
    0.50 × gpuCompatibility
  + 0.40 × mean(cpuHeadroom, memoryHeadroom)
  + 0.10 × (1 - overProvisioning)
)
```

A에는 합의된 overProvisioning 의미가 없으므로 `DemoDefaultOverProvisioning=0.5`를 모든 후보에 동일하게 적용한다. 정규화 구간 중간값이어서 해당 10% 항의 절반을 부여하며, 후보별 근거 없는 차이를 만들지 않는다. 실제 과다할당 측정값이 아니고 production 전에 재정의해야 한다.

## 기본값과 warning

Adapter warning은 결정 JSON과 섞지 않고 demo CLI의 stderr에 안정된 코드로 출력한다.
후보별 정적 점수와 관련된 warning은 후보가 있을 때만 출력한다.

| Warning | 의미 |
|---|---|
| `DEMO_OBJECTIVE_DEFAULTED_BALANCED` | A에 objective가 없어 BALANCED 사용 |
| `DEMO_OVER_PROVISIONING_DEFAULTED` | 실제 측정 없이 0.5 사용 |
| `A_DATASHEET_MONITORING_IGNORED` | A의 사용률 0 telemetry를 폐기 |
| `DEMO_EMPTY_MONITORING_STATIC_FALLBACK` | `profiles: []`로 정적 fallback 수행 |
| `DEMO_MAX_LATENCY_OMITTED` | latency SLO 누락을 nil로 보존 |
| `DEMO_MIN_THROUGHPUT_OMITTED` | throughput SLO 누락을 nil로 보존 |
| `DEMO_MAX_HOURLY_COST_OMITTED` | 비용 상한 누락을 nil로 보존 |
| `DEMO_NO_GPU_MODEL_DEFAULTED_NONE` | CPU-only 후보에 B 계약용 `NONE` 사용 |

SLA나 비용 상한이 누락되면 0을 만들지 않는다. Domain pointer를 nil로 유지하고 warning을 남긴다. 후보가 있는데 기존 B 점수화에 필요한 service objective가 빠졌다면 canonical B validation이 명시적 오류로 중단한다.

## A validation 및 오류

- `validation.valid=false`: `ErrAValidationFailed`를 반환하고 Optimization Service를 호출하지 않는다.
- malformed JSON, 알 수 없는 top-level DTO field, 대소문자 불일치: 명시적 decode 오류다.
- 후보 `spec_id` 누락 또는 중복: 명시적 Adapter 오류다.
- A가 통과시킨 후보가 요청 hard constraint보다 작으면 계약 모순으로 거부한다.
- Adapter는 panic으로 계약 오류를 처리하지 않는다.
- `candidates=[]`: 기존 Optimization Service가 `NO_FEASIBLE_CANDIDATE`를 반환한다.

## Monitoring과 scaling 한계

A의 datasheet collector는 CPU/GPU 사용률과 사용 메모리를 0으로 만든다. 이것은 live observation이 아니므로 Adapter는 A candidate의 `monitoring`을 읽어 B metric으로 변환하지 않는다.

Demo Adapter가 만드는 MonitoringSnapshot은 다음과 같다.

```json
{
  "schemaVersion": "1.0",
  "observedAt": "CLI에서 명시한 RFC3339 값",
  "windowSeconds": 300,
  "profiles": []
}
```

후보 ranking에는 `MISSING_DYNAMIC_PROFILE`, `STATIC_FALLBACK_USED`, `confidence: 0`, `fallbackUsed: true`가 표시된다. 현재 배포를 demo command에 전달하지 않으므로 후보가 있으면 `DEPLOY`다. 실측 또는 명시적 mock history가 없는 demo flow에서 `SCALE_OUT`이나 `SCALE_IN`을 출력하지 않는다. 기존 fixture를 이용한 scaling은 별도 정책 테스트일 뿐 live 기능 시연이 아니다.

## 실행

Go 1.26.5를 현재 shell에 적용한다.

```bash
export PATH="/home/icns/taek/tools/go1.26.5/bin:$PATH"
export GOTOOLCHAIN=local
cd /home/icns/taek/ai-mcmp-b-agent
```

실제 A fixture만으로 Adapter와 B를 재현하려면:

```bash
go run ./cmd/demo-integration \
  --a-profile fixtures/demo/a-profile-candidates.json \
  --a-response fixtures/demo/a-response-candidates.json \
  --observed-at 2026-08-14T01:00:00Z
```

A 서버 시작부터 호출과 B 최종 JSON까지 한 번에 실행하려면:

```bash
./scripts/run-demo.sh
```

이미 `A_BASE_URL`의 A 서버가 healthy이면 그대로 사용하고 종료하지 않는다. 서버가 없으면 script가 `A_SOURCE_DIR`에서 임시 A 프로세스를 시작하며, 종료 시 자신이 시작한 PID만 정리한다. A 응답은 임시 디렉터리에 두므로 기존 파일을 덮어쓰지 않는다.

설정 가능한 환경변수:

- `A_SOURCE_DIR` 기본 `/home/icns/taek/AI-MCMP-main`
- `A_DEMO_PORT` 기본 `18080`
- `A_BASE_URL` 기본 `http://127.0.0.1:${A_DEMO_PORT}`
- `DEMO_OBSERVED_AT` 기본 `2026-08-14T01:00:00Z`

동일한 두 JSON과 `observedAt`은 동일한 Adapter·OptimizationDecision 출력을 만든다.

## 실제 fixture

`fixtures/demo`에는 pinned A snapshot을 직접 실행해 확보한 자료가 있다.

- 대표 ApplicationProfile과 후보 1개 `/select` 응답
- CPU 요구량을 높인 후보 없음 요청과 응답
- replicas 범위를 뒤집은 `validation.valid=false` 요청과 응답
- malformed A 응답

인증정보, token, secret은 포함하지 않는다.

## 시연에서 보여주는 기능

- ApplicationProfile 기반 A hard constraint filtering
- 명시적 A→B 계약 변환
- 정적 fallback 점수와 결정적 ranking
- 추천 VM과 DEPLOY
- 후보가 없을 때 NO_FEASIBLE_CANDIDATE
- missing telemetry warning과 낮은 confidence

## 시연에서 주장하지 않는 기능

- 실시간 부하 기반 최적화 완료
- 실제 GPU metric 기반 scaling 완료
- 실제 SLA 성능 측정 기반 추천
- AWS/Azure/GCP production 운영 최적화 완료

## Production 전 재합의 항목

1. versioned A→B canonical schema와 호환성 정책
2. objective 소유자와 전달 방식
3. CPU, memory, GPU headroom 및 overProvisioning의 측정 의미
4. 다중 GPU에서 장치당/전체 GPU 메모리 명명
5. SLA와 비용 상한의 optional semantics
6. report-level observation timestamp와 clock ownership
7. live metric source, window, sample count, stale 판정, history 전달
8. currency와 가격 단위 및 갱신 시점
9. validation 실패의 HTTP status와 오류 envelope
10. A/B schema drift와 unknown-field 정책
