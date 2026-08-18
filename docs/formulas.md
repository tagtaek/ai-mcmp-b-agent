# Formulas

모든 점수는 내부에서 반올림하지 않고 계산한 뒤 출력에서 최대 소수점 6자리로 반올림한다. `clamp(x)=max(0,min(1,x))`다.

## Static Suitability

```text
headroom = mean(clamp(cpuHeadroom), clamp(memoryHeadroom))

staticSuitability = clamp(
    0.50 × gpuCompatibility
  + 0.40 × headroom
  + 0.10 × (1 - overProvisioning)
)
```

## Availability

```text
cpuAvailability       = 1 - cpuUtilizationMean
memoryAvailability    = 1 - memoryUtilizationMean
gpuAvailability       = 1 - gpuUtilizationMean
gpuMemoryAvailability = 1 - gpuMemoryUtilizationMean

availability =
    0.15 × cpuAvailability
  + 0.20 × memoryAvailability
  + 0.30 × gpuAvailability
  + 0.35 × gpuMemoryAvailability
```

누락 metric의 항은 제거하고 남은 가중치 합으로 나눈다.

## Performance

```text
latencyScore    = clamp(maxLatencyMs / observedLatencyP95Ms)
throughputScore = clamp(throughputMean / minThroughputRps)

performance = 0.60 × latencyScore + 0.40 × throughputScore
```

latency가 SLA를 위반하면:

```text
penalty = max(0.40, maxLatencyMs / observedLatencyP95Ms)
performance = clamp(performance × penalty)
```

latency 또는 throughput 하나가 누락되면 있는 항만 가중치 1로 재정규화한다.

## Cost Efficiency

```text
costEfficiency = clamp(1 - hourlyCost / maxHourlyCost)
```

계약상 maxHourlyCost는 0보다 크다.

## Reliability

```text
reliability =
    0.60 × deploymentSuccessRateMean
  + 0.40 × (1 - failureRateMean)
```

한 항이 누락되면 다른 항만 사용한다.

## 정책 가중치

| Sub-score | BALANCED | PERFORMANCE | COST |
|---|---:|---:|---:|
| Static | 0.30 | 0.20 | 0.20 |
| Availability | 0.20 | 0.25 | 0.15 |
| Performance | 0.25 | 0.40 | 0.15 |
| Cost | 0.15 | 0.05 | 0.40 |
| Reliability | 0.10 | 0.10 | 0.10 |

가중치 합은 `abs(sum-1) <= 1e-9`로 검증한다.

## 부분 누락 finalScore

계산 가능한 하위 점수 집합을 `A`라 하면:

```text
effectiveWeight = Σ weight[i], i ∈ A
finalScore = Σ(weight[i] × score[i]) / effectiveWeight, i ∈ A
```

fallback 경고나 confidence는 이 식에 hidden penalty를 추가하지 않는다.

## Dynamic Profile

```text
mean = Σx / N
max = 정렬된 값의 마지막 값
p95 index = ceil(0.95 × N) - 1
```

Queue trend는 `x=관측 시각/windowSeconds`, `y=queueLength`에 대한 최소제곱 기울기다.

```text
slope = Σ((x-x̄)(y-ȳ)) / Σ((x-x̄)²)
```

포화 비율:

```text
saturationRatio = 포화 조건을 만족한 평가 가능 구간 수 / 평가 가능 구간 수
```

포화 조건은 GPU 0.85 이상, GPU memory 0.90 이상, latency SLA 초과, queue high threshold 초과 중 하나다.

## Confidence

```text
dataCompleteness = 제공된 scoring metric 수 / (유효 관측 수 × 8)
freshness = clamp(1 - latestAge / (2 × windowSeconds))
sampleAdequacy = clamp(totalSampleCount / 100)

confidence =
    0.40 × dataCompleteness
  + 0.30 × freshness
  + 0.30 × sampleAdequacy
```

scoring metric이 하나도 없으면 confidence는 0이다. 최종 decision confidence는 추천 1위 candidate confidence다.

## Scaling

Scale-out 구간 조건:

```text
gpuUtilization >= 0.85
OR gpuMemoryUtilization >= 0.90
OR latencyP95Ms > maxLatencyMs
OR queueLength > 10
```

최근 실제 연속 3구간 모두 만족해야 SCALE_OUT이다.

Scale-in 구간 조건:

```text
gpuUtilization <= 0.30
AND latencyP95Ms <= maxLatencyMs
AND queueLength <= 1
```

세 metric이 모두 존재하고 최근 실제 연속 5구간 모두 만족해야 SCALE_IN이다. scaling 이후 600초 동안은 KEEP이다.

연속 구간 gap:

```text
0.8 × windowSeconds <= adjacentGap <= 1.2 × windowSeconds
```

## 숫자를 대입한 예: normal `vm-b`

정적 점수:

```text
headroom = (0.9 + 0.9) / 2 = 0.9
static = 0.5×1 + 0.4×0.9 + 0.1×(1-0.15) = 0.945
```

Availability:

```text
= 0.15×(1-0.42) + 0.20×(1-0.50)
  + 0.30×(1-0.55) + 0.35×(1-0.60)
= 0.087 + 0.100 + 0.135 + 0.140
= 0.462
```

Performance는 latency 360/목표 500, throughput 14/목표 10이 모두 목표를 충족하므로 1이다.

```text
cost = 1 - 1.9/3 = 0.366666...
reliability = 0.6×0.98 + 0.4×(1-0.02) = 0.98

BALANCED final
= 0.30×0.945 + 0.20×0.462 + 0.25×1
  + 0.15×0.366666... + 0.10×0.98
= 0.7789
```

부분 누락 `vm-e`는 GPU와 latency 두 scoring metric만 있어 completeness `2/8=0.25`, freshness 1, sample adequacy `40/100=0.4`다.

```text
confidence = 0.4×0.25 + 0.3×1 + 0.3×0.4 = 0.52
```
