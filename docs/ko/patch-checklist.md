# 패치 후 상시 점검 목록

게임 패치(대형 패치·리그 시작·핫픽스)가 나올 때마다 아래 데이터가 바뀌었는지 확인하고, 필요하면 다시 생성합니다. 대부분 PoE2DB·거래 API·커뮤니티 측정값에서 만든 것이라 패치 뒤에 그대로 두면 계산이 틀어집니다. 확인한 날짜와 결과는 이 문서 아래 "점검 기록"에 남깁니다.

## 1. 반드시 다시 확인 (수치가 바뀌면 결과가 틀림)

| 데이터 | 위치 | 출처 | 다시 만드는 방법 | 비고 |
| --- | --- | --- | --- | --- |
| 제작 가중치·옵션 등급 | `frontend/public/craft/data/` | 1.0부터 영어 표는 원본 MrW가 게임 파일로 만든 것을 병합해 받음. 한국어 문구(`i18n-ko.json`)는 PoE2DB 한국어 페이지와 카카오 거래 API | 영어 표: `upstream` 병합. 한국어: `build/craft/build_ko.py`의 설명에 있는 수집 명령 3개와 빌드. PoE2DB 기반 전체 재생성(`build/refresh_data.py`)은 게임 파일 표를 덮어쓰므로 지금은 쓰지 않음 | 영문 페이지의 `ModsView`가 불러오는 `/js/ModsCurrency.js`에서 `currencies2`를 읽음. 화폐 규칙 또는 일반 옵션 풀이 없으면 해당 URL과 함께 중단. 먼저 `python build/refresh_data.py --work <임시 폴더>`로 비교 보고서를 확인 |
| **커뮤니티 측정 가중치** | `build/craft/special-weights.json`, `weight-overrides.json` | Craft of Exile(Krakenbul, Prohibited Library 측정) | 원 출처 갱신 여부 확인 후 수동 반영 | **패치마다 바뀔 수 있음.** 최적 경로 계산·방법 비교는 이 값을 그대로 쓰므로, 측정값이 갱신되기 전에는 결과를 "추정"으로 안내 |
| 경로석·서판·유물·레벨링 정규식 옵션 | `frontend/src/lib/regex/modifiers.json` | PoE2DB | `build/regex/` 스크립트 | 옵션 문구가 바뀌면 검색식이 안 걸림. 한국어 문구는 카카오 클라이언트로 확인 |
| 아틀라스 맵 정보 | `internal/atlas/` | PoE2DB 맵·보스 페이지 | `build/atlas/build_atlas.py` | 새 맵·보스 추가, 맵 id 변경 |
| 아틀라스 패시브 데이터 | `internal/guides/` (passive 데이터) | PoE2DB 트리 자료(`/data/<tree>-skill-tree/<버전>/`) | `build/atlas/build_passives.py` (스크립트의 `VERSION`을 새 트리 버전으로) | 2026-12-12 기준 1.0 데이터. 한국어 문구가 없는 노드는 영어로 남기고 실행 결과에 표시 |
| 공식 용어집 | `docs/ko/glossary.json` | www·카카오 거래 API | 게임 언어 표를 먼저 만든 뒤 `python -I build/glossary/build_glossary.py --out docs/ko/glossary.json` | 화폐·옵션 이름 변경, 새 아이템. 아이템 목록에는 id가 없어 게임 언어 표로 짝을 확인함. 실행 결과의 분류별 줄에서 "left out"·"order differs"를 확인 |
| 게임 언어 표(아이템·고유·젬 한국어 이름) | `internal/overlay/data/locale/*.json` | Exiled Exchange 2 데이터 | `python build/locale/build_locale.py ko de fr es pt ru ja zh-Hant` | 새 아이템이 영어로 남는지 확인. `tr.json`은 원본 MrW가 게임 파일로 만든 것이라 이 스크립트로 만들지 않음 |
| 캠페인 지역명·노트 | `internal/campaign/guide.json` | 카카오 로그 로딩 화면, PoE2DB | 수동 | 지역 id·이름 변경 |
| 지역 지형도 | `frontend/public/layouts/` | Exile UI act-decoder | `build/layouts/build_layouts.py` | 지역 구조 변경 |
| PoB 헤드리스 파일 | `internal/pob/lua/`, `internal/pob/worker.go`의 `TestedVersion` | PoB PoE2 릴리스 | 새 PoB 휴대용 ZIP을 임시 폴더에 풀고 `OPENPOE2_POB_DIR=<폴더> go test ./internal/pob/`가 통과하면 `TestedVersion`과 `pob.version` 문구를 그 버전으로 | 버전이 다르면 비교 영역에 경고 |
| 익스페디션 룬 조합 | `internal/overlay/data/runeshape.json` | PoE2DB | `build/expedition/build_recipes.py` | |

## 2. 동작 확인 (데이터는 그대로여도 게임 쪽이 바뀌면 깨짐)

- 한국어 클라이언트에서 복사한 아이템 형식(Ctrl+C), 영어 이름 표시 옵션을 켠 경우와 끈 경우
- `KakaoClient.txt` 로그 줄 형식(지역, 레벨업, 귓속말 표시)
- 거래 API 응답과 카카오 호스트(`poe.kakaogames.com`)의 경로, 귓속말 템플릿
- 화면 판독 좌표: 인벤토리·창고 격자, 캐릭터·스킬·패시브 창 감지, 특수 창 가격 판독
- 새 리그 이름과 poe2scout·poe.ninja의 리그 경로
- 패치노트 게시판 API(`poe2.kakaogames.com/internal-api/community/posts?tags[]=patch-notes`)

## 데이터 팩 배포

1. 위 표의 원본과 이용 조건을 확인하고 변경된 자료를 다시 생성합니다. 커뮤니티 측정값은 제작 테이블에도 반영한 뒤 함께 배포합니다.
2. `internal/datapack/manifest.json`에서 갱신한 자료의 `built`에 UTC 기준 생성일, `game`에 검증한 게임 버전을 기록합니다. 기존 자료의 날짜를 배포일로 덮어쓰면 경고가 사라지므로 그대로 둡니다. 초기 0.5 계열은 보수적으로 0.5.0을 기준으로 표시합니다. 생성일이 없는 기존 자료는 저장소에 반영된 날짜를 사용했습니다.
3. `python build/data_pack.py OpenPoE2-Overlay-KR-data.zip`으로 파일 목록을 확인합니다. ZIP에는 스키마와 자료별 메타데이터가 함께 들어갑니다. 앱과 자료 형식을 함께 바꿔야 할 때는 새 앱 릴리스를 사용합니다.
4. 검증한 커밋에 하루 한 번 `data-YYYYMMDD` 태그를 붙여 배포합니다. 데이터 워크플로가 기존 Ed25519 키로 ZIP의 태그와 SHA-256에 데이터 전용 서명을 만들고 ZIP과 `.sig`를 사전 릴리스에 올립니다. 앱 업데이트 채널은 계속 최신 정식 릴리스를 사용합니다.
5. 설정에서 데이터 업데이트를 확인하고 앱을 다시 시작합니다. 앱은 `data-packs` 폴더에서 서명이 유효한 최신 팩을 선택합니다. 유효한 팩이 없으면 내장 데이터를 사용합니다. 구버전 앱은 이 폴더를 무시합니다.

원본 MrW의 게임 데이터 팩(`gamedata.zip`)은 앱이 자동으로 받지 않습니다(2026-12-12 검토: 제작 표만 바뀌면 한국어 문구와 어긋날 수 있고, 열려 있는 제작 창에서 두 팩의 표가 섞임). 원본이 표를 고치면 병합한 뒤 한국어 문구를 다시 만들어 이 저장소의 데이터 팩으로 배포합니다. 원본의 ZIP을 읽는 코드는 `min_app`을 `internal/gamedata/pack.go`의 `MergedUpstream`과 비교하므로, 원본을 병합할 때마다 그 값을 병합한 원본 버전으로 올립니다(`--gamedata <폴더>` 시험용 경로는 폴더의 `min_app`을 확인하지 않습니다).

## 점검 기록

| 날짜 | 패치 | 확인한 것 | 결과 |
| --- | --- | --- | --- |
| 2026-12-12 | 1.0.0, v0.2.0 이후(main `bf9bde4`) | 정규식 표 재생성, 원본 game-data 연동 검토, 저장 목록·시세 조사 후속 | 정규식 표를 PoE2DB 1.0 페이지로 다시 만듦(경로석 53·서판 81·유물 35·공통 27). 영어 서판 페이지 84줄이 내부 이름만 보여 78줄은 거래소의 같은 한국어 문구 옵션에서 영어를 채우고 6줄은 제외. 영어가 바뀐 줄도 한국어 문구가 같으면 기존 id 유지(197개 중 187개). 영어 서판 문구가 게임에서 "Area"인지 "in Map"인지는 미확인. 원본 game-data 자동 수신은 검토 끝에 끈 상태 유지. 이름이 바뀐 베이스가 저장 목록에 있으면 새 이름을 알려 주는 경고 추가. Craft of Exile 자료는 0.5.5.5 그대로, Exile-UI 지형도 그림도 변동 없음 |
| 2026-12-12 | 1.0.0 출시일(v0.2.0) | 원본 MrW v2.27.2 병합(1.0 게임 파일 기준 제작 표·아이템 종류·필터 이름 변환·5·6장), 한국어 제작 문구, 용어집·게임 언어 표, 패시브·아틀라스 노드, 아틀라스 지도, 룬 조합, PoB 0.25.0, 실서버 확인 | 갱신: 제작(옵션 id 2,286/2,302·베이스 964/965 한국어), 용어집(화폐 660·아이템 1,205·옵션 3,861), 언어 표 8종, 패시브 이름 2,360·아틀라스 노드 281, 지도 147개(+29/−8), 룬 조합 324, 캠페인 5·6장 26개 지역(PoE2DB 한국어 이름). 유지(0.5, 경고 표시): 정규식(PoE2DB 영어 서판 페이지가 새 옵션을 문구 대신 내부 이름으로 표시해 중단), 지형도 그림(Exile-UI에 1.0 그림 없음), 커뮤니티 측정 가중치. 확인: 새 리그 `Conquerors of Wraeclast`(카카오 표기 "레이클라스트의 정복자들")가 두 거래소 목록에 있음, 카카오 거래소 새 리그 검색 200, 카카오 로그의 지역·레벨업 줄 형식 그대로, 패치 노트 게시판은 1.0.0 한 건, poe2scout에는 새 리그가 아직 없고 poe.ninja는 목록에 있으나 시세가 비어 스탠다드 시세로 대체됨. 거래소 젬 목록의 순서가 두 사이트에서 달라져 용어집 짝짓기 방식을 바꿈. 미확인: 게임 안 복사 형식, 화면 판독 좌표, 귓속말 형식 |
| 2026-12-11 | 1.0 출시 전 | 제작 데이터 임시 재생성(영문·한국어 각 51쪽) | 화폐 규칙 62개, 제작 옵션 11,348→11,380개. 파괴 룬 옵션 32개가 추가됐으나 PoE2DB 툴팁 식별자도 대거 바뀌어 내장 데이터는 유지 |
| 2026-12-10 | 0.5 데이터, 1.0 출시 전 | 목록 작성 | 1.0 출시(2026-12-12) 뒤 첫 점검 필요 |

> 참고(2026-12-11 검토): 데이터 팩의 `pob` 항목은 PoB 헤드리스 Lua 파일을 바꿀 수 있어, 서명된 데이터 팩이 앱 업데이트와 같은 수준의 코드 배포 경로가 됩니다. 앱 업데이트와 같은 서명 키로만 받아들이며, PoB 파일을 바꾸는 팩은 앱 릴리스와 같은 수준으로 검토한 뒤 태그를 붙입니다.
