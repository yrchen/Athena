# Athena Go 重構規劃（Q1–Q38 已確認）

## 目標與基準

早期 Go 版交付順序及決策見 [歷史實作規劃](go-implementation-plan.md)。

以 `c6f4699eb5ecc2780fffe54a7bfed3efe13edcfc` 的 Go 版為基礎，研究 [PTT 核心](research/pttbbs.md) 與 [pttweb](research/pttweb.md) 的分工，由現有功能漸進演進而非再次從零開發。

## 第一輪：已確認的原則（Q1–Q6）

1. Athena 是完整、現代化、可獨立部署的 BBS 平臺。
2. 採模組化單體，先建立 Go package 邊界，有實際需求再拆服務。
3. 保留舊版使用體驗及歷史資料相容性，不要求沿用舊 C 內部資料結構、程序或儲存方式。
4. Telnet、SSH、Web 共用 BBS 業務規則及權限判斷。
5. 漸進式重構，保留現有功能及測試。
6. 以參考架構與行為、自行實作為原則；引用上游程式碼前另行評估授權及適用性。

架構決策見 [ADR 0002](adr/0002-modular-bbs-core.md)。既有 [ADR 0001](adr/0001-go-telnet-first-milestone.md) 的唯讀 Telnet 與 Big5／UTF-8 相容性仍有效。

## 第二輪：已確認的領域與資料架構（Q7–Q13）

- Q7：長期領域分工為 Identity（會員、認證、權限）、Board（看板、分類、板主）、Article（文章、回覆、推文）、Mail（站內信）、Archive（精華區）、Presence（在線使用者與工作階段）、Communication（水球、私談、聊天室）、Administration（站務、稽核）、Legacy（舊站相容與匯入）。按實際功能逐步建立模組，不預建空 package。
- Q8：SQLite 維持 BBS 持久資料的權威來源，建立儲存邊界；其他儲存技術待實際需求評估。
- Q9：新版文字儲存及 Go 核心、Web、SSH 使用 UTF-8；Telnet 可選 Big5 或 UTF-8，舊站備份保留原始編碼。
- Q10：Telnet 與 SSH 共用終端排版、ANSI、選單與按鍵處理；連線及權限分開，Telnet 永遠唯讀。
- Q11：Web 長期成為完整 BBS 介面（會員登入、發文、回覆、推文、站內信、收藏及管理），依階段開發；保留現有公開閱讀能力。
- Q12：各介面不可直接寫資料庫；寫入由 BBS 核心對應領域模組執行。
- Q13：舊 Athena 與 PTT 提供長期功能參考，優先核心功能，不要求第一個正式版本具備全部歷史功能。

資料與編碼決策見 [ADR 0003](adr/0003-utf8-sqlite-authority.md)。

## 第三輪：已確認的 Go 模組與資料模型（Q14–Q21）

- Q14：目標入口 `cmd/athena`，組裝 `internal/app`，各領域為 `internal/{identity,board,article,mail,archive,presence,communication,administration,legacy}`，儲存 `internal/storage/sqlite`，介面 `internal/transport/{telnet,ssh,web}`，共用 `internal/{terminal,encoding}`。逐步遷移，不建立空 package。
- Q15：入口依賴 app；app 組裝介面、領域及儲存；介面與儲存實作依賴領域契約，領域不依賴具體 SQLite、HTTP、SSH、Telnet。介面不可繞過領域操作。
- Q16：看板永久識別碼與名稱、標題、分類、說明、狀態、存取權限及板主名單分開。
- Q17：文章具有永久識別碼，保留既有 ID；標題、看板改名或資料遷移不改變識別碼，不需採用 PTT AID 演算法。
- Q18：回覆是完整獨立文章；推文是附屬短訊息，其評價分推、噓、中立，不直接附加於原文內文。
- Q19：區分站台與看板層級權限，訪客、會員、板主、站務及系統管理員各司其職；會員可管理多個受指派看板，各介面共用規則。
- Q20：預設邏輯刪除，停止對外顯示、保存必要管理紀錄；永久刪除透過指定清理程序。
- Q21：所有資料庫結構變更採版本化 migration，延續 `PRAGMA user_version`，保留既有 Docker volume 資料並驗證升級、備份及還原。

模組邊界見 [ADR 0002](adr/0002-modular-bbs-core.md)，文章身分與保存見 [ADR 0004](adr/0004-content-identity-lifecycle.md)。

## 第四輪：已確認的使用體驗與功能（Q22–Q30）

- Q22：傳統 BBS 終端體驗，包括方向鍵、快捷鍵、主選單、分類、分頁、ANSI、中文對齊；支援 80×24 並逐步支援其他終端尺寸。
- Q23：長期支援瀏覽器終端，使用加密連線與適當會員認證，不變更 Telnet 唯讀限制。
- Q24：Web 先使用 Go `html/template`、HTML、CSS 及必要 JavaScript；有互動需求再評估大型前端框架。
- Q25：獨立文章渲染模組，支援 ANSI 色彩與樣式、中文排版、文章資訊、推文及超連結；使用者輸入視為文字而非可執行 HTML，採 Athena 自身視覺設計。
- Q26：精華區以領域模型表示樹狀分類、文章收錄與板主維護，不依賴檔案目錄表示方式。
- Q27：終端與 Web 共用搜尋規則，支援看板名稱、標題、文章標題、作者、內文與日期；先用 SQLite，依效能與繁體中文搜尋需求再調整。
- Q28：Presence 與 Communication 模組獨立處理在線使用者、水球、私談及聊天室，SSH 與 Web 共用通訊規則，與站內信區隔。
- Q29：共用會員個人閱讀狀態，包括已讀／未讀、我的最愛看板、文章收藏與閱讀進度。
- Q30：長期提供 Atom/RSS 及公開唯讀 API，不需將所有內部操作立即對外開放。

## 第五輪：已確認的遷移與交付（Q31–Q38）

- Q31：先做現有程式碼模組化與等價驗證，新增功能另立工作項目。
- Q32：舊資料按公開看板文章、看板設定分類與精華區、會員、私信與個人設定、其他歷史功能分階段遷移；來源唯讀，各階段確認格式、授權、轉碼與完整性。
- Q33：單元、SQLite 整合、跨介面端到端、相容回歸及 Docker smoke 測試分層。
- Q34：單一 Athena 容器，提供 arm64/amd64、Compose、持久資料、環境設定、健康檢查、正常關閉、備份還原；正式 Web 搭配 HTTPS 反向代理。
- Q35：逐步擴充 GitLab CI/CD 至靜態檢查、測試、編譯、映像建置、容器驗收及 Registry 發布；部署仍須個別授權。
- Q36：GitLab milestones、issues、MR 及 git-flow-next，工作項目須含範圍、驗收及相依。
- Q37：AGENTS、GLOSSARY、ADR、research、重構規劃、現行架構與維運文件隨實作同步更新；現行與目標架構分開。
- Q38：依 M1–M8 重構里程碑推進，Docker 與 CI/CD 貫穿各階段。

## 目標架構

以下是規劃圖，不代表已完成；現行實作見 [Go 架構](../athena-go/ARCHITECTURE.md)。

```mermaid
flowchart TD
    CLI[cmd/athena] --> APP[internal/app 組裝及生命週期]
    APP --> TEL[Telnet 訪客唯讀]
    APP --> SSH[SSH 會員終端]
    APP --> WEB[Web 公開閱讀及會員]
    APP --> IMP[Legacy 匯入及管理 CLI]
    APP --> ST[storage/sqlite]
    TEL --> TERM[terminal / encoding]
    SSH --> TERM
    WEB --> RENDER[文章渲染與模板]
    TEL --> CORE
    SSH --> CORE
    WEB --> CORE
    IMP --> CORE
    subgraph CORE[領域核心]
        ID[Identity]
        BD[Board]
        AR[Article]
        MAIL[Mail]
        ARCH[Archive]
        PRE[Presence]
        COM[Communication]
        ADM[Administration]
    end
    ST -->|實作領域儲存契約| CORE
    ST --> DB[(SQLite UTF-8)]
    IMP --> OLD[唯讀舊站備份]
```

箭頭在此圖表示程式相依或組裝關係，並非所有模組均互相依賴。領域不匯入 transport 或 SQLite 實作，跨領域操作由明確契約與 app 組裝；不建立空模組或通用框架。新資料庫文字採 UTF-8，Telnet 選擇輸出編碼，舊站資料於匯入邊界解碼。

## 實作與驗收路線圖

詳見 [工作項目與驗收條件](REFACTORING-WORK-ITEMS.md)。M1 原則上維持既有功能，不把新功能混入架構搬移；發現既有問題另立修正工作並建立回歸測試。M2–M8 依相依關係展開。每一階段可獨立驗收、回復及交付，不以尚未完成的遠期功能阻礙前一階段。

截至整合 SHA `501020f8`，R01–R29 已合併至 `feature/10-docker-package`，R30 正式版本發布尚未獲個別授權。此文件保留原始決策及目標架構；目前實際功能、技術限制與驗證結果見 [現行架構](../athena-go/ARCHITECTURE.md) 及 [整合驗收紀錄](INTEGRATED-VALIDATION.md)。真實舊站資料遷移與正式部署仍須另行授權。
