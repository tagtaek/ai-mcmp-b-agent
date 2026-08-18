# Reference Snapshot Notice

이 디렉터리는 `/home/icns/taek/optimizer-agent`에서 복사한 Python MVP 참고 스냅샷이다. 원본과 이 스냅샷은 Go 구현의 canonical 계약이 아니며, 비교와 복기에만 사용한다.

- 복사 시점: 2026-08-18
- 제외: `__pycache__`, `.pytest_cache`, 가상환경
- 알려진 상태: 원본 테스트 13개 중 12개 통과, 가중치 exact float 비교 테스트 1개 실패
- 현재 계약: 프로젝트 루트 `schemas/`, `fixtures/`, Go domain/validation 코드

Python과 Go의 의도된 차이는 `docs/python-to-go-differences.md`에 기록한다. 이 스냅샷의 코드를 고쳐서 차이를 숨기지 않는다.
