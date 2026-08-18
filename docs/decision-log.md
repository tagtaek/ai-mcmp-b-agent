# Decision Log

## D1. Go toolchain pinning

- 문제: 서버 기본 Go 1.18.1은 프로젝트 요구 버전이 아니다.
- 선택: 공식 Go 1.26.5를 사용자 경로에 checksum 검증 후 설치하고 `GOTOOLCHAIN=local`을 사용한다.
- 대안: 시스템 Go 교체, package manager, 자동 toolchain 다운로드.
- 이유: sudo 없이 재현 가능하고 시스템 프로젝트에 영향을 주지 않는다.
- 단점/변경: 보안 patch가 나오면 설치 경로와 CI pin을 함께 갱신해야 한다.

## D2. 표준 라이브러리 중심

- 문제: JSON Schema framework와 CLI framework를 추가할지 결정해야 했다.
- 선택: `encoding/json`, `flag`와 직접 의미 검증을 사용한다.
- 대안: 외부 Schema validator, Cobra/Viper.
- 이유: MVP 계약이 작고 dependency·공급망·학습 부담을 줄일 수 있다.
- 단점/변경: schema 기능이 복잡해지면 수동 정합성 테스트 비용이 커져 framework 도입을 재검토해야 한다.

## D3. Unknown field 거부

- 문제: 공급자가 오타 또는 새 필드를 보내면 무시할지 결정해야 했다.
- 선택: 모든 중첩 struct에 `DisallowUnknownFields`를 적용한다.
- 대안: 알 수 없는 필드를 무시하여 forward compatibility 확보.
- 이유: 초기 기관 계약에서 silent schema drift를 빨리 발견하는 편이 안전하다.
- 단점/변경: 독립적인 공급자 버전업에는 취약하므로 향후 version negotiation이 필요하다.

## D4. 동적 metric을 optional pointer로 표현

- 문제: 측정값 0과 누락을 구분해야 한다.
- 선택: metric을 pointer로 두고 nil을 측정 없음으로 사용한다.
- 대안: sentinel -1, 별도 missing field 목록, map 기반 모델.
- 이유: 타입 안정성을 유지하며 정상적인 0을 잃지 않는다.
- 단점/변경: dereference와 validator 코드가 늘어난다. 계약이 커지면 generic optional type을 고려한다.

## D5. Profile 집계값으로 scoring

- 문제: 최신값만 쓸지 history 통계를 쓸지 결정해야 했다.
- 선택: availability/reliability는 mean, latency는 P95, throughput은 mean을 쓴다.
- 대안: 최신값만 사용, exponential moving average, ML 예측.
- 이유: 순간 노이즈를 줄이면서 수식이 설명 가능하다.
- 단점/변경: workload phase change 반영이 느릴 수 있다. 이후 recency weighting을 실험할 수 있다.

## D6. Nearest-rank P95

- 문제: 소표본 P95 보간 방법이 여러 가지다.
- 선택: `ceil(0.95N)-1` nearest-rank를 사용한다.
- 대안: 선형 보간, HDR histogram, t-digest.
- 이유: fixture에서 손으로 재현 가능하고 외부 library가 필요 없다.
- 단점/변경: 소표본에서 P95가 max와 자주 같으며 대규모 streaming에는 부적합하다.

## D7. 두 단계 누락값 재정규화

- 문제: 일부 metric 누락 시 candidate 전체를 버릴지 결정해야 했다.
- 선택: subscore 내부 metric 가중치와 candidate policy 가중치를 각각 재정규화한다.
- 대안: 완전 fallback, 0점 대입, candidate 제외.
- 이유: 계산 가능한 정보를 잃지 않고 missingness를 별도 metadata로 표현한다.
- 단점/변경: 적은 정보로 높은 점수를 받을 수 있다. 강제 하향은 명시적 정책 합의 후에만 추가한다.

## D8. Missing data를 점수와 confidence에서 분리

- 문제: 누락 후보를 자동 감점할지 결정해야 했다.
- 선택: finalScore에는 hidden penalty를 넣지 않고 warning, fallbackUsed, confidence로 표현한다.
- 대안: 고정 penalty, ranking 마지막 배치.
- 이유: 점수 의미를 투명하게 유지하고 합의되지 않은 정책을 숨기지 않는다.
- 단점/변경: fallback 후보가 1위가 될 수 있다. 향후 명시적 `DEMOTE_FALLBACK` 정책을 검토한다.

## D9. 추천 후보 confidence 사용

- 문제: 전체 decision confidence를 어떻게 집계할지 결정해야 했다.
- 선택: ranking 1위의 completeness/freshness/sample confidence를 그대로 사용한다.
- 대안: 전체 평균, score margin 기반 confidence, 최솟값.
- 이유: 의사결정자가 실제로 선택할 후보의 근거 품질을 직접 나타낸다.
- 단점/변경: 1·2위 점수 차이의 불확실성은 표현하지 않는다. 이후 margin component를 별도로 추가할 수 있다.

## D10. Scorer와 ScalingPolicy 분리

- 문제: ranking과 operation을 하나의 정책에서 계산할지 결정해야 했다.
- 선택: 별도 패키지와 함수로 분리한다.
- 대안: 하나의 optimizer rule engine.
- 이유: 후보 상대 비교와 현재 배포 시계열 안전 판단은 질문과 데이터 범위가 다르다.
- 단점/변경: service orchestration이 필요하고 정책 설정 일부를 공유해야 한다.

## D11. 현재 배포 resource history만 scaling에 사용

- 문제: 여러 resource history가 한 snapshot에 섞인다.
- 선택: `deployedResourceId` timeline만 선택한다.
- 대안: 전체 pool 부하로 scale 판단.
- 이유: 다른 후보 부하는 현재 replica의 지속 과부하 증거가 아니다.
- 단점/변경: shared bottleneck이 있을 경우 별도 service-level metric 계약이 필요하다.

## D12. 연속 간격을 양쪽으로 제한

- 문제: timestamp가 있는 최근 N개가 실제 N개 window인지 판단해야 했다.
- 선택: adjacent gap을 window의 0.8~1.2배로 제한한다.
- 대안: 최대 gap만 검사, 단순 최근 N개, timestamp bucket.
- 이유: stale gap뿐 아니라 한 window 안의 과도한 sampling도 지속 상태로 오인하지 않는다.
- 단점/변경: 수집 지터가 20%를 넘으면 보수적으로 KEEP한다. 실제 collector 측정 후 조정한다.

## D13. 최신 연속 suffix만 평가

- 문제: 과거에 완성된 3개 과부하 구간이 현재 정상인데도 scale을 유발할 수 있다.
- 선택: snapshot에 충분히 가까운 최신 관측에서 끝나는 연속 suffix만 평가한다.
- 대안: history 어디서든 조건을 찾기.
- 이유: scaling은 과거 사건 탐지가 아니라 현재 용량 결정이다.
- 단점/변경: 늦게 도착한 metric이 있으면 KEEP이 늘 수 있다.

## D14. Scale-in은 완전한 안전 증거 요구

- 문제: 일부 metric이 빠진 저부하처럼 보이는 구간에서 축소할지 결정해야 했다.
- 선택: GPU, latency, queue가 모두 존재할 때만 scale-in 조건을 평가한다.
- 대안: 제공된 metric만으로 AND 조건 재정규화.
- 이유: capacity 제거는 확장보다 위험하므로 비대칭적으로 보수적이어야 한다.
- 단점/변경: telemetry 장애 중 비용 절감이 지연된다.

## D15. 반올림 전 정렬

- 문제: 표시상 같은 점수가 내부에서 다를 수 있다.
- 선택: raw float64로 정렬하고 출력만 6자리 반올림한다.
- 대안: 반올림한 점수로 정렬.
- 이유: 정보 손실로 순위가 바뀌는 것을 막는다.
- 단점/변경: JSON에서 같은 점수인데 resourceId 순서가 아닌 것처럼 보일 수 있으므로 문서화했다.

## D16. Python을 canonical이 아닌 reference snapshot으로 보존

- 문제: 원본을 수정하지 않으면서 차이를 추적해야 했다.
- 선택: 생성물을 제외한 스냅샷을 `reference-python`에 두고 루트 Go 계약을 canonical로 선언한다.
- 대안: symlink, 원본 직접 수정, Git submodule.
- 이유: 프로젝트 자체가 독립적으로 복기 가능하고 원본 보존 조건을 지킨다.
- 단점/변경: Python 원본이 이후 바뀌면 자동 동기화되지 않는다.

