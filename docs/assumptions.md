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

## Demo Integration Contract v0.1 assumptions

1. 기준 A 구현은 `iIIusi0n/AI-MCMP`의 `main@ec71f61`이다.
2. A SelectionReport에 원래 requirements가 없으므로 원본 ApplicationProfile과 응답을 함께 변환한다.
3. A hard constraint를 통과한 후보의 `gpuCompatibility`는 Demo에서 `1.0`이다.
4. `minGpuMemoryGb`는 GPU 한 장당 최소 메모리이고 candidate resource의 `gpuMemoryTotalGb`는 전체 메모리다.
5. `DemoDefaultOverProvisioning=0.5`는 실제 과다할당 관측치가 아니라 정규화 범위의 중간 fallback이다. 모든 후보에 동일해 이 값만으로 후보별 순위를 만들지 않는다.
6. A datasheet collector의 사용률 0은 live metric이 아니며 B MonitoringSnapshot에 전달하지 않는다.
7. 실측 snapshot이 없으면 `profiles=[]`, static fallback, confidence 0을 사용한다.
8. demo command는 current deployment를 받지 않으며 후보가 있으면 `DEPLOY`, 없으면 `NO_FEASIBLE_CANDIDATE`만 보여준다.
9. SLA와 비용 상한 누락은 0으로 대체하지 않고 nil과 warning으로 보존한다. 기존 B가 점수화할 수 없는 입력은 오류로 중단한다.
10. `observedAt`은 wall clock에서 암묵적으로 만들지 않고 demo 입력으로 명시해 결정성을 보장한다.

선택 이유와 production 재합의 항목은 `docs/demo-integration.md`에 기록한다.
