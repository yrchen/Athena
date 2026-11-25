# Athena Go 版架構

本文件描述 M1 重構後的程式結構；不包含 M2–M8 的規劃功能。目標演進見 [重構規劃](../docs/REFACTORING.md)。

Athena Go 版仍為單一程序：**Telnet 與 Web 只能透過訪客讀取契約查詢，SSH 經領域契約提供會員與站務操作，SQLite 保存持久資料。** 管理 CLI 由同一個執行檔提供。

## 服務與資料流

```mermaid
flowchart LR
    CLI[cmd/athena] --> APP[internal/app]
    APP --> TEL[Telnet]
    APP --> SSH[SSH]
    APP --> WEB[Web]
    APP --> SQL[storage/sqlite]
    APP --> LEG[legacy 唯讀掃描]
    TEL --> TERM[terminal / encoding]
    SSH --> TERM
    TEL --> READ[board.Reader 訪客唯讀]
    WEB --> READ
    APP --> CORE[identity / board / article / mail / administration services]
    SSH --> CORE
    SQL --> READ
    SQL --> CORE
    SQL --> LEG
    SQL --> DB[(SQLite)]
```

箭頭表示程式組裝或 package 相依；app 組裝獨立領域服務，領域服務執行帳號、認證碼生命週期、發文、板務與信件輸入規則，再透過各 Repository 契約呼叫 SQLite。SQLite 保留原有交易、可見性 SQL、工作階段重新檢查及 migration；儲存狀態相關的條件與寫入保持在同一交易中。領域型別、服務、驗證與介面不依賴具體儲存或 transport。

### 程式入口與模組

| 職責 | 實作 |
| --- | --- |
| CLI 與應用組裝 | [cmd/athena](cmd/athena/main.go)、[internal/app](internal/app/app.go)：解析選項、管理指令、啟動監聽與組裝依賴。 |
| Telnet | [transport/telnet](internal/transport/telnet/session.go) 處理協商、選單、文章及頁碼，只接受訪客 Reader。 |
| SSH | [transport/ssh](internal/transport/ssh/ssh.go) 連接認證及會員操作，以狹窄的領域介面作為 Backend。 |
| Web | [transport/web](internal/transport/web/web.go) 建立公開閱讀路由與 HTML 模板，只接受訪客 Reader。 |
| 終端與編碼 | [terminal](internal/terminal/layout.go)、[encoding](internal/encoding/encoding.go)，不依賴網路、SQL 或 app。 |
| 領域服務、契約與驗證 | [identity](internal/identity/identity.go)、[board](internal/board/board.go)、[article](internal/article/article.go)、[mail](internal/mail/mail.go)、[administration](internal/administration/moderation.go)。 |
| 資料庫與交易 | [storage/sqlite](internal/storage/sqlite/store.go) 開啟資料庫、執行 migration 並實作查詢及交易；`PRAGMA user_version` 維持 5。 |
| 舊站匯入與維運 | [legacy](internal/legacy/legacy.go) 唯讀掃描；[匯入 adapter](internal/storage/sqlite/legacy.go) 寫入內容與來源資訊；[快照與檢查](internal/storage/sqlite/maintenance.go) 使用獨立 SQLite 連線。 |

## 查詢與權限

- **訪客**。app 將 `board.GuestAccess` 的讀取器傳入 Telnet 與 Web。查詢只回傳可見的公開看板與文章。Web 對不可讀的直接網址回傳 404。
- **會員與板務身分**。SSH 會把認證所得的會員 ID、角色與工作階段世代傳入主控台。看板查詢使用 `MemberReader`，由 SQL 判定隱藏文章、所屬主文與板主範圍。寫入交易重新檢查帳號工作階段，板務寫入另外檢查指派範圍。
- **站內信**。收件匣及單篇查詢依收件人與工作階段世代過濾，和公開文章查詢各自讀取自己的資料表。

## 舊站匯入與快照

```mermaid
flowchart LR
    SOURCE["舊站備份<br/>.BOARDS 與 boards/看板/.LIST"]
    SCAN["預檢掃描<br/>看板名單、限制旗標、缺檔、Big5 解碼"]
    REPORT["JSON 報告"]
    IMPORT["import 交易<br/>舊來源識別、順序、去重"]
    DB[("本機 SQLite 檔案")]
    OPEN["backup／check<br/>唯讀開啟 SQLite"]
    OUT["新快照與完整性檢查"]

    SOURCE --> SCAN
    SCAN -->|"preflight：只回傳報告"| REPORT
    SCAN -->|"import：通過篩選的看板與文章"| IMPORT
    IMPORT --> DB
    IMPORT -->|"匯入結果"| REPORT
    DB -->|"來源檔案"| OPEN
    OPEN -->|"backup：VACUUM INTO"| OUT
```

匯入器目前支援 `athena-freebsd-i386`。舊站作者顯示名與來源索引會保留，署名獨立於新版帳號。操作方式見 [舊站公開內容匯入](LEGACY.md) 與 [單機維運](OPERATIONS.md)。

## 目前的實作限制

Telnet 開啟文章時會將頁面保存在工作階段。板主隱藏文章後，已經開啟的訪客工作階段仍可翻到快取頁面。這是目前整合分支已重現的問題。[整合 MR 審查紀錄](https://gitlab.atcity.org/yrchen/Athena/-/merge_requests/4#note_16821)
