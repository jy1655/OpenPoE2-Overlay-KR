# PoB 비교 설계 (초안)

목표: 오버레이에서 시세를 조회한 아이템을 저장된 Path of Building(PoE2) 빌드에 대입해, 교체 슬롯별 주력 스킬 DPS·생명력·에너지 보호막·저항 등 능력치의 변화를 보여 준다.

## 구성

```
OverlayApp (Svelte) ── AppService.CompareWithBuild(itemText) ──► internal/pob (Go)
                                                                  │  stdin/stdout JSON lines
                                                                  ▼
                                    OpenPoE2-Overlay-KR.exe --pob-worker  (같은 exe, 별도 프로세스)
                                      └ lua51.dll (사용자가 설치한 PoB 폴더의 LuaJIT)를 syscall로 로드
                                        └ HeadlessWrapper + compare.lua 실행, 작업 폴더 = PoB 설치 폴더
```

- **별도 프로세스**: PoB 계산이 멈추거나 죽어도 오버레이는 살아 있다. 워커는 빌드를 한 번 읽고 상주하며 요청마다 계산한다. 30초가 지나거나 통신이 끊기면 워커를 정리하고 다음 비교 요청에서 다시 띄운다.
- **cgo 없이 LuaJIT 호출**: 릴리스 빌드는 `CGO_ENABLED=0`이다. `golang.org/x/sys/windows`의 `NewLazyDLL`로 `lua51.dll`의 `luaL_newstate`, `luaL_openlibs`, `luaL_loadbuffer`, `lua_pcall`, `lua_tolstring`, `lua_settop`, `lua_getfield`, `lua_pushlstring`을 부른다. 문자열만 주고받는다(Lua 쪽에서 JSON으로 직렬화, PoB 동봉 `dkjson` 사용).
- **PoB는 고치지 않는다**: 설치 폴더는 읽기만 한다. `HeadlessWrapper.lua`와 `_SimpleGraphic.def.lua`는 PoB 저장소(MIT)의 해당 버전 파일을 `internal/pob/lua/`에 포함하고 출처를 NOTICE에 적는다. 설치된 PoB 버전(`changelog.txt` 첫 줄)과 포함 파일의 버전이 다르면 경고를 표시한다.

## 계산

1. `loadBuildFromXML(xml)` 후 `runCallback("OnFrame")`.
2. 아이템: 오버레이 파서가 영어로 옮긴 아이템 텍스트(`Item.Raw`)를 `new("Item"):Item(text)`로 만든다. 해석하지 못한 옵션이 있으면 결과에 표시하고 해당 수치는 보류한다.
3. 슬롯은 PoB의 장착 가능 판정을 따른다. 반지는 두 슬롯, 무기와 보조 장비는 양쪽 세트의 가능한 슬롯을 카드에 표시한다. 처음에는 활성 세트를 우선한다.
4. 스킬 목록은 빌드를 연 뒤 PoB 소켓 그룹의 활성 스킬 목록에서 읽는다. 기본값은 빌드의 주력 스킬이다. 한국어 UI에서는 젬 이름표에 있는 스킬 이름을 한국어로 표시한다.
5. 교체 전후 모두 같은 무기 세트와 소켓 그룹으로 PoB 계산 환경을 만든다. 교체 후에만 대상 슬롯과 아이템을 덮어쓴다. 선택한 스킬의 DPS(소환수 스킬은 소환수 출력), 생명력, 에너지 보호막, 마나, 정신력, 방어도, 회피, 네 저항, 이동 속도의 차이를 표시한다.

## 설정

- PoB 설치 폴더(기본: `%APPDATA%\Path of Building Community (PoE2)` 와 일반 설치 경로 탐색) 와 빌드 XML 경로(기본: PoB `Builds` 폴더에서 선택).
- 두 경로는 기존 `overlay.json`의 선택 필드 `pob_folder`, `pob_build`에 저장한다. 이전 설정에서는 비교가 꺼져 있으며 이전 버전에서 다시 저장하면 이 두 경로를 잃을 수 있다.
- 카드의 마지막 슬롯은 아이템 분류별로, 스킬은 빌드 파일 경로별로 오버레이의 로컬 저장소에 보관한다. 저장된 대상이 사라지면 기본값을 쓴다. 이전 버전은 이 선택을 읽거나 변경하지 않는다.
- 빌드 파일이 바뀌면(수정 시각) 워커가 다시 읽는다. 원본 XML은 쓰지 않는다.

## 완료 기준

- 모든 옵션을 해석한 한글 반지 한 개로, 같은 PoB 버전·XML·주력 스킬에서 좌·우 교체 결과가 PoB 화면 표시 자릿수까지 일치한다.
- 두 번째 아이템 조회 결과에 이전 결과가 섞이지 않는다.
- 비교 전후 원본 XML의 SHA-256이 같다.
- PoB가 없거나 버전이 맞지 않으면 시세 카드는 그대로 동작하고 비교 영역만 사유를 표시한다.
