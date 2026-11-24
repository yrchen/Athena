# Athena Go 版架構

本文件對應整合分支的程式碼 [`becabaf`](https://gitlab.atcity.org/yrchen/Athena/-/commit/becabafdb64ba36e3f5a1ad355d19ba7ae9d62c6)。

Athena Go 版在同一個 `main` 程序提供 Telnet、SSH 和 Web。**Telnet 與 Web 共用訪客讀取規則，會員及站務操作從 SSH 進入，資料集中在本機 SQLite。** 管理 CLI 由同一個執行檔以獨立指令執行。

## 服務與資料流

```mermaid
flowchart LR
    TC["Telnet 用戶端"]
    WC["瀏覽器"]
    SC["SSH 用戶端"]
    OP["主機管理員"]
    OLD["舊站公開看板備份"]
    SNAP["SQLite 快照檔"]

    subgraph APP["Athena Go 執行檔"]
        T["Telnet 工作階段<br/>guest，Big5 或 UTF-8"]
        W["Web 公開閱讀<br/>GET 路由與 HTML 模板"]
        S["SSH 主控台<br/>UTF-8，認證後進入"]
        R["共用看板讀取<br/>catalogReader 與 SQL 可見性條件"]
        A["帳號與認證<br/>邀請碼、重設碼、工作階段"]
        B["發文與板務<br/>回覆、隱藏、恢復、稽核"]
        M["會員站內信<br/>寄信與自己的收件匣"]
        C["管理 CLI<br/>bootstrap、preflight、import、backup、check"]

        T -->|"訪客查詢"| R
        W -->|"訪客查詢"| R
        S -->|"會員及板務身分查詢"| R
        S -->|"認證與帳號操作"| A
        S --> B
        S --> M
        C -->|"建立首位站務"| A
    end

    DB[("SQLite<br/>檔案或記憶體")]
    TC -->|"TCP，預設 127.0.0.1:2323"| T
    WC -->|"啟用 -web-listen"| W
    SC -->|"啟用 -ssh-listen，需資料庫與主機金鑰"| S
    OP --> C
    OLD -->|"唯讀掃描"| C
    C -->|"import 寫入，backup 和 check 讀取檔案"| DB
    C -->|"backup 產生並檢查"| SNAP
    R -->|"看板清單、文章清單、單篇"| DB
    A -->|"帳號、一次性碼"| DB
    B -->|"文章與板務交易"| DB
    M -->|"寄送及收件人範圍查詢"| DB
```

### 程式入口

| 職責 | 入口與實作 |
| --- | --- |
| 啟動與選項 | [`main.go`](main.go) 的 `run` 選擇執行管理指令或啟動監聽。省略 `-db` 時使用記憶體示範站，指定 `-db` 時使用 SQLite 檔案。 |
| Telnet | [`telnet.go`](telnet.go) 處理協商與按鍵，[`session.go`](session.go) 維護清單、文章及頁碼，[`layout.go`](layout.go) 處理欄寬與 ANSI 排版，[`content.go`](content.go) 負責 Big5 轉碼。 |
| SSH | [`ssh.go`](ssh.go) 的 `sshConfig` 連接密碼與 keyboard-interactive 認證，`runConsole` 驗證工作階段並分派命令。帳號、板務、站內信分別位於 [`accounts.go`](accounts.go)、[`boards.go`](boards.go)、[`mail.go`](mail.go)。 |
| Web | [`web.go`](web.go) 的 `publicWeb` 建立公開看板與文章路由，`html/template` 產生 UTF-8 頁面。 |
| 資料庫與權限 | [`store.go`](store.go) 的 `openCatalog` 設定 SQLite，`migrateCatalog` 依 `PRAGMA user_version` 升級，`catalogReader` 將看板與文章的可見性條件套用到 SQL。 |
| 舊站匯入與維運 | [`legacy.go`](legacy.go) 的 `scanLegacy` 做預檢，`importLegacy` 寫入內容與來源資訊。[`maintenance.go`](maintenance.go) 透過獨立的唯讀 SQLite 連線做快照和檢查。 |

## 查詢與權限

- **訪客**。Telnet 與 Web 建立 `guestAccess` 的讀取器。查詢只回傳可見的公開看板與文章。Web 對不可讀的直接網址回傳 404。
- **會員與板務身分**。SSH 會把認證所得的會員 ID、角色與工作階段世代傳入主控台。看板查詢使用 `memberReader`，由 SQL 判定隱藏文章、所屬主文與板主範圍。寫入交易重新檢查帳號工作階段，板務寫入另外檢查指派範圍。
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
