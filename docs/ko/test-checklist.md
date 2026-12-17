# 실제 게임 검수 목록 (카카오게임즈판)

실제 게임·계정이 있어야 확인할 수 있는 것을 모았습니다. 결과는 항목 옆에 ✅/❌와 짧은 메모로 남기고, 문제가 있으면 스크린샷과 `%APPDATA%\OpenPoE2-Overlay-KR`의 로그를 함께 GitHub Issue로 올려 주세요.

[최신 릴리스](https://github.com/jy1655/OpenPoE2-Overlay-KR/releases/latest)에서 Windows 설치본 또는 단독 실행 파일을 받으세요. 데이터 폴더는 `%APPDATA%\OpenPoE2-Overlay-KR`라 원본 MrW와 섞이지 않습니다.

항목 아래의 “자동 확인”은 게임 없이 테스트로 확인되는 부분과 게임에서 남은 부분입니다(괄호 안은 테스트 이름, 2026-12-17 정리). 빗금 앞은 다시 볼 필요가 없고, 빗금 뒤만 확인하면 됩니다. ✅로 표시한 항목은 전부 테스트로 확인됩니다.

## 먼저 볼 순서 (0.2.3 · 1.0.0c)

0.2.3에서 바뀐 것부터 봅니다. 1~4번이 이상하면 나머지를 보기 전에 멈추고 알려 주세요.

1. **빌드 확인** — 0절 “실계정 접속 전 확인”
2. **복사** — 1절의 빠른 시세, 툴팁 깜빡임. 희귀 장비, 화폐, 젬을 하나씩 Alt+E. 설정 창을 연 상태에서 게임 아이템에 Alt+E를 눌렀을 때와, Alt를 길게 누르고 있을 때도 확인
3. **포커스** — 1절의 이동 키·스킬·Esc·창 밖 클릭, Alt+V와 수치 칸 입력
4. **채팅 명령과 클립보드** — 1절 끝의 새 항목 세 개
5. **1.0.0c 이름** — 1절의 바뀐 화폐 3개, 7절의 ‘나만의 필터 만들기’(게임이 새 필터를 오류 없이 불러오는지)
6. **1.0.0c 지도** — 1절의 새 지도
7. **창고 단축키** — 4절의 화면 판독, 8절의 특수 탭(Alt+T). 화면을 두 번 읽던 것을 한 번으로 바꿈
8. **시작 방식 설정** — 1절의 ‘시세 확인을 시작하는 방식’
9. **제작 시뮬레이터** — 7절의 한국어 아이템 붙여넣기, 덫에 에센스·합금 쓰기(게임 없이 확인 가능)
10. **나머지** — 1절 → 3절(계정) → 2절(PoB) → 4절 → 8절 → 5절 → 6절 → 7절

## 0. 시작
- [ ] 메인 패널에서 홈 이외의 탭을 연 뒤 설정에 들어가 제목 표시줄의 ‘← 이전 화면’을 누르면 보던 탭이 다시 보이는지. 거래소 실시간 검색과 트래커에서도 원래 탭으로 돌아오는지, 트레이 메뉴에서 설정을 직접 열면 메인 패널로 이동하는지 확인
  - 자동 확인: ‘이전 화면’을 누르면 설정을 연 창(메인 패널·거래소·트래커)으로 돌아가고, 트레이에서 바로 연 설정은 메인 패널로 돌아가는 것을 확인 / 돌아간 창에 보던 탭이 그대로 보이는지는 화면에서 확인 (`TestSettingsReturnsToCurrentVisitOrigin`)
- [ ] **실계정 접속 전 확인**: 설정 → 인벤토리 스캔에 "끔·수동"만 있고, 보관함에 "창고를 열면 자동 환산"이, 트래커 → 캠페인에 "게임 창을 열면 안내 창 숨기기"가 없는지. 하나라도 보이면 예전 빌드이므로 실행하지 않음
  - 자동 확인: 현재 코드에는 인벤토리 스캔이 끔·수동만 있고 ‘창고를 열면 자동 환산’·‘게임 창을 열면 안내 창 숨기기’ 문구와 설정값이 없으며, 예전 자동 설정은 수동으로 바뀌는 것을 확인 / 손에 든 실행 파일이 이 빌드인지는 설정 화면에서 직접 확인 (`TestInventoryScanAutoModesBecomeManual`, `TestScreenReadsOnlyFromShortcuts`, `TestRemovedAutomaticSwitchesStayGone`, `the inventory scan offers off and manual only, and the removed automatic switches have no label`)
- [ ] 실행 시 한국어 화면, 판본이 "자동(카카오 우선)"으로 표시
  - 자동 확인: 처음 실행하면 판본이 ‘자동’이고 게임 로그가 없을 때 카카오판으로 정해지며, 한국어 Windows(ko-KR)를 한국어로 인식하는 것을 확인 / 첫 화면이 실제로 한국어로 나오고 ‘자동 (카카오 우선)’으로 표시되는지는 화면에서 확인 (`TestResolve`, `TestResolveAndDetect`, `TestFreshInstallStartsOnAutomaticEditionPreferringKakao`)
- [ ] 카카오판 게임이 관리자 권한으로 실행되는지. 그렇다면 OpenPoE2 Overlay KR도 관리자 권한으로 실행해야 단축키·복사가 동작하는지, 관리자 실행 안내가 뜨는지
- [ ] 처음 한 번 "시세 데이터 로컬 수집" 안내와 확인·끄기 버튼
  - 자동 확인: 첫 실행에는 수집 안내가 뜰 조건이 되고, ‘확인’이나 ‘수집 끄기’ 중 하나를 누르면 다시 실행해도 안내가 뜨지 않으며 끄기는 수집을 끄는 것을 확인 / 안내 문구와 두 버튼이 화면에 보이는지는 화면에서 확인 (`TestObserveListingsDefaultAndOptOut`, `TestCollectionNoticeIsAnsweredOnce`)

- [ ] 게임 위에 가격표를 띄운 뒤 Alt+F11을 누르고 설정 → 버그·제안 → 스크린샷 폴더에서 게임과 가격표가 보이는지 확인. 설정 창을 겹쳐 같은 방법으로 촬영하고 설정 창이 가려졌는지 확인
  - 자동 확인: 저장한 스크린샷에 가격표 같은 오버레이가 함께 담기는 것을 확인 / Alt+F11 동작, 게임 화면이 찍히는지, 설정 창이 가려지는지(Windows 캡처 제외 기능)는 실제 화면에서 확인 (`TestScreenFeedback`)

## 1. 시세 조회 (Alt+E)
- [ ] 한국어 클라이언트에서 복사한 반지·장비가 옵션까지 해석되는지(영어 표시 옵션을 켠 경우와 끈 경우 둘 다)
  - 자동 확인: 한국어로 복사한 희귀 반지·장갑의 종류·기본 유형·아이템 레벨과 옵션(고정·접두·접미, 등급, 수치)이 해석되는 것을 확인(옵션 문구는 시험용으로 만든 목록 기준) / 게임이 실제로 복사하는 문구, 카카오 거래소의 실제 옵션 문구, 영어 표시 옵션을 켰을 때의 복사 형식은 게임에서 확인 (`TestKakaoPriceCheckUsesLocalBase`, `TestKoreanRareRingReadsItsModifiers`)
- [ ] 매물이 한국어로 오고, 거래소 열기가 `poe.kakaogames.com`으로 열리는지
  - 자동 확인: 카카오판 검색은 poe.kakaogames.com에 한국어 기본 유형으로 보내고, 거래소 열기 주소도 poe.kakaogames.com인 것을 확인 / 매물이 실제로 한국어로 오는지는 실제 거래소에서 확인 (`TestMarkets`, `TestKakaoPriceCheckUsesLocalBase`)
- [ ] 옵션 영향 분석: 핵심·주목 표시, 데이터 부족 표시, 취소
  - 자동 확인: 가격이 1.35배 이상 오르면 핵심, 1.1배 이상이면 주목, 매물 5개 미만이면 데이터 부족으로 처리하고 취소 뒤 다시 계산하는 것을 확인 / 실제 매물로 낸 결과와 표시 모양은 게임에서 확인 (`TestModImpact`, `TestImpactMedian`, `TestImpactCancelAndRetry`)
- [ ] 두 번째 아이템 조회 시 이전 결과가 섞이지 않는지
- [ ] 희귀 아이템에 Alt+E를 누르면 ‘빠른 시세’로 열리고 속성이 최대 4개만 선택되는지. ‘정확히 일치’와 ‘넓게 검색’으로 바꾸면 선택과 수치가 바뀌는지
  - 자동 확인: 희귀 아이템은 ‘빠른 시세’로 시작해 속성을 최대 4개만 고르고, ‘정확히 일치’로 바꾸면 모든 옵션을 고르는 것을 확인 / ‘넓게 검색’으로 수치가 낮아지는지는 테스트로 불러올 수 없는 코드라 화면에서 확인, Alt+E로 실제 열리는지는 게임에서 확인 (`a rare is searched by its four best modifiers, on any base, without level or totals`, `exact ticks every modifier of the item but runes and totals`, `the player chooses what each kind of item starts with`)
- [ ] Alt+E를 누를 때 게임 툴팁이 깜빡이지 않는지. 화폐와 젬도 바로 열리는지
  - 자동 확인: 화폐처럼 Alt를 누른 채로는 복사되지 않는 아이템도 한 번 더 복사해 읽고, 클립보드는 한 번만 읽는 것을 확인 / 툴팁 깜빡임과 실제로 바로 열리는지는 게임에서 확인 (`TestCopyReadsOneItemPerKeyPress`)
- [ ] 시세 확인 창이 떠 있는 동안 이동 키와 스킬이 게임에서 그대로 동작하는지. Esc와 창 밖 클릭으로 닫히고, 이때 Esc가 게임 메뉴를 열지 않는지. 창을 닫은 뒤에는 Esc가 게임에서 다시 동작하는지
  - 자동 확인: 창을 열 때 포커스를 게임에 두기로 하는 판단과, 앞 창에서 늦게 온 신호가 새 창을 닫지 않는 것을 확인 / 이동 키·스킬·Esc가 실제로 게임에 어떻게 전달되는지는 게임에서 확인 (`TestPriceWindowLeavesTheFocusToTheGame`, `TestALateBlurLeavesTheNextPriceOpen`)
- [ ] Alt+V(AI 질문)와 창 안의 수치 칸을 클릭했을 때 글자가 입력되는지
  - 자동 확인: 늦게 끝난 아이템 읽기가 열려 있는 AI 질문을 덮지 않는 것을 확인 / 글자 입력은 게임에서 확인 (`TestALateCaptureLeavesWhatWasAskedForSince`)
- [ ] 1.0.0c에서 이름이 바뀐 화폐(혈귀 수지·혈귀 실낱·혈귀 성유)에 Alt+E를 누르면 시세가 표시되는지. 게임에 표시되는 이름이 이 이름과 같은지
  - 자동 확인: 혈귀 수지·혈귀 실낱·혈귀 성유(예전 이름 포함)를 한국어로 복사하면 화폐로 읽히고, 예전 영어 이름으로 저장된 시세에서도 가격이 나오는 것을 확인 / 게임에 표시되는 이름이 이 이름과 같은지, 실제 시세 자료는 게임에서 확인 (`TestCurrenciesRenamedByThePatch`, `TestBuiltInNamesKnowTheLatestRenames`, `TestTablesUseTheCurrentCurrencyNames`, `TestRenamedCurrencyCopiedInKoreanGetsItsPrice`)
- [ ] 새 지도(카바레, 회랑, 부두 등)에 들어가면 지도 안내에 이름과 보스가 나오는지
  - 자동 확인: 로그에 새 지도(카바레·회랑·부두)가 찍히면 지도 안내에 한국어 지도 이름과 보스가 들어가는 것을 확인 / 게임이 실제로 남기는 지도 이름과 안내 창 모양은 게임에서 확인. 카바레·회랑의 보스 이름은 자료에 한국어가 없어 영어로 나옴 (`TestMapsOf100c`, `TestParseArea`, `TestNewMapInTheLogShowsItsKoreanNameAndBoss`)
- [ ] 설정 → 시세 확인 → ‘시세 확인을 시작하는 방식’을 바꾸면 다음 Alt+E부터 적용되는지
  - 자동 확인: 바꾼 시작 방식이 저장되고, 아이템 종류마다 그 방식으로 시세 확인을 시작하는 것을 확인 / 열린 시세 창에 바뀐 설정이 바로 전달되는지와 다음 Alt+E에 적용되는지는 게임에서 확인 (`TestPriceStartEdits`, `TestPriceStartKeepsOnlyRealChoices`, `the player chooses what each kind of item starts with`, `an item starts only with a preset it offers`)
- [ ] 채팅 명령 단축키(설정 → 게임 채팅 명령어, 예: 은신처 이동)가 게임에 한 번에 입력되는지. 누르자마자 Alt+Tab으로 브라우저에 가면 브라우저에 글자가 입력되지 않는지
  - 자동 확인: 키를 보내기 직전에 게임이 앞에 없거나, 단축키의 Alt·Ctrl·Shift가 1초 넘게 눌려 있거나, 다른 프로그램이 클립보드를 바꿨으면 보내지 않는 것을 확인 / 게임 채팅에 실제로 들어가는지는 게임에서 확인 (`TestChatLineGoesToTheGameOnly`, `TestChatLineIsCheckedAfterTheClipboard`)
- [ ] 글을 하나 복사해 둔 뒤 채팅 명령이나 제작 시뮬레이터 단축키(Alt+F)를 쓰고 붙여 넣으면 복사해 둔 글이 그대로 나오는지
  - 자동 확인: 넣은 내용이 그대로일 때만 원래 내용으로 되돌리고, 그사이 새로 복사한 것은 건드리지 않는 것을 확인 / 게임과 함께 쓸 때는 게임에서 확인 (`TestChatLineKeepsANewerClipboard`, `TestCraftCopyGivesTheClipboardBack`, `TestClipboardIsGivenBackOnlyWhileItIsOurs`)
- [ ] 값비싼 아이템에서 Alt+H → 숨기기를 누르고, 확인 질문이 떠 있는 동안 다른 아이템에 Alt+H를 누르면 질문이 사라지고 새 아이템이 표시되는지
  - 자동 확인: 질문에 답하면 질문할 때의 아이템을 숨기는 것을 확인 / 질문이 사라지는지는 화면에서 확인 (`the answer is for the item the question was about`)

### 구매할 매물의 라이브 알림 (Alt+M)

- [ ] 거래소 로그인 후 원하는 아이템과 옵션을 검색 탭에서 ‘＋ 저장’하고 라이브 검색 탭에서 ‘시작’을 누른다. ‘검색 중’이 되면 Windows 알림을 켜고 거래소 창을 닫는다.
  - 자동 확인: 로그인 없이는 라이브 검색이 시작되지 않고, 시작하면 카카오 실시간 주소에 세션으로 연결해 ‘검색 중’이 되는 것을 확인(가짜 서버) / 거래소 로그인, 검색 저장, Windows 알림 켜기는 실제 계정으로 진행 (`TestLiveSearchNeedsASession`, `TestLiveSearchReportsNewListingsOnce`, `TestKakaoLiveEndpoint`)
- [ ] 게임 중 조건에 맞는 새 매물이 올라오면 알림에 검색 이름·아이템·가격이 표시되는지, 소리를 ‘무음’으로 골라도 Windows 알림이 오는지 확인한다. 거래소를 다시 열고 해당 검색을 중지한다.
  - 자동 확인: 새 매물 알림 제목에 검색 이름, 본문에 아이템과 가격이 들어가고 소리를 ‘무음’으로 해도 알림을 보내는 것을 확인 / Windows 알림이 실제로 뜨는지와 실제 매물이 오는지는 게임과 계정으로 확인 (`TestLiveAlertDoesNotWaitForCatalog`, `TestLiveAlertNamesSearchItemAndPriceWhenSilent`)

### 탐험 보상 표시 (Alt+Q)

- [ ] 일반 → 리그를 자동으로 두고 캐릭터가 속한 리그와 대조한 뒤, 희귀 장갑에 Alt+E를 눌러 검색 결과 또는 매물 없음이 표시되는지 확인
  - 자동 확인: 리그를 자동으로 두면 현재 리그를 따라가는 것을 확인 / 캐릭터가 속한 리그와의 대조, 희귀 장갑 검색 결과는 실제 게임과 거래소에서 확인 (`TestAutomaticLeagueFollowsANewLeague`, `TestAutoLeague`)

- [ ] 룬형태 조합 창에서 Alt+Q를 누르고 각 보상의 가격과 이름이 같은 글자 크기로 보이는지 확인. 마우스만 옮기면 표시가 유지되고 W 또는 방향키를 한 번 누르면 즉시 닫히는지 확인
  - 자동 확인: W·A·S·D·방향키·Esc는 표시를 닫는 키이고 Q·E·Alt·Shift는 닫지 않는 것을 확인 / 가격과 이름의 글자 크기, 마우스만 움직이면 유지되는지, 실제 키 입력 감지는 게임에서 확인 (`TestPanelDismissKeys`)
- [ ] Alt+Q 직후 판독이 끝나기 전에 이동하고 잠시 기다려도 가격표가 뒤늦게 뜨지 않는지 확인
  - 자동 확인: 판독 중에 이동하면 판독이 취소되고, 이전 판독에서 온 신호가 새 표시를 닫지 않는 것을 확인 / 판독이 늦게 끝나도 가격표가 뜨지 않는지는 화면 판독이 필요해 게임에서 확인 (`TestExpeditionDismissDuringReadAndAfterReopening`)
- [ ] 다른 보상 창에서 Alt+Q를 다시 열 때 이전 보상의 가격표가 잠깐 나타나는지 확인
  - 자동 확인: 닫힌 뒤에는 이전 보상 목록을 새로 여는 창에 넘기지 않고 표시 창을 바로 숨기는 것을 확인 / 다시 열 때 이전 가격표가 잠깐 보이는지는 화면에서 확인 (`TestExpeditionViewIsEmptyOnceHidden`, `TestExpeditionDismissHidesNativeBoxImmediately`)
- [ ] 다시 열고 보상을 왼쪽 클릭하면 표시가 닫히고 해당 보상이 한 번 기록되는지 확인
  - 자동 확인: 보상 줄을 왼쪽 클릭하면 표시가 닫히고 그 보상이 한 번만 기록되며, 이전 판독의 클릭은 새 표시를 닫거나 기록하지 않는 것을 확인 / 실제 클릭 감지와 화면의 보상 줄 위치는 게임에서 확인 (`TestPickExpeditionRow`, `TestExpeditionRewardClickClosesAndRecordsOnce`)
- [ ] 탐험 설정에서 ‘탐험 안전제일 모드’를 켜고 Alt+Q로 열기. 이동 키로는 계속 표시되고 같은 단축키 또는 30초 경과로 닫히며, 보상을 눌러도 기록이 추가되지 않는지 확인
  - 자동 확인: 안전제일 설정이 저장되고, 같은 단축키나 30초가 지나면 닫히며 이렇게 닫혀도 보상이 기록되지 않는 것을 확인 / 이동 키로 닫히지 않는지, 보상을 눌러도 기록되지 않는지(입력 감지를 켜지 않는 부분)는 게임 창이 있어야 해서 게임에서 확인 (`TestExpeditionSafetyFirstPreference`, `TestExpeditionSafetyFirstClosesWithoutRecording`)

## 2. PoB 비교
- [ ] 설정 → 계정에 기존 공개 보관함 계정명과 저장한 PoB XML이 보이는지 확인. 1·2단계를 사용한 뒤에도 3단계 쿠키 입력칸은 ‘카카오 거래소 연결’을 눌러야 표시되는지 확인
  - 자동 확인: 보관함 계정명과 PoB XML 경로가 저장되고 다시 읽어도 남는 것을 확인 / 설정 → 계정 화면에 보이는지, 쿠키 입력칸이 ‘카카오 거래소 연결’을 눌러야 나오는지는 화면에서 확인 (`TestSettingsPartialUpdates`, `TestPoBSettings`)
- [ ] 설정 → PoB 연결 및 기능에서 XML을 한 번 선택한 뒤 시세 비교와 빌드 가이드에서 같은 빌드를 사용하는지 확인
  - 자동 확인: 고른 XML이 하나의 설정값으로 저장되는 것을 확인 / 시세 비교와 빌드 가이드가 같은 빌드를 쓰는지는 화면에서 확인 (`TestPoBSettings`)
- [ ] 설정에서 PoB 폴더와 빌드 XML 선택
  - 자동 확인: 고른 PoB 폴더와 XML 경로가 저장되는 것을 확인 / 파일 선택 창에서 고르는 단계는 실제 PC에서 진행 (`TestPoBSettings`)
- [ ] 반지 좌·우, 무기 세트 1·2 칩, 기준 스킬 선택
  - 자동 확인: 반지 좌·우와 무기 세트 칩 후보, 기억한 칩을 다시 고르는 것을 확인 / 기준 스킬 선택과 실제 계산은 PoB 설치본이 있어야 해서 실제로 확인 (`TestSlotSelection`, `selects a remembered eligible chip or the first PoB candidate`)
- [ ] 카카오판에서 반지를 Alt+E로 조회해 이름·기본 유형·희귀도 색·아이템 레벨·고정 옵션·명시 옵션을 게임 툴팁과 대조
  - 자동 확인: 반지의 한국어 기본 유형과 옵션 해석을 확인 / 이름·희귀도 색·아이템 레벨·옵션을 게임 툴팁과 대조하는 것은 게임에서 확인 (`TestLocalizePoBItem`, `TestKoreanRareRingReadsItsModifiers`)
- [ ] 서로 다른 반지를 낀 빌드에서 좌·우 칩을 바꾸면 장착 장비와 차이 강조가 함께 바뀌는지. 한쪽을 비운 빌드와 두 번째 무기 세트에서도 확인
  - 자동 확인: 차이 강조 판정(한쪽이 빈 경우 모두 강조 포함)과 칩 선택을 확인 / 칩을 바꿀 때 장착 장비와 강조가 함께 바뀌는지, 두 번째 무기 세트는 PoB 설치본과 화면으로 확인 (`compares actual rolls within each mod group and preserves copied language and duplicates`, `selects a remembered eligible chip or the first PoB candidate`)
- [ ] 양쪽에 같은 수치의 옵션이 있으면 강조되지 않고, 수치가 다르거나 한쪽에만 있는 옵션은 강조되는지
  - 자동 확인: 같은 수치는 강조하지 않고, 수치가 다르거나 한쪽에만 있는 옵션은 강조로 판정하는 것을 확인 / 화면에 강조가 보이는지는 확인 필요 (`compares actual rolls within each mod group and preserves copied language and duplicates`, `compares individual PoB lines when the trade parser combined two affixes for a search`, `uses PoB lines when a clipboard copy lacks modifier headers`)
- [ ] 그림이 있는 장비는 해당 장비의 썸네일, 그림이 없거나 로딩에 실패한 장비는 희귀도 색으로 표시되는지. 다른 칩을 선택했을 때 이전 장비 그림이 남지 않는지
  - 자동 확인: 같은 장비의 그림만 고르고, 그림을 받아 줄여 보관하며 다른 주소의 그림은 받지 않는 것을 확인 / 그림이 없거나 실패했을 때 희귀도 색 표시, 칩을 바꿀 때 이전 그림이 남지 않는지는 화면에서 확인 (`takes art only from a matching non-unique base or identified unique name`, `TestItemThumbnail`, `TestThumbnailRejectsForeignHostAndRedirect`)
- [ ] 반지 한쪽의 그림을 먼저 본 뒤 반대쪽 그림을 불러오는 동안 좌·우 칩을 빠르게 전환. 이미 본 그림이 지체 없이 뜨는지, 비교 창을 닫았다 다시 열었을 때 현재 장비 그림만 보이는지 확인
  - 자동 확인: 한 번 받은 그림은 다시 받지 않고, 느린 그림이 다른 그림을 막지 않으며, 한쪽이 취소돼도 같은 그림 받기가 이어지는 것을 확인 / 칩을 빠르게 바꿀 때와 창을 다시 열 때 현재 장비 그림만 보이는지는 화면에서 확인 (`TestItemThumbnail`, `TestThumbnailSlowMissDoesNotBlockOtherIcons`, `TestThumbnailSharedFetchSurvivesOneCancellation`)
- [ ] PoB 0.20.0에서 해당 버전으로 저장한 빌드를 열고 옵션이 붙은 반지를 비교. 옵션 상세가 생략되어도 장착 전후 능력치가 나오는지 확인
- [ ] 긴 한글 옵션이 있는 장비를 50%·100%·175% 배율로 비교해 옵션과 능력치 변화를 가로 잘림 없이 읽을 수 있는지
- [ ] 같은 아이템을 PoB 화면에서 교체했을 때와 DPS·생명력·저항이 표시 자릿수까지 일치하는지
- [ ] PoB 폴더가 틀리면 비교 영역만 사유를 표시하고 시세는 그대로인지
  - 자동 확인: PoB 폴더가 틀리면 비교 요청만 ‘PoB 없음’ 사유가 되는 오류로 끝나는 것을 확인 / 비교 칸에 사유가 보이고 시세는 그대로인지는 화면에서 확인 (`TestWrongPoBFolderFailsOnlyTheComparison`)

## 3. 카카오 계정 기능
- [ ] 설정 → 계정에 카카오 POESESSID 입력·확인·삭제
  - 자동 확인: 거래소가 받아들인 POESESSID만 계정 이름과 함께 암호화해 저장하고, 형식이 틀리거나 거부되면 저장하지 않으며, 삭제하면 지워지는 것을 확인(가짜 카카오 서버) / 실제 카카오 거래소가 세션을 받아들이는지와 설정 화면은 실제 계정으로 확인 (`TestSessionRoundTripIsEncrypted`, `TestSessionRefusesOddValues`, `TestAccountSessionPersistenceAndReplacement`, `TestKakaoSessionIsKeptOnlyAfterTheSiteTakesItAndDeleted`)
- [ ] 라이브 검색 알림(Alt+M), 즉시구매 은신처 이동, 판매 내역
  - 자동 확인: 카카오 실시간 주소와 세션 사용, 새 매물을 한 번만 알림, 은신처 이동 요청과 한 번 거부 시 재시도, 판매 내역을 카카오판과 국제판으로 따로 보관하는 것을 확인(가짜 서버) / 실제 카카오 계정으로 알림·은신처 이동·판매 내역을 확인 (`TestKakaoLiveEndpoint`, `TestLiveSearchReportsNewListingsOnce`, `TestHideoutTravel`, `TestLegacyImportClearAndHostIsolation`)
- [ ] 카카오 계정만 연결해 필터 프로필의 공개 화면과 게시물에 카카오 계정 이름이 표시되는지. 다른 이름의 국제판 계정도 연결한 뒤 판본을 바꿔 각각 확인
  - 자동 확인: 카카오 계정만 연결하면 카카오 이름을, 두 계정을 연결하면 판본에 맞는 이름을 게시자로 쓰는 것을 확인 / 실제 카카오 계정 페이지에서 이름을 읽는지, 공개 화면·게시물에 보이는지는 실제 계정으로 확인 (`TestPublishAccountFollowsEdition`, `TestKakaoLinkAndLegacyPublishLookup`, `TestAccountBarName`)
- [ ] 라이브 검색으로 매물을 찾은 뒤 중지하면 목록과 건수가 남는지. 매물을 선택한 상태에서 판본을 전환하거나 계정을 바꾸면 목록과 건수가 비워지고, 같은 검색을 다시 켜면 새 계정의 결과만 표시되는지
  - 자동 확인: 중지해도 목록과 건수가 남고, 세션이 바뀌어 모두 멈추면 비워지며 다시 켜면 새 세션의 결과만 쌓이는 것을 확인 / 판본 전환·계정 변경 때 실제로 비워지는지와 선택한 매물 화면은 실제 계정으로 확인 (`TestLiveSearchSessionChangeDropsPriorResults`, `TestLiveSearchReportsNewListingsOnce`)
- [ ] 실행 중인 라이브 검색을 남기고 앱을 종료한 뒤, 재실행 후 10초 안에 같은 검색을 켰다가 중지하면 자동 복원 시간이 지나도 꺼져 있는지
  - 자동 확인: 종료할 때 켜져 있던 검색을 기억하고, 재실행 후 복원 대기(10초) 중에 중지하면 다시 켜지지 않는 것을 확인 / 대기 중에 검색을 켰다가 끄는 흐름은 거래소 연결이 필요해 실제 계정으로 확인 (`TestStartupRestoreHonorsStopDuringDelay`, `TestLiveSearchesAreRemembered`)
- [ ] 공개 프로필과 팔로우한 프로필을 각각 오프라인에서 삭제하면 오류와 함께 로컬 항목이 남고, 다시 연결해 삭제하면 공개 해제·팔로우 해제도 반영되는지
  - 자동 확인: 공개·팔로우 프로필 삭제가 서버 오류로 실패하면 오류를 돌려주고 로컬 항목을 남기며, 다시 삭제하면 공개 해제·팔로우 해제를 다시 요청하고 지우는 것을 확인(가짜 서버, 오프라인 대신 서버 오류로 시험) / 실제로 인터넷을 끊었을 때와 오류 문구 표시는 확인 필요 (`TestDeleteProfileRetriesRemoteRemoval`)
- [x] ✅ 팔로우한 프로필이 숨겨졌다가 같은 버전으로 다시 공개되면 다음 업데이트 확인 후 삭제 표시가 사라지는지
  - 자동 확인: 숨겨진 팔로우 프로필은 삭제 표시가 붙고, 같은 버전으로 다시 공개되면 다음 업데이트 확인에서 표시가 사라지는 것을 확인 (`TestFollowedVisibilityTransitions`)

## 4. 창고 가치
- [ ] 탭을 공개(가격 없이)로 두고 계정 이름 입력 → 탭 찾기 → 지금 기록
  - 자동 확인: 가격 조건 없이 조회하는 설정, 기록 저장·이력·삭제 계산은 테스트로 확인 / 실제 계정 이름으로 거래소에서 공개 탭을 찾고 기록하는 과정은 실제 계정으로 확인 (`TestPublicAndLegacyPriceHistoryScopes`, `TestListedValuesAndTabHistory`, `TestDeleteLatestStashRestoresDetailsAndRejectsStaleDelete`)
- [ ] 가격 없는 매물까지 잡히는지, 특수 탭(화폐·조각 등)이 잡히는지(안 잡히면 가격 메모 대체 옵션)
  - 자동 확인: 가격 조건 없는 조회와 '가격 메모 대체' 옵션 전환, 화폐 매물 값 계산은 테스트로 확인 / 거래소가 가격 없는 매물과 화폐·조각 탭을 실제로 돌려주는지는 실제 계정으로 확인 (`TestPublicAndLegacyPriceHistoryScopes`, `TestListedValuesAndTabHistory`)
- [ ] 창고를 열었을 때 비싼 칸 하이라이트 위치(일반·4배 탭)
  - 자동 확인: 일반·4배 탭에서 칸 위치(열·행·크기) 계산과 범위 밖 칸 제외는 테스트로 확인 / 실제 창고 화면에 표시가 정확히 겹치는지는 게임에서 확인 (`TestListedValuesAndTabHistory`)
- [ ] 화면 판독(Alt+T): 공개하지 않은 탭의 화폐 합계. 카드가 30초 뒤 사라지고, 그동안 화면을 다시 읽지 않는지
  - 자동 확인: 단축키 한 번에 화면을 한 번만 읽고, 카드가 30초 뒤 사라지며 그동안 다시 읽지 않는 것, 화폐 합계 계산은 테스트로 확인 / 실제 탭 화면의 아이콘·숫자 판독은 게임에서 확인 (`TestStashCardHidesAfter30SecondsWithoutAnotherRead`, `TestScreenReadsOnlyFromShortcuts`, `TestScreenStash`, `TestScreenSpecialStash`, `TestSpecialValue`)
- [ ] 거래 귓속말 카드에서 위치 표시 → 보관함 탭을 열고 Alt+T를 누를 때만 판매 칸 테두리가 나타나는지
  - 자동 확인: 위치 표시를 눌러도 바로 테두리가 뜨지 않고 Alt+T를 눌러야 해당 칸에 뜨며 카드를 닫으면 사라지는 것은 테스트로 확인 / 실제 보관함 화면에서 테두리가 판매 칸에 맞는지는 게임에서 확인 (`TestSaleCellShowsOnlyOnTheStashShortcut`, `TestSaleCell`, `TestTradeServiceSaleHighlight`)

## 5. 가이드
- [ ] 캠페인 지역 이동 시 한국어 지역명·노트 표시 (`KakaoClient.txt` 인식)
  - 자동 확인: 만든 KakaoClient.txt에서 현재 지역을 읽고 다음 지역으로 따라가며 한국어 지역명·노트를 내는 것은 테스트로 확인 / 실제 카카오 클라이언트 로그 형식과 화면 표시는 게임에서 확인 (`TestCampaignGuideFollowsTheKakaoLog`, `TestCampaignStatusFollowsTheArea`, `TestEveryLoggedAreaIsInTheGuide`)
- [ ] 엔드게임 맵 입장 시 맵 이름·바이옴·보스·저항 표시
  - 자동 확인: 로그의 맵 입장에서 한국어 맵 이름·바이옴·보스·필요 저항을 내는 것은 테스트로 확인 / 실제 맵 입장 로그와 화면 표시는 게임에서 확인 (`TestCampaignGuideFollowsTheKakaoLog`, `TestWaywardIsle`, `TestResists`)
- [ ] 인벤토리·창고·캐릭터 창을 열어도 가이드가 그대로 보이고(자동 숨김 없음), Alt+G로 끄고 켤 수 있는지
  - 자동 확인: Alt+G로 가이드를 끄고 켜는 것은 테스트로 확인(창이 열렸을 때 숨기는 코드는 없음) / 인벤토리·창고·캐릭터 창을 열었을 때 그대로 보이는지는 게임에서 확인 (`TestGuideShortcutTogglesTheBox`, `TestCampaignBoxNeedsTheOverlayAndItsSwitch`)
- [ ] 잘못 숨거나 숨지 않으면 그 화면을 F12 등으로 원본 해상도 스크린샷으로 저장해 이슈에 첨부(보정용. `PANELSCAN_SHOTS` 폴더에 `character-1.png`처럼 넣으면 `go test ./internal/invscan -run TestLocalPanels`로 바로 확인 가능)
  - 0.1.1 이후 안내 창 자동 숨김을 뺐으므로 확인하지 않아도 됨
- [ ] 16:10·21:9 화면, 창 모드, 게임 내 밝기를 바꾼 상태에서도 위 감지가 되는지
  - 안내 창 자동 숨김을 뺐으므로 확인하지 않아도 됨(위 항목과 같음)
- [ ] 지역 지형도: 트래커에서 "지역 지형도 표시"를 켜고 클리어펠(G1_2)에 들어가면 안내 창 제목 아래 그림이 나오는지, 손잡이의 ◀ ▶로 넘어가고 "지형"으로 숨겨지는지
  - 자동 확인: 클리어펠(G1_2)에서 그림 목록, ◀ ▶로 넘기기(처음↔끝 순환), "지형"으로 켜고 끄기, 그림을 켜면 창이 커지는 것은 테스트로 확인 / 그림이 제목 아래 실제로 보이는지는 화면에서 확인 (`TestCampaignLayoutStepsAndSizesTheBox`, `TestCampaignLayoutButtonOpensKoreanPoE2DB`, `TestLayoutOf`)
- [ ] 그림을 켠 안내 창이 화면 아래로 넘치지 않는지(1080p·1440p, 기본 위치와 옮긴 위치), 그림 위를 클릭하면 게임으로 전달되는지
  - 자동 확인: 옮긴 위치에서 창이 화면 아래 끝을 넘지 않는 계산과 안내 창이 클릭 통과 창으로 정의된 것은 테스트로 확인 / 1080p·1440p 기본 위치에서 넘치는지, 그림 위 클릭이 실제로 게임에 가는지는 게임에서 확인 (`TestBoxReachesTheLowerEdge`, `TestBoxRegistry`)
- [ ] 지형도 그림이 실제 지역 배치와 맞는지(입구 미니맵 단서로 고른 그림), 1.0에서 바뀐 지역이 있는지
- [ ] 마을·그림 없는 지역·엔드게임 맵에서 손잡이의 "지형 ↗"이 PoE2DB 한국어 페이지를 여는지
  - 자동 확인: 마을·그림 없는 지역·엔드게임 맵에서 "지형 ↗"이 PoE2DB 한국어(/kr/) 주소를 여는 것은 테스트로 확인 / 실제 브라우저가 열리는지는 PC에서 확인 (`TestCampaignLayoutButtonOpensKoreanPoE2DB`, `TestCampaignLayoutFollowsTheArea`)
- [ ] 귓속말을 하나 받아서 로그에 찍히는 형식 확인(한국어 귓속말 패턴 미확인, 6절 참고)

## 6. 거래 귓속말 패널
설정 → 게임 채팅 명령어 단축키 페이지의 "거래 귓속말" 카드에서 켭니다. 기본 표시값은 추정치입니다(받은 귓속말 `@From`·`@수신`·`@보낸 사람`·`@발신인`, 보낸 귓속말 `@To`·`@발신`·`@받는 사람`·`@수신인`).
- [ ] 다른 계정(또는 친구)에게 귓속말을 받고 보내서 `logs\KakaoClient.txt`에 찍히는 받은·보낸 귓속말 앞 표시를 기록. 예: `[INFO Client 1234] @??? 이름: 내용`
- [ ] 기록한 표시가 기본값과 다르면 설정의 "받은/보낸 귓속말 표시"를 고치고, 기본값 수정을 위해 이슈로 남기기(`internal/overlay/tradewhisper.go`의 `DefaultIncomingWhisperPrefixes`·`DefaultOutgoingWhisperPrefixes`)
  - 자동 확인: 설정의 받은/보낸 표시를 고치면 그 표시의 귓속말을 바로 인식하는 것은 테스트로 확인 / 실제 표시를 기록하고 이슈로 남기는 일은 사람이 해야 함 (`TestKakaoLogTradeWhisperBecomesACard`, `TestParseWhisperLine`, `TestTradeWhisperSettingsNormalize`)
- [ ] 거래소에서 내 매물의 귓속말 복사 → 다른 계정으로 보냈을 때 카드가 뜨는지(아이템, 가격·화폐 아이콘, 필터 단위 환산값, 탭, 위치, 시간)
  - 자동 확인: 만든 로그의 한국어 구매 귓속말이 아이템·가격·화폐 이름·필터 단위 환산값·탭·위치·시간을 가진 카드가 되는 것은 테스트로 확인 / 거래소에서 복사한 실제 귓속말과 카드 모양(화폐 아이콘)은 게임·화면에서 확인 (`TestKakaoLogTradeWhisperBecomesACard`, `TestParseTradeWhisperFromTheTradeSite`, `TestWhisperValueInTheFilterUnit`, `TestTradeWhisperCardsNewestFirstOnePerItem`)
- [ ] 내가 보낸 구매 귓속말은 카드로 뜨지 않는지
  - 자동 확인: 보낸 귓속말 표시(@발신 등)로 찍힌 줄은 카드가 되지 않는 것은 테스트로 확인 / 실제 게임이 보낸 귓속말에 붙이는 표시는 게임에서 확인 (`TestKakaoLogTradeWhisperBecomesACard`, `TestTradeWhisperArrivedSkipsSentAndOff`, `TestParseWhisperLine`)
- [ ] 설정의 "알 수 없는 표시" 안내가 뜨면 그 표시를 기록
  - 자동 확인: 어느 목록에도 없는 표시의 구매 귓속말을 '알 수 없는 표시'로 넘기는 것은 테스트로 확인 / 설정 화면의 안내 표시와 실제 표시 기록은 화면·게임에서 확인 (`TestUnknownWhisperPrefix`, `TestWhispersReportNewWhispers`, `TestTradeServiceSaleHighlight`, `TestKakaoLogTradeWhisperBecomesACard`)
- [ ] 초대·거래 요청·은신처 방문·판매 완료 답장·대기 요청 답장·추방 버튼이 게임 채팅에 맞는 명령을 입력하는지(`/invite`, `/tradewith`, `/hideout`, `/kick` 이름)
  - 자동 확인: 각 버튼이 /invite·/tradewith·/hideout·/kick 이름과 판매 완료·대기 답장을 만들어 입력으로 보내는 것은 테스트로 확인 / 게임 채팅에 실제로 입력되는지는 게임에서 확인 (`TestTradeWhisperCommand`, `TestWhisperCardButtonsTypeTheirCommands`)
- [ ] 버튼을 눌러도 게임 포커스가 유지되는지, 카드 바깥 클릭은 게임으로 가는지
- [ ] 자동 숨김 시간, 위치(모서리), 알림음, "샘플 카드 보기"
  - 자동 확인: 자동 숨김 시간, 모서리 위치 계산, 샘플 카드(버튼이 아무것도 보내지 않음)는 테스트로 확인 / 알림음과 화면 위치·모양은 게임에서 확인 (`TestWhisperCardHidesAfterItsTime`, `TestWhisperCardButtonsTypeTheirCommands`, `TestTradeWhisperRectGrowsWithCards`, `TestTradeWhisperSettingsNormalize`)
- [ ] 한국어 귓속말 앞 표시가 확인되면 `docs/ko/feature-parity.md`의 미확인 표기도 정리

## 7. 기타
- [ ] AI에게 묻기(Alt+V): 클립보드 복사, Claude Code·Codex 창 열기
  - 자동 확인: 질문 내용 구성(개인정보 제외, 길이 제한)과 Claude Code·Codex 실행 명령 찾기는 테스트로 확인 / 클립보드 복사와 창이 실제로 열리는지는 PC에서 확인 (`TestAIContextPrivacyAndLength`, `TestAIWindowsCLI`)
- [ ] 설정 → AI 연결에서 질문을 클립보드에 복사하고, 설치한 CLI를 선택해 질문 창 열기. 외부 AI에서 데이터를 읽으려면 Codex 연결 또는 Claude Code 연결을 누르고 해당 CLI의 새 대화에서 `price_check`로 최근 가격표를 조회
  - 자동 확인: price_check 등 도구가 최근 가격표를 돌려주는 것과 CLI 찾기는 테스트로 확인 / 실제 CLI 연결 등록과 새 대화에서의 조회는 CLI가 설치된 PC에서 확인 (`TestMCPToolSurface`, `TestAIWindowsCLI`)
- [ ] 난독화한 Windows 빌드에서 패치노트의 영어 이미지 OCR 결과가 나오는지 확인
- [ ] 경제 탭: 현재 리그 시세, 차트
  - 자동 확인: 현재 리그 고르기와 시세·변동률·타일 계산은 테스트로 확인 / 실제 poe2scout 자료와 차트 모양은 화면에서 확인 (`TestAppLeague`, `TestViewMarketStrength`, `TestViewMarketFilterAndTiles`, `TestMarketFromPagesAlignsOnLatestTrade`)
- [ ] 경제 탭 → 순위 달력에서 서로 다른 UTC 날짜를 선택하고, 선택한 날짜의 거래액 순위와 분류별 점유율이 함께 바뀌는지 확인
  - 자동 확인: 날짜를 바꾸면 거래액 순위와 분류별 점유율이 함께 바뀌는 계산은 테스트로 확인 / 달력 선택이 화면에 반영되는지는 화면에서 확인 (`the ranking calendar: another UTC day changes the category ranking and the item shares together`, `daily ranks use market and category denominators, including a pooled seven-day baseline`)
- [ ] 분류 두 개를 번갈아 선택해 각 품목의 점유율이 해당 분류의 거래액을 기준으로 계산되는지 확인. 일부 분류를 불러오지 못했을 때 집계 범위 안내도 확인
  - 자동 확인: 품목 점유율이 그 분류의 거래액 기준인 것과, 못 불러온 분류가 빠지고 집계 범위 숫자가 줄어드는 것은 테스트로 확인 / 분류 선택과 안내 문구 표시는 화면에서 확인 (`the ranking calendar: another UTC day changes the category ranking and the item shares together`, `a category fetched only in part, ending before the chosen day, is left out and counted as missing`, `daily ranks use market and category denominators, including a pooled seven-day baseline`)
- [ ] 주간 요약의 기간·거래액 상위 분류와 품목을 같은 기간의 수치와 대조. 신성한 오브 환율 자료가 부족한 기간과 UI 언어 5종에서 문구 확인
  - 자동 확인: 주간 기간·상위 분류·품목 계산과 신성한 오브 환율 자료가 부족하면 비교를 빼는 것은 테스트로 확인 / 실제 수치 대조와 UI 언어 5종 문구는 화면에서 확인 (`week uses only the selected seven UTC days and ranks accumulated item turnover`, `foreign exchange comparison needs both dates and two positive endpoint prices`)
- [ ] 전날 의식 거래액이 100엑잘티드, 마지막 날 화폐 거래액이 10엑잘티드인 자료에서 두 분류를 모두 마지막 날 조회한 경우 주간 1위가 의식인지 확인. 의식의 마지막 조회가 전날이면 해당 분류의 집계 범위도 확인
  - 자동 확인: 전날 의식 100, 마지막 날 화폐 10인 자료에서 주간 1위가 의식이고, 마지막 조회가 전날인 분류는 집계 범위에서 빠지는 계산은 테스트로 확인 / 화면에 1위와 집계 범위가 그대로 보이는지는 화면에서 확인 (`a successful fetch covers zero-trade days after the last trade, up to its own UTC date`)
- [ ] 분류 목록의 중간 페이지가 비어 있고 다음 페이지가 남아 있는 자료로 거래 지도와 순위 달력을 열어 일부만 집계됐다는 안내 확인
  - 자동 확인: 중간 페이지가 비면 일부만 집계됐다고 표시하는 값과 순위 계산에서 빠지는 것은 테스트로 확인 / 거래 지도·순위 달력의 안내 문구 표시는 화면에서 확인 (`TestFetchMarketEmptyIntermediatePage`, `a category fetched only in part, ending before the chosen day, is left out and counted as missing`)
- [ ] 일별 이력이 400일보다 긴 리그에서 타임라인과 주 선택기를 열어 조회 범위보다 오래된 기록이 있다는 안내 확인
  - 자동 확인: 400일을 요청하고 더 오래된 기록이 있다는 표시가 저장본에서도 타임라인까지 전달되는 것은 테스트로 확인 / 타임라인·주 선택기의 안내 문구는 화면에서 확인 (`TestTimelineOfALeagueLongerThan400Days`, `TestTimelineReportsOlderDailyHistory`)
- [ ] 리그 타임라인에서 첫 주와 최신 주를 차례로 골라 날짜 범위와 주요 화폐의 주간 요약이 함께 바뀌는지 확인
  - 자동 확인: 주어진 기간의 주간 요약 계산은 테스트로 확인 / 몇 번째 주를 고르면 어떤 날짜 범위가 되는지는 화면 코드 안에만 있어 화면에서 확인 (`week uses only the selected seven UTC days and ranks accumulated item turnover`, `foreign exchange comparison needs both dates and two positive endpoint prices`)
- [ ] 패치노트 탭: 1.0.0 한국어판, 상향·하향 필터
  - 자동 확인: 1.0.0 한국어판을 목록 맨 위로 묶는 것과 상향·하향 분류는 테스트로 확인 / 실제 사이트 자료와 필터 화면은 화면에서 확인 (`TestMergeEntries`, `TestClassify`, `TestFetcherCache`)
- [ ] 패치노트 탭에서 1.0.0 한국어판과 영어판을 각각 열고 듀얼리스트의 나이트(2장)·마스터 앳 암즈(5장), 쉐도우의 어쌔신(2장)·인필트레이터(2장) 그림 아래 한글 이름을 대조
  - 자동 확인: 한국어판 1.0.0 그림 네 묶음에 한글 직업 이름이 붙는 것은 테스트로 확인 / 영어판에서 열었을 때 이름과 실제 그림 대조는 화면에서 확인 (`TestCommunityPatchImages`)
- [ ] 그림 없이 저장한 구버전 패치노트를 업데이트 후 오프라인에서 열어 기존 문장을 확인. 다시 연결해 같은 노트를 열면 그림이 나타나고, 이후 오프라인으로 다시 열어도 그림 항목이 남는지 확인
  - 자동 확인: 구버전 저장본을 오프라인에서 기존 문장으로 열고, 연결되면 그림 항목을 한 번 받아 저장하고, 재시작 뒤 오프라인에서도 그림 항목이 남는 것은 테스트로 확인 / 그림이 실제로 화면에 그려지는지만 화면에서 확인 (`TestLegacyDocKeepsItsPicturesOfflineAfterTheRefresh`, `TestFreshLegacyDocRefreshesOnceAndKeepsOfflineText`)
- [ ] 이전 패치의 영어 인포그래픽에서 **영문 읽기 · 게임 용어 한글로 보기**를 누르고 용어집에 있는 표현, 용어집에 없는 영어 단어, 숫자가 각각 어떻게 표시되는지 원본과 대조. 영어 OCR이 없는 Windows에서도 나머지 패치노트를 읽을 수 있는지 확인
  - 자동 확인: 용어집 표현은 한글로, 없는 영어 단어와 숫자는 그대로 두는 것, 영어 OCR이 없으면 그 그림만 안내를 내는 것은 테스트로 확인 / 실제 인포그래픽 원본 대조와 나머지 패치노트 읽기는 화면에서 확인 (`TestPatchImageGlossary`, `TestReadPatchImageWindowsOCR`)
- [ ] 빌드 가이드: PoB 코드 불러오기, 단계 제안, 정규식을 게임 검색창에 붙여 넣었을 때 동작
  - 자동 확인: PoB 코드 읽기, 레벨별 단계 제안, 정규식 내용·250자 제한·특수문자 처리는 테스트로 확인 / 게임 검색창에 붙여 넣었을 때 동작은 게임에서 확인 (`TestDecodePoBCode`, `TestParseBuildVariants`, `TestLevelRange`, `TestMatchVariant`, `TestBuildShopRegex`)
- [ ] 제작 시뮬레이터: 한국어 옵션, 한국어 아이템 붙여넣기
  - 자동 확인: 한국어 옵션 표시와 한국어 아이템 복사본 읽기는 테스트로 확인 / 실제 카카오 클라이언트에서 복사한 아이템은 게임에서 확인 (`the window shows Korean with Korean texts loaded and English without`, `a Korean client copy matches by its Korean affix name and Korean lines`, `every modifier row has a Korean text or is a listed gap`)
- [x] ✅ 게임에서 필터를 고른 뒤 앱을 재시작하고 시세를 새로 고쳐도 필터 파일의 수정 시간이 그대로인지 확인
  - 자동 확인: 게임 설정에서 필터를 고른 상태로 시세 새로 고침과 재시작 뒤 새로 고침을 해도 필터 파일과 원본의 수정 시간이 그대로인 것을 테스트로 확인(필터를 쓰는 곳은 '나만의 필터 만들기'뿐) (`TestPersonalFilterStartsFromTheOriginalAndRestartsLeaveFilesAlone`, `TestCreatePersonalFilterOnlyOnRequest`)
- [ ] 일반에서 게임의 로컬 필터 또는 구독 필터 이름을 확인. ‘나만의 필터 만들기’를 눌렀을 때 별도 파일이 저장되고, 게임에서 그 결과를 선택한 다음 다시 만들어도 기존 원본을 계속 읽는지 확인
  - 자동 확인: 로컬·구독 필터 이름 확인, 별도 파일 저장, 결과를 고른 뒤 다시 만들어도 원본을 읽는 것은 테스트로 확인 / 게임이 만든 파일을 실제로 불러오는지와 화면의 이름 표시는 게임에서 확인 (`TestPersonalFilterStartsFromTheOriginalAndRestartsLeaveFilesAlone`, `TestSelectedGameFilterGoesBackToTheOriginal`, `TestLegacyGeneratedSelectionKeepsOriginalAndRefreshesBase`)

## 8. 의식 헌정품 시세·특수 보관함 탭 (실제 화면 보정 필요)
측정값은 poe2pricer의 2560×1440 기준값을 높이에 맞춰 늘리거나 줄인 것으로, 카카오게임즈판에서는 아직 확인하지 않았습니다. 맞지 않으면 화면 캡처(가능하면 1080·1440·2160 높이)와 함께 이슈로 남겨 주세요.
- [ ] 의식 헌정품 창을 열고 Alt+R: 칸 테두리·가격 라벨이 각 칸에 정확히 겹치는지(키보드 UI, 컨트롤러 UI 각각). 못 찾으면 "의식 헌정품 창을 찾지 못했습니다"가 뜨는지
  - 자동 확인: 키보드·컨트롤러 UI 두 위치의 의식 격자 찾기와, 창이 없으면 '찾지 못했습니다'를 내는 것은 테스트로 확인 / 테두리·라벨이 실제 칸에 정확히 겹치는지는 게임에서 확인 (`TestDetectRitualGrid`, `TestScreenRitual`, `TestRitualWithoutTheWindowSaysSo`)
- [ ] 징조·화폐·에센스 칸의 아이템과 중첩 개수가 맞는지, 장비·고유 아이템 칸에는 라벨이 붙지 않는지
  - 자동 확인: 칸별 값·중첩 개수 반영과 장비 칸에 라벨을 붙이지 않는 계산은 테스트로 확인 / 실제 징조·화폐·에센스 아이콘 판독은 게임에서 확인 (`TestRitualValueRanksByTribute`, `TestMatcherAgrees`)
- [ ] 아이템에 마우스를 올리고 Alt+R: 한국어 툴팁의 공물 점수 비용 줄 표기를 기록(예: `공물 점수 비용: 1,250`)하고 비용·순위가 맞는지. 보류 비용 줄의 실제 표기도 기록(현재 `보류` 단어로 구분)
  - 자동 확인: '공물 점수 비용'·'보류' 줄 읽기와 비용·순위 계산은 테스트로 확인 / 실제 한국어 툴팁 표기 기록은 게임에서 확인 (`TestParseRitualTooltipKorean`, `TestParseRitualTooltipEnglish`, `TestLineNumber`, `TestRankRitual`)
- [ ] 창 아래쪽 보유 공물 점수가 읽히는지(현재 격자 아래에서 `공물` 단어와 숫자가 있는 줄을 찾음). 표기가 다르면 기록
  - 자동 확인: 격자 아래 '공물' 단어와 숫자 줄에서 보유 점수를 읽는 것은 테스트로 확인 / 실제 표기와 OCR 결과는 게임에서 확인 (`TestParseRitualTribute`)
- [ ] Windows 한국어 OCR을 제거한 PC에서 안내 문구가 뜨는지, 가격 표시는 그대로 되는지
  - 자동 확인: 툴팁을 못 읽어도 가격·순위 표시는 계산되는 것은 테스트로 확인 / 한국어 OCR이 없는 PC의 안내 문구는 그런 PC에서 확인(OCR 설치 여부 확인이 직접 호출이라 테스트로 바꿀 수 없음) (`TestRitualValueRanksByTribute`)
- [ ] 다시 Alt+R·클릭·Esc로 닫히는지, 45초 뒤 자동으로 닫히는지
  - 자동 확인: Alt+R을 다시 누르면 닫히고 45초가 지나면 닫히는 것은 테스트로 확인 / 클릭·Esc로 닫히는지는 실제 입력이 필요해 게임에서 확인 (`TestRitualPricesCloseOnTheShortcutAndAfter45Seconds`, `TestRitualHotkeyDefault`)
- [ ] 보관함의 화폐·에센스·환영·균열·의식·심연·탐험·서판·룬·영혼 핵·우상 탭을 열고 Alt+T: 탭 이름, 칸별 가치 라벨 위치, 합계. 보관함 폴더 안의 탭(47px 아래)과 컨트롤러 UI도 확인
  - 자동 확인: 13종 특수 탭 찾기(폴더 안 탭·컨트롤러 UI 포함), 칸 위치, 합계 계산은 만든 그림으로 테스트 확인 / 실제 탭 화면의 라벨 위치와 탭 이름은 게임에서 확인 (`TestReadSpecialTabFindsTheTab`, `TestSpecialTableLoads`, `TestSpecialValue`, `TestScreenSpecialStash`)
- [ ] 비어 있는 칸(회색 윤곽)에 라벨이 붙지 않는지, 마우스를 올린 칸(툴팁으로 가려진 칸)의 값이 틀리지 않는지
  - 자동 확인: 회색 윤곽만 있는 빈 칸을 채워진 칸으로 보지 않는 것은 테스트로 확인 / 툴팁에 가려진 칸의 값은 게임에서 확인 (`TestSlotFilled`, `TestSlotFilledAtEveryHeight`)
- [ ] 중첩 개수가 큰 칸(예: 1,000개 이상)의 숫자를 제대로 읽는지(일반 탭과 같은 숫자 판독 사용)
  - 자동 확인: 특수 탭에서도 일반 탭과 같은 숫자 판독으로 1,000 이상 중첩 개수를 읽는 것은 테스트로 확인 / 실제 게임 글꼴 화면에서의 판독은 게임에서 확인 (`TestReadMarksReadsTheFontsOwnFigures`, `TestSpecialTabAt2160ReadsLargeStacks`)
- [ ] 탭 판별 임계값(`invscan.AgreeMin` 0.62)과 채워진 칸 판정(파란 바탕 비율 0.05, 밝기 130)이 1080·1440·2160에서 맞는지. 다른 탭(일반 탭·상인 창)을 특수 탭으로 잘못 읽지 않는지
  - 자동 확인: 판별 규칙과 채워진 칸 기준이 1080·1440·2160 만든 그림에서 맞고, 한 가지 화폐로 가득 찬 일반 탭을 특수 탭으로 읽지 않는 것은 테스트로 확인 / 실제 화면에서 임계값(0.62 등)이 맞는지와 상인 창은 게임에서 확인 (`TestSpecialAccepted`, `TestReadSpecialTabRefusesOtherPictures`, `TestNormalTabIsNotASpecialTab`, `TestSlotFilledAtEveryHeight`)
