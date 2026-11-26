# Athena Go 重構工作項目與驗收條件

依 [已確認的重構規劃](REFACTORING.md) Q1–Q38。基準 `c6f4699eb5ecc2780fffe54a7bfed3efe13edcfc`，實作開始時重新確認整合分支與最新 SHA。以下 R 編號是規劃識別碼，不是 GitLab issue 編號；轉入 GitLab 時建立對應關聯，不重複現有 #4–#10 工作範圍。

目前狀態（2026-11-26）：R01–R29 已合併至整合分支，R30 待個別發布授權。以下建立時的狀態與相依規格為歷史紀錄，最新實作證據見 [整合驗收紀錄](INTEGRATED-VALIDATION.md)。

## GitLab 工作追蹤

M1 已建立 [GitLab milestone](https://gitlab.atcity.org/yrchen/Athena/-/milestones/1)，承接既有規劃 [#2](https://gitlab.atcity.org/yrchen/Athena/-/issues/2)。整合 [!4](https://gitlab.atcity.org/yrchen/Athena/-/merge_requests/4) 與 Docker [!5](https://gitlab.atcity.org/yrchen/Athena/-/merge_requests/5) 仍為 Draft；2026-11-25 核對 SHA 分別為 `878731a561a01bd7e083595ec49494a2777b39fc` 與 `c6f4699eb5ecc2780fffe54a7bfed3efe13edcfc`。

| 規劃識別碼 | GitLab Issue | 狀態（建立時） |
|---|---|---|
| R01 | [#11 M1 R01：固定既有功能基準及測試矩陣](https://gitlab.atcity.org/yrchen/Athena/-/issues/11) | 待執行 |
| R02 | [#12 M1 R02：抽離 encoding、terminal 純邏輯](https://gitlab.atcity.org/yrchen/Athena/-/issues/12) | 待執行 |
| R03 | [#13 M1 R03：抽離 SQLite migration、讀寫實作及核心契約](https://gitlab.atcity.org/yrchen/Athena/-/issues/13) | 待執行 |
| R04 | [#14 M1 R04：逐一抽離 identity、board/article、mail 與管理及 legacy 操作](https://gitlab.atcity.org/yrchen/Athena/-/issues/14) | 待執行 |
| R05 | [#15 M1 R05：Transport 分離、app 組裝及 cmd/athena 入口](https://gitlab.atcity.org/yrchen/Athena/-/issues/15) | 待執行 |
| R06 | [#16 M1 R06：容器及跨介面回歸驗收](https://gitlab.atcity.org/yrchen/Athena/-/issues/16) | 待執行 |
| FIX-TELNET-VISIBILITY | [#17 M1 修正：Telnet 已開文章的可見性一致性](https://gitlab.atcity.org/yrchen/Athena/-/issues/17) | 待執行 |
| FIX-ANSI-STATE | [#18 M1 修正：終端 ANSI 狀態管理](https://gitlab.atcity.org/yrchen/Athena/-/issues/18) | 待執行 |

O01–O04 為跨階段維運條件，M1 先納入各 R 項目的適用驗收，避免重複既有 #6、#10 的工作。M2 已建立下列對應議題，M3–M8 已建立下列對應議題。

## 相依關係與階段

```mermaid
flowchart LR
    M1[ M1 模組化 ] --> M2[ M2 核心模型 ]
    M2 --> M3[ M3 終端 ]
    M3 --> M4[ M4 Web 閱讀 ]
    M4 --> M5[ M5 Web 會員 ]
    M5 --> M6[ M6 精華及遷移 ]
    M6 --> M7[ M7 即時服務 ]
    M7 --> M8[ M8 正式版本 ]
    M1 -.-> OPS[持續 Docker / CI / 文件]
    OPS -.-> M8
```

按已確認的里程碑順序交付；各工作項目另列實際相依。尚未完成的上游修正或舊站備份驗收不能被視為已通過。

## M1：既有程式模組化與回歸

| ID | 工作範圍 | 相依 | 驗收 |
|---|---|---|---|
| R01 | 固定既有功能基準及測試矩陣 | 無 | 現行 Go build/test/race/vet 與 Docker smoke；記錄待修問題、資料庫版本及實際 SHA |
| R02 | 抽離 encoding、terminal 純邏輯 | R01 | Big5/UTF-8、ANSI、全半形、80×24、按鍵既有測試維持；不把網路依賴帶入純邏輯 |
| R03 | 抽離 SQLite migration、讀寫實作及核心契約 | R01 | 既有資料庫不重建，各 migration、交易、權限與資料持久性測試通過；領域不依賴 SQLite |
| R04 | 逐一抽離 identity、board/article、mail 與管理及 legacy 操作 | R03 | 每個領域保留原有功能與交易規則；各介面無直接資料庫寫入 |
| R05 | Transport 分離、app 組裝及 cmd/athena 入口 | R02–R04 | Telnet、SSH、Web、管理 CLI 行為等價，更新 Dockerfile、文件、CI；無循環 import |
| R06 | 容器及跨介面回歸驗收 | R05 | 合成資料測試文章、帳號、信件、備份與重建後保留資料及 SSH 金鑰；逐項記錄失敗 |

既有整合分支記錄的 Telnet 文章可見性快取與 ANSI 狀態擴張問題須另立修正項目；先建立重現測試再修正，不將它們混入純搬移。公開服務正式驗收前確認已修正，不把既有 PASS 視為問題已解決。

## M2：核心資料模型及權限

M2 已建立 [GitLab milestone](https://gitlab.atcity.org/yrchen/Athena/-/milestones/2)，R07–R10 分別為 [R07 #19](https://gitlab.atcity.org/yrchen/Athena/-/issues/19)、[R08 #20](https://gitlab.atcity.org/yrchen/Athena/-/issues/20)、[R09 #21](https://gitlab.atcity.org/yrchen/Athena/-/issues/21)、[R10 #22](https://gitlab.atcity.org/yrchen/Athena/-/issues/22)。M1 合併至整合分支的基準為 8e822e63eec62466e37ea551683d9e0c5988b504。

| ID | 工作範圍 | 相依 | 驗收 |
|---|---|---|---|
| R07 | 看板名稱、標題、分類、說明、狀態、永久 ID | M1 | 現有 ID 及資料保留；改名不破壞文章連結；分類可查詢 |
| R08 | 站台及看板權限、管理角色 | R07 | 訪客、會員、板主、站務、系統管理員權限矩陣；多看板板主範圍、跨介面相同可見性 |
| R09 | 文章永久 ID、回覆、推文及評價 | R07–R08 | 原文、回覆及推文關係明確；推文不改動原文；既有文章 ID 及舊資料可升級 |
| R10 | 邏輯刪除、復原、稽核與明確清理規則 | R08–R09 | 隱藏/刪除後各公開介面不再提供內容，管理紀錄與復原可驗證；永久清理另有明確授權與保存規則 |

## M3：終端操作

GitLab [milestone 3](https://gitlab.atcity.org/yrchen/Athena/-/milestones/3)，[R11 #23](https://gitlab.atcity.org/yrchen/Athena/-/issues/23)、[R12 #24](https://gitlab.atcity.org/yrchen/Athena/-/issues/24)。

| ID | 工作範圍 | 相依 | 驗收 |
|---|---|---|---|
| R11 | 共用選單、分類、文章列表、快捷鍵及分頁 | M2 | Telnet 與 SSH 共用呈現規則；Telnet 全程唯讀，SSH 保留認證寫入 |
| R12 | 80×24 與其他尺寸、ANSI 及中文字寬 | R11 | Big5/UTF-8 合成文章、終端 resize、全半形及跨頁狀態一致；無既有排版退化 |

## M4：Web 公開閱讀

GitLab [milestone 4](https://gitlab.atcity.org/yrchen/Athena/-/milestones/4)，[R13 #25](https://gitlab.atcity.org/yrchen/Athena/-/issues/25)、[R14 #26](https://gitlab.atcity.org/yrchen/Athena/-/issues/26)、[R15 #27](https://gitlab.atcity.org/yrchen/Athena/-/issues/27)、[R16 #28](https://gitlab.atcity.org/yrchen/Athena/-/issues/28)。

| ID | 工作範圍 | 相依 | 驗收 |
|---|---|---|---|
| R13 | 原生 HTML 模板及 Athena 自有視覺設計 | M3 | 公開看板、文章、導覽、手機及鍵盤基本操作；不複製 PTT 視覺資產 |
| R14 | ANSI 渲染、文章資訊、可點連結與推文呈現 | R13, R09 | 色彩、換行、中文、原文與推文區隔；使用者內容不可成為可執行 HTML |
| R15 | 有界分頁及穩定永久連結 | R13, R07 | 穩定排序、空結果與邊界頁、既有 ID URL 持續可用 |
| R16 | 終端與 Web 共用搜尋 | R15 | 看板、標題、作者、內文、日期檢索；結果只含當前允許讀取的內容，以合成繁中資料驗證 |

## M5：Web 會員及個人閱讀

GitLab [milestone 5](https://gitlab.atcity.org/yrchen/Athena/-/milestones/5)，[R17 #29](https://gitlab.atcity.org/yrchen/Athena/-/issues/29)、[R18 #30](https://gitlab.atcity.org/yrchen/Athena/-/issues/30)、[R19 #31](https://gitlab.atcity.org/yrchen/Athena/-/issues/31)、[R20 #32](https://gitlab.atcity.org/yrchen/Athena/-/issues/32)。

| ID | 工作範圍 | 相依 | 驗收 |
|---|---|---|---|
| R17 | Web 會員登入及工作階段 | M4, R08 | 與 SSH 共用帳號及權限規則，登入登出、撤銷、工作階段保護、訪客閱讀不受影響 |
| R18 | Web 發文、回覆、推文及站內信 | R17, R09 | 走共用領域操作，驗證授權、內容與資料一致性；Telnet 仍唯讀 |
| R19 | 我的最愛、收藏、已讀與閱讀進度 | R17 | SSH/Web 以同會員讀取相同狀態，不把私有資料呈現給其他人 |
| R20 | Web 板主與站務管理 | R17, R10 | 權限範圍與稽核一致，不繞過核心；管理操作結果同步反映至公開介面 |

## M6：精華區與舊站遷移

GitLab [milestone 6](https://gitlab.atcity.org/yrchen/Athena/-/milestones/6)，[R21 #33](https://gitlab.atcity.org/yrchen/Athena/-/issues/33)、[R22 #34](https://gitlab.atcity.org/yrchen/Athena/-/issues/34)、[R23 #35](https://gitlab.atcity.org/yrchen/Athena/-/issues/35)、[R24 #36](https://gitlab.atcity.org/yrchen/Athena/-/issues/36)。

| ID | 工作範圍 | 相依 | 驗收 |
|---|---|---|---|
| R21 | 樹狀精華區與文章收錄 | M5 | 分類、收錄、板主維護、閱讀權限；來源文章變更與精華呈現規則另以案例定案 |
| R22 | 公開看板文章及看板設定／分類／精華匯入 | R21, R07 | 依授權唯讀備份、版型確認、預檢、來源對照及去重；合成資料先驗證，真實備份另驗收 |
| R23 | 會員遷移 | R22 | 身分對應、帳號衝突與認證過渡另定；不公開原始憑證或個人資料 |
| R24 | 私信、個人設定及其他歷史資料 | R23 | 各類資料分開授權、版型確認、範圍檢查與結果核對；非首版必要歷史功能另排優先級 |

R22 可承接既有公開看板匯入 #7，未取得授權備份時先完成合成資料測試，不宣稱真實遷移完成。

## M7：在線與即時通訊

GitLab [milestone 7](https://gitlab.atcity.org/yrchen/Athena/-/milestones/7)，[R25 #37](https://gitlab.atcity.org/yrchen/Athena/-/issues/37)、[R26 #38](https://gitlab.atcity.org/yrchen/Athena/-/issues/38)、[R27 #39](https://gitlab.atcity.org/yrchen/Athena/-/issues/39)。

| ID | 工作範圍 | 相依 | 驗收 |
|---|---|---|---|
| R25 | Presence 工作階段及在線狀態 | M6 | 多重連線、正常登出及斷線後狀態一致，按權限顯示 |
| R26 | 水球、私談、聊天室 | R25 | SSH/Web 共用規則，訊息隔離、斷線行為與必要管理規則可驗證，與站內信區隔 |
| R27 | 瀏覽器 BBS 終端 | R25, R12, R17 | 加密連線、會員認證、終端輸入與尺寸設定；Telnet 唯讀性維持 |

## M8：對外整合與正式交付

GitLab [milestone 8](https://gitlab.atcity.org/yrchen/Athena/-/milestones/8)，[R28 #40](https://gitlab.atcity.org/yrchen/Athena/-/issues/40)、[R29 #41](https://gitlab.atcity.org/yrchen/Athena/-/issues/41)、[R30 #42](https://gitlab.atcity.org/yrchen/Athena/-/issues/42)。

| ID | 工作範圍 | 相依 | 驗收 |
|---|---|---|---|
| R28 | Atom/RSS、公開唯讀 API | M7, R15 | 穩定連結、分頁及公開可見性一致；不開放未核准的內部寫入操作 |
| R29 | 發布候選版及維運演練 | R28, O01–O04 | 雙架構映像、完整回歸、備份還原、健康檢查、正常關閉、HTTPS 反向代理操作文件；記錄版本與未驗證項目 |
| R30 | 正式版本發布 | R29 | 已通過驗收且獲個別發布/部署授權；版本、映像、文件及回復程序一致 |

## 貫穿 M1–M8 的維運工作

| ID | 工作範圍 | 起始 | 驗收 |
|---|---|---|---|
| O01 | CI 格式、build、test、race、vet、跨介面測試 | M1 | CI 證據對應最終 SHA，既有 Go 驗證不退化；合成資料 |
| O02 | Docker build/smoke、arm64/amd64、Registry | M1 | 每次變更建置及驗收，標明原生／模擬環境；版本化映像發布，不自動部署 |
| O03 | 健康檢查、正常關閉、volume、備份還原、HTTPS | M1 | 驗證同資料卷升級、還原及生命周期；正式環境 Web 使用 HTTPS |
| O04 | 文件、GitLab issue/MR、git-flow-next | M1 | 每次工作定義範圍、相依、驗收，依授權進行 push/MR/merge/deploy；更新現行與目標文件 |

## 共通完成條件

- Issue 明確列出需求、非目標、相依、驗收及對應決策；小型 MR 只包含當次範圍。
- 使用現有測試與合成資料。新增行為有針對性測試，純重構證明等價；資料庫升級由舊版本測至新版本，並保留備份還原路徑。
- 各公開讀取路徑用一致的權限條件，會員操作經共用領域；Telnet 唯讀是跨里程碑不變條件。
- 實際完成的本機、CI、容器、瀏覽器和人工驗收分別記錄，不將模擬環境視為真機驗收；證據對應最終 SHA。
- 現行架構及文件反映已完成程式碼；目標架構放重構計畫，必要決策更新 ADR 與詞彙表。

## 不在此次規劃交付範圍

此表保留已確認的工作範圍與原始驗收條件。R01–R29 已合併，依 [整合驗收紀錄](INTEGRATED-VALIDATION.md) 查閱目前完成範圍及未驗證項目；R30、版本化 Registry 映像發布、正式部署及真實舊站資料操作仍未執行。尚未支援的舊資料格式及永久清除等行為不因本次驗收而納入交付。
