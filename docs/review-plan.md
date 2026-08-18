# Review Plan

## 2시간 복기

### 0~30분: 실행 흐름

`implementation-walkthrough.md`를 읽고 다음 흐름을 보지 않고 그린다.

```text
CLI → Adapter → Validation → Profiler → Scorer → Ranking → Scaling → Service → Output
```

각 단계의 입력과 출력 타입을 한 문장으로 설명한다.

### 30~70분: 손 계산

`formulas.md`의 `vm-b`를 다시 계산한다.

- Availability
- Performance
- BALANCED final score
- 부분 누락 재정규화
- confidence 0.52

### 70~100분: Scaling

overloaded, underutilized, stale fixture의 timestamp를 종이에 쓰고 3/5 연속성과 cooldown을 판단한다.

### 100~120분: 테스트 실행

`go test ./...`를 실행하고 service/scoring test 이름을 읽는다. `review-questions.md` 1~20번에 답한다.

## 1일 복기

1. 오전: domain, validation, schema를 나란히 비교한다.
2. 오전 후반: profiler의 P95, trend, confidence test를 debugger 또는 임시 log로 추적한다.
3. 오후: scorer에서 normal `vm-b` 입력을 한 줄씩 따라간다.
4. 오후 후반: scaling continuity ratio를 바꾼 branch를 만들고 깨지는 test를 확인한다.
5. 저녁: review question 45개에 구두로 답하고 막힌 항목을 코드에서 다시 찾는다.

직접 변경 과제로 Queue high threshold를 10에서 8로 바꾸고 코드, test, assumptions, formulas가 함께 변경되는지 확인한다.

## 3일 복기

### Day 1: 구조와 계약

Architecture를 직접 다시 그리고 JSON 하나를 처음부터 작성한다. invalid fixture 세 개의 실패 경로를 설명한다.

### Day 2: 알고리즘

새 branch에서 Candidate Scorer를 기존 구현을 보지 않고 다시 작성한 뒤 기존 table/golden test를 통과시킨다.

### Day 3: 운영 정책

새 branch에서 ScalingPolicy를 다시 작성한다. 순간 spike, stale gap, 다른 resource history, cooldown test를 통과시킨다. 마지막에 기존 구현과 trade-off를 비교한다.

## 면접 대비 핵심

- A와 B의 hard/soft constraint 경계
- weighted sum baseline을 선택한 이유와 한계
- 부분 누락 재정규화가 높은 점수를 만들 수 있는 위험
- confidence와 finalScore를 분리한 이유
- P95와 trend 구현 선택
- Scorer와 ScalingPolicy 분리
- 실제 연속 timestamp를 검증한 이유
- Scale-in을 더 보수적으로 만든 이유
- 결정성, raw score 정렬, tolerance
- Python 버그를 characterization하고 Go에서 수정한 과정
- Schema와 의미 검증의 중복 비용 및 외부 framework 도입 시점
- 실제 VM 실험에서 SLA, 비용, 잘못된 scaling 횟수를 어떻게 측정할지

