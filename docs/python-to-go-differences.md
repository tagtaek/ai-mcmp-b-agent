# Python to Go Differences

## 유지한 동작

- INFERENCE 전용 MVP
- BALANCED/PERFORMANCE/COST 가중치
- static suitability, availability, performance, cost, reliability baseline
- latency SLA 위반 추가 penalty
- 계산 가능한 하위 점수 가중치 재정규화
- 점수 내림차순, resourceId 동점 해소
- missing/stale profile warning
- 현재 배포 없음 DEPLOY
- 3구간 SCALE_OUT, 5구간 SCALE_IN, 600초 cooldown
- 후보 없음 NO_FEASIBLE_CANDIDATE
- 실제 cloud action 없음

normal 단일 관측 fixture에서는 기존 Python 점수와 Go 점수가 같다. 예를 들어 BALANCED의 `vm-a=0.7895`, `vm-b=0.7789`, `vm-c=0.629571`이다.

## Python에서 발견한 버그와 Go 수정

### 정확한 부동소수점 비교

Python 테스트는 가중치 합을 `== 1.0`으로 검사하여 PERFORMANCE의 `1.0000000000000002`에서 실패했다. Go는 `1e-9` tolerance를 코드와 테스트에 함께 사용한다.

### Schema 미적용

Python service는 `schemaVersion=9.9`도 처리하고 빠진 metric은 KeyError를 만들었다. Go는 strict decoder와 명시적 validator를 거친다.

### 부분 누락 미지원

Python은 profile 전체가 있거나 없는 두 상태만 처리한다. Go는 metric을 optional 값으로 모델링하고 subscore 내부와 candidate final score 두 단계에서 재정규화한다.

### 잘못된 scaling resource

Python은 history의 resourceId를 확인하지 않아 다른 VM의 과부하로 현재 VM을 SCALE_OUT할 수 있었다. Go는 deployedResourceId timeline만 선택한다.

### stale를 제거한 뒤 잘못 이어 붙임

Python은 stale를 제거한 마지막 세 값을 그대로 연속으로 간주했다. Go는 실제 timestamp 간격을 검사하므로 stale/누락 window가 gap을 만들면 suffix가 끊긴다.

### 시간 검증 누락

Python은 history 정렬, timestamp 중복, 미래 관측과 미래 lastScaledAt을 거부하지 않았다. Go는 scoring/scaling 전에 이를 검증한다.

### 최종 confidence 평균

Python은 모든 후보 confidence 평균을 사용했다. Go는 추천 후보 `ranking[0]`의 completeness, freshness, sample adequacy 기반 confidence를 사용한다.

## 계약 변경

- CurrentDeployment에 `schemaVersion` 추가
- history 각 항목에 `observedAt` 필수
- current profiles의 timestamp는 snapshot observedAt으로 정의
- 동적 metric은 부분 누락을 위해 선택적
- output에 `fallbackUsed` 추가
- ranking에 상세 `dynamicProfile` 추가
- recommendedShape와 subScores schema 구체화
- unknown field 거부 정책 명문화

## 결과가 달라지는 fixture

### `monitoring_partial.json`

Python은 일부 metric이 있는 profile에서 KeyError가 발생한다. Go는 `vm-e`의 GPU/latency만으로 availability와 performance를 계산하며 score 0.782222, confidence 0.52, fallback warning을 반환한다.

### `monitoring_overloaded.json`

Go profiler가 세 구간을 집계하므로 후보 score는 단일 최신값 Python 방식과 달라질 수 있다. scaling은 세 timestamp가 연속일 때만 SCALE_OUT이다.

### `monitoring_underutilized.json`

Go는 다섯 실제 timestamp를 검사하고 집계 통계를 scoring에도 사용한다. Python test는 메모리에서 만든 순서만 확인했다.

### `monitoring_stale.json`

Python은 stale 사이의 non-stale 값을 이어 붙일 위험이 있다. Go는 간격이 두 window가 되어 연속성이 끊기고 KEEP한다.

## 그대로 두지 않은 우연한 동작

KeyError, 입력 version 무시, 다른 resource history 사용, 부동소수점 exact test는 호환 대상이 아니다. 유지 대상은 문서화된 정책과 정상 입력의 계산 의미다.

