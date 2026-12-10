# OpenPoE2 — 한국어 Path of Exile 2 오버레이

한국어 클라이언트로 Path of Exile 2를 하는 플레이어를 위한 무료·오픈소스 Windows 오버레이입니다.
[MrW Overlay for POE 2](https://github.com/kadircelebi/mrw-overlay-poe2) v2.26.1(MIT)을 기반으로 한 포크이며,
앱 화면을 한국어로 옮기고 한국 공식 거래소·한국어 웹 도구로 바로 이어지도록 고치고 있습니다.

> 개발 초기 단계입니다. 첫 공개 빌드 전까지는 직접 빌드해서 써 주세요. 진행 상황은 [기능 대조표](docs/ko/feature-parity.md)에 정리합니다.

## 무엇을 하나요

원본 MrW Overlay가 제공하는 기능을 그대로 가져오고, 한국 플레이어에게 필요한 부분을 더합니다.

- **시세 조회**: 게임에서 아이템에 마우스를 올리고 단축키를 누르면 공식 거래소 시세를 오버레이에 보여 줍니다. 한국어 클라이언트에서 복사한 아이템을 그대로 읽습니다.
- **한국 공식 거래소 연결**: 앱 언어가 한국어이면 검색 결과를 `kr.pathofexile.com` 거래소에서 엽니다. 검색 ID는 두 사이트에서 같습니다.
- **라이브 검색 알림, 제작 시뮬레이터, 익스페디션 시세, 맵 수익 기록, 캠페인 가이드, 시세 연동 아이템 필터**: 원본 기능을 한국어 화면으로 제공합니다.
- **예정**: 저장한 Path of Building(PoB) 빌드에 아이템을 대입해 교체 전후 DPS·생명력·저항을 비교하는 기능, 한국어 액트 가이드.

## 원본과 다른 점

| 항목 | OpenPoE2 |
| --- | --- |
| 앱 언어 | 한국어 추가, Windows 언어가 한국어이면 자동 선택 |
| 거래소 링크 | 한국어 사용 시 `kr.pathofexile.com`으로 열기 |
| 앱 업데이트 | 이 저장소의 릴리스만 확인 (원본 업데이트로 덮어쓰지 않음) |
| 데이터 폴더 | `%APPDATA%\OpenPoE2` (원본과 동시에 설치해도 설정이 섞이지 않음) |

## 직접 빌드하기

필요한 것: Go 1.26+, Node.js 22+, [Wails v3](https://v3alpha.wails.io/) CLI(`wails3`).

```powershell
cd frontend; npm ci; npm run build; cd ..
go test ./...
go build -tags production -trimpath -ldflags "-H windowsgui" -o openpoe2.exe .
```

## 출처와 라이선스

- 코드는 MIT 라이선스입니다([LICENSE](LICENSE)). 원저작자 kadircelebi(MrW Overlay)의 저작권 표기를 유지합니다.
- 제작 데이터(poe2db.tw, CC BY-NC-SA 3.0), 게임 언어 표(Exiled Exchange 2 기반), 캠페인 노트, 게임 효과음 등 MIT가 아닌 파일은 [NOTICE](NOTICE)에 적힌 조건을 따릅니다.
- 원본 문서: [README.mrw.md](README.mrw.md) (영어), [README.tr.md](README.tr.md) (터키어).
- Path of Exile 2와 게임 데이터·에셋은 Grinding Gear Games의 것입니다. 이 프로젝트는 GGG와 관련이 없습니다.
