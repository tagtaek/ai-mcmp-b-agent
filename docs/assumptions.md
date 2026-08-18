# Baseline Assumptions

다음은 기관 합의나 실측 전까지 사용하는 명시적 baseline이다.

1. A가 hard constraint 위반 후보를 제거한다.
2. 워크로드는 INFERENCE 단일 응용이다.
3. `profiles`의 timestamp는 상위 `observedAt`이다.
4. history window는 겹치지 않으며 `sampleCount` 합산이 가능하다.
5. 관측 연속성 허용 범위는 window의 0.8~1.2배다.
6. freshness가 0이 되는 age는 `2 × windowSeconds`다.
7. 충분한 sample 기준은 resource별 유효 관측 합계 100개다.
8. P95는 nearest-rank 방식을 쓴다.
9. Queue trend는 최소제곱 직선의 window당 기울기다.
10. Scale-in에는 GPU 사용률, latency, queue가 모두 필요하다.
11. fallback은 점수 감점을 만들지 않고 confidence와 warning으로만 드러낸다.
12. ranking 1위가 추천 후보이며 별도 selectedResourceId는 두지 않는다.

실제 모니터 수집 주기, 지터, metric 의미가 확정되면 5~7번을 우선 재검증한다. 누락 후보 강제 하향, 추천 replica 수, UPDATE 의미는 팀 합의 전까지 구현하지 않는다.
