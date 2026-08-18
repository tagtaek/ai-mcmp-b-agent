# Architecture

## 목적

A의 hard constraint 필터를 통과한 후보 가운데 현재 운영 조건에 적합한 후보를 고르고, 현재 배포를 유지·확장·축소할지를 독립적으로 결정한다.

## 실행 흐름

```text
cmd/optimizer-agent
  → internal/appcli
    → internal/adapter
      → internal/validation
        → internal/profiling
          → internal/scoring
            → internal/scoring.Rank
              → internal/decision
                → internal/service response
                  → internal/adapter JSON encoding
```

`service.Optimize`가 use case를 조립하지만 각 계산 책임은 별도 패키지에 둔다. Cloud SDK나 HTTP framework가 domain과 알고리즘에 들어오지 않으므로 이후 service adapter를 추가해도 점수화 테스트는 바뀌지 않는다.

## 패키지 책임

- `domain`: JSON 계약, 결과 모델, 오류 모델
- `adapter`: strict decode와 pretty JSON encode
- `validation`: schemaVersion, 필수값, 범위, 중복, 시간 의미 검증
- `policy`: 가중치와 scaling/profiling baseline 설정
- `profiling`: resource별 이력, 통계, trend, freshness, confidence
- `scoring`: 후보 하위 점수, fallback, 최종 점수
- `decision`: 현재 배포에 대한 scaling 상태 판단
- `service`: 검증부터 결과 조립까지 use case orchestration
- `appcli`: 파일·flag·exit code 경계

## Scorer와 ScalingPolicy 경계

Scorer는 “어느 후보가 더 적합한가”에 답하고 모든 실행 가능 후보를 비교한다. ScalingPolicy는 “이미 배포된 resource의 replica 용량을 바꿀 근거가 지속됐는가”에 답한다. 둘을 합치면 비배포 후보의 높은 부하가 현재 배포의 scale-out을 유발하거나, ranking 가중치 변경이 운영 안전장치를 뜻하지 않게 바꿀 수 있다.

## 상태와 부작용

핵심 서비스는 전달된 값만 사용하는 결정적 함수다. 파일 I/O는 CLI adapter에 한정되고 네트워크와 실제 VM 제어는 없다.

