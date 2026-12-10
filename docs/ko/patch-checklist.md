# 패치 후 상시 점검 목록

게임 패치(대형 패치·리그 시작·핫픽스)가 나올 때마다 아래 데이터가 바뀌었는지 확인하고, 필요하면 다시 생성합니다. 대부분 PoE2DB·거래 API·커뮤니티 측정값에서 만든 것이라 패치 뒤에 그대로 두면 계산이 틀어집니다. 확인한 날짜와 결과는 이 문서 아래 "점검 기록"에 남깁니다.

## 1. 반드시 다시 확인 (수치가 바뀌면 결과가 틀림)

| 데이터 | 위치 | 출처 | 다시 만드는 방법 | 비고 |
| --- | --- | --- | --- | --- |
| 제작 가중치·옵션 등급 | `frontend/public/craft/data/` | PoE2DB 영어·한국어 페이지 | `build/craft/scrape_poe2db.py`, `build_data.py`, `build_ko.py` (`build/refresh_data.py`) | PoE2DB 구조 변경으로 `currencies2` 파싱이 깨져 있음. 1.0 데이터 갱신 전에 고칠 것 |
| **커뮤니티 측정 가중치** | `build/craft/special-weights.json`, `weight-overrides.json` | Craft of Exile(Krakenbul, Prohibited Library 측정) | 원 출처 갱신 여부 확인 후 수동 반영 | **패치마다 바뀔 수 있음.** 최적 경로 계산·방법 비교는 이 값을 그대로 쓰므로, 측정값이 갱신되기 전에는 결과를 "추정"으로 안내 |
| 경로석·서판·유물·레벨링 정규식 옵션 | `frontend/src/lib/regex/modifiers.json` | PoE2DB | `build/regex/` 스크립트 | 옵션 문구가 바뀌면 검색식이 안 걸림. 한국어 문구는 카카오 클라이언트로 확인 |
| 아틀라스 맵 정보 | `internal/atlas/` | PoE2DB 맵·보스 페이지 | `build/atlas/build_atlas.py` | 새 맵·보스 추가, 맵 id 변경 |
| 아틀라스 패시브 데이터 | `internal/guides/` (passive 데이터) | PoE2DB/RePoE | `build/atlas/build_passives.py` | 2026-12-10 기준 0.5 데이터 |
| 공식 용어집 | `docs/ko/glossary.json` | www·카카오 거래 API | `python -I build/glossary/build_glossary.py --out docs/ko/glossary.json` | 화폐·옵션 이름 변경, 새 아이템 |
| 게임 언어 표(아이템·고유·젬 한국어 이름) | `internal/overlay/data/locale/ko.json` | Exiled Exchange 2 데이터 | `build/locale/build_locale.py` | 새 아이템이 영어로 남는지 확인 |
| 캠페인 지역명·노트 | `internal/campaign/guide.json` | 카카오 로그 로딩 화면, PoE2DB | 수동 | 지역 id·이름 변경 |
| 지역 지형도 | `frontend/public/layouts/` | Exile UI act-decoder | `build/layouts/build_layouts.py` | 지역 구조 변경 |
| PoB 헤드리스 파일 | `internal/pob/lua/` | PoB PoE2 저장소(설치 버전과 같은 태그) | 설치된 PoB 버전에 맞춰 교체 | 버전이 다르면 비교 영역에 경고 |
| 익스페디션 룬 조합 | `internal/overlay/data/runeshape.json` | PoE2DB | `build/expedition/build_recipes.py` | |

## 2. 동작 확인 (데이터는 그대로여도 게임 쪽이 바뀌면 깨짐)

- 한국어 클라이언트에서 복사한 아이템 형식(Ctrl+C), 영어 이름 표시 옵션을 켠 경우와 끈 경우
- `KakaoClient.txt` 로그 줄 형식(지역, 레벨업, 귓속말 표시)
- 거래 API 응답과 카카오 호스트(`poe.kakaogames.com`)의 경로, 귓속말 템플릿
- 화면 판독 좌표: 인벤토리·창고 격자, 캐릭터·스킬·패시브 창 감지, 특수 창 가격 판독
- 새 리그 이름과 poe2scout·poe.ninja의 리그 경로
- 패치노트 게시판 API(`poe2.kakaogames.com/internal-api/community/posts?tags[]=patch-notes`)

## 점검 기록

| 날짜 | 패치 | 확인한 것 | 결과 |
| --- | --- | --- | --- |
| 2026-12-10 | 0.5 데이터, 1.0 출시 전 | 목록 작성 | 1.0 출시(2026-12-12) 뒤 첫 점검 필요 |
