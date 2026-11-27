# Athena Go 版架構

本文件描述整合分支 `feature/10-docker-package` 於 `501020f8` 的現行架構（R01–R29 已合併，R30 尚未發布）。原始決策見 [重構規劃](../docs/REFACTORING.md)，實際交付與驗證見 [整合驗收紀錄](../docs/INTEGRATED-VALIDATION.md)。

Athena Go 版仍為單一程序：**Telnet 固定訪客唯讀；SSH 與 Web 共用會員及板務領域契約；公開 API 與 Feed 固定訪客讀取；SQLite 保存持久資料。** Web 登入工作階段、瀏覽器終端、在線狀態與即時通訊由同一程序管理。管理 CLI 由同一個執行檔提供。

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
    SSH --> MEMBER[會員 Reader 與領域操作]
    WEB --> MEMBER
    APP --> CORE[identity / board / article / mail / administration]
    MEMBER --> CORE
    APP --> STATE[presence / communication]
    SSH --> STATE
    WEB --> STATE
    READ --> SQL
    CORE --> SQL
    MEMBER --> SQL
    SQL --> LEG
    SQL --> DB[(SQLite)]
```

箭頭表示程式組裝或執行時的資料流，不代表 package import 方向；app 組裝獨立領域服務，領域服務執行帳號、認證碼生命週期、發文、板務與信件輸入規則，再透過各 Repository 契約呼叫 SQLite。SQLite 保留原有交易、可見性 SQL、工作階段重新檢查及 migration；儲存狀態相關的條件與寫入保持在同一交易中。領域型別、服務、驗證與介面不依賴具體儲存或 transport。

### 程式入口與模組

| 職責 | 實作 |
| --- | --- |
| CLI 與應用組裝 | [cmd/athena](cmd/athena/main.go)、[internal/app](internal/app/app.go)：解析選項、管理指令、啟動監聽與組裝依賴。 |
| Telnet | [transport/telnet](internal/transport/telnet/session.go) 處理協商、選單、文章及頁碼，只接受訪客 Reader。 |
| SSH | [transport/ssh](internal/transport/ssh/ssh.go) 連接認證及會員操作，以狹窄的領域介面作為 Backend。 |
| Web | [transport/web](internal/transport/web/web.go) 組裝公開與會員 HTML 路由、Cookie 工作階段、會員終端以及公開 API／Feed；公開 API／Feed 固定使用訪客 Reader。 |
| 終端與編碼 | [terminal](internal/terminal/layout.go)、[encoding](internal/encoding/encoding.go)，不依賴網路、SQL 或 app。 |
| 領域服務、契約與驗證 | [identity](internal/identity/identity.go)、[board](internal/board/board.go)、[article](internal/article/article.go)、[mail](internal/mail/mail.go)、[administration](internal/administration/moderation.go)。 |
| 個人閱讀與精華區 | [reading](internal/reading/reading.go)、[archive](internal/archive/archive.go) 定義最愛看板、文章收藏、閱讀狀態及精華區契約。 |
| 程序內狀態 | [presence](internal/presence/presence.go)、[communication](internal/communication/communication.go)：共用在線追蹤、即時訊息及聊天室。 |
| 共用瀏覽 | [transport/browse](internal/transport/browse/browser.go)：Telnet、SSH 與瀏覽器終端使用共同的導覽規則。 |
| 資料庫與交易 | [storage/sqlite](internal/storage/sqlite/store.go) 開啟資料庫、執行 migration 並實作查詢及交易；`PRAGMA user_version` 為 14（R24 私信與最愛看板來源對照）。 |
| 舊站匯入與維運 | [legacy](internal/legacy/legacy.go) 唯讀掃描；[匯入 adapter](internal/storage/sqlite/legacy.go) 寫入內容與來源資訊；[快照與檢查](internal/storage/sqlite/maintenance.go) 使用獨立 SQLite 連線。 |

## 看板核心模型（R07）

看板永久 ID 與名稱、標題、分類、說明、狀態分開。原看板與文章 ID 不變，既有 URL 仍以永久 ID 尋址。版本 6 migration 補上欄位，既有及新建看板預設名稱為 board-<ID>；board- 前綴保留給系統預設名稱，舊站來源名稱仍由 legacy 映射保存。站務可透過 board 領域服務更新 metadata；分類查詢由相同 Reader 契約提供，維持現有讀取規則。active／archived 目前只記錄看板狀態，存取權限與文章生命週期另行判定。

## 文章與推文（R09）

文章 ID 與 reply_to 保留既有識別關係；推文獨立記錄文章 ID、作者、推／噓／中立、文字及時間，讀取沿用文章可見性契約。Web 文章頁顯示推文；SSH 提供推、噓、中立及查詢指令。

## 內容生命週期（R10）

邏輯刪除與隱藏分離，兩者均保留原 ID、內容與稽核；主文隱藏或刪除時，公開介面的回覆與推文也沿共用可見性規則處理。受指派板主以 delete／undelete 與理由操作，復原僅清除刪除狀態，不覆寫原隱藏狀態。目前保存規則為無自動到期：邏輯刪除的文章、回覆、推文及稽核持續保留，備份也不因一般板務操作而清除。永久清除沒有執行指令或排程；若未來確有需要，須由系統管理員提出獨立清理議題，經使用者核准明確的資料範圍、保存期限、備份／回復及稽核保存方式，再另行實作與驗收專用程序。未經個別核准不得永久清除。

## 共用終端導覽（R11）

internal/transport/browse 共用看板、分類、文章選單、鍵位與分頁；Telnet 傳入訪客 Reader 和 Big5/UTF-8 輸出，SSH 的 browse 指令傳入會員 Reader 和 UTF-8 輸出。瀏覽選單本身無寫入契約，SSH 原有認證指令不變。

## 終端尺寸（R12）

Telnet NAWS、SSH PTY/window-change 使用共同尺寸模型，預設 80×24，支援 40–240 欄及 10–100 列；在下一次鍵盤操作重繪時套用新尺寸。共用瀏覽排版以實際欄寬及可呈現列高分頁，保留 ANSI 有限狀態與全半形計算；尺寸變更時依原文位置重新定位頁碼。

## 查詢與權限

- **訪客**。app 將 `GuestReader` 傳入 Telnet、Web 公開 API 與 Feed；HTML 未登入時同樣使用訪客 Reader。查詢只回傳可見的公開看板與文章。Web 對不可讀的直接網址回傳 404。
- **會員與板務身分**。SSH 與 Web 將認證所得的會員 ID、角色與工作階段世代傳入領域操作。看板查詢使用 `MemberReader`，由 SQL 判定隱藏文章、所屬主文與板主範圍。寫入交易重新檢查帳號工作階段，板務寫入另外檢查指派範圍。
- **站內信**。收件匣及單篇查詢依收件人與工作階段世代過濾，和公開文章查詢各自讀取自己的資料表。

### 介面與能力範圍

| 能力 | Telnet 訪客 | SSH 會員 | Web HTML 訪客 | Web HTTPS 會員 | 公開 API／Feed |
| --- | --- | --- | --- | --- | --- | --- |
| 公開看板與文章 | ✓ | ✓ | ✓ | ✓ | ✓ |
| 會員可見內容 | — | ✓ | — | ✓ | — |
| 搜尋、精華區閱讀 | ✓ | ✓ | ✓ | ✓ | — |
| 發文、回覆、推文、站內信 | — | ✓ | — | ✓ | — |
| 個人閱讀與即時通訊 | — | ✓ | — | ✓ | — |
| 板主／站務管理 | — | 依角色及指派 | — | 依角色及指派 | — |
| 共用 BBS 終端閱讀 | ✓ | `browse` | — | `/terminal` | — |

Web HTTPS 會員功能由 `MemberHandler` 組裝。有效 Cookie 經工作階段世代驗證後供 HTML 選擇會員 Reader；會員寫入路由使用 `memberOnly` 及共用領域操作，並透過 HTTP 跨來源保護。瀏覽器終端僅於 HTTPS 模式註冊；隔離本機 HTTP 測試模式不提供終端。公開 JSON／Feed 路由直接取得 GuestReader。會員可見範圍仍取決於下列角色規則，並非登入後所有內容皆可讀。

### R08 角色矩陣

| 操作 | 訪客 | 會員 | 受指派板主 | 站務 | 系統管理員 |
| --- | --- | --- | --- | --- | --- |
| 公開閱讀 | ✓ | ✓ | ✓ | ✓ | ✓ |
| 會員看板、發文及站內信 | — | ✓ | ✓ | ✓ | ✓ |
| 管理受指派看板、檢視該板隱藏文章 | — | — | ✓ | 需受指派 | 需受指派 |
| 全站隱藏文章／板務紀錄查詢 | — | — | — | ✓ | 需兼任站務 |
| 建板、看板設定、板主任免、會員邀請／復原 | — | — | — | ✓ | 需兼任站務 |
| 站務任免 | — | — | — | — | ✓ |

角色可同時持有。初始帳號兼任站務及系統管理員；v7 migration 保存原帳號 ID、generation 與站務資格，將既有首位站務設為系統管理員。一般會員經系統管理員任命可成為站務，任免時更新工作階段世代；板主以看板與會員的指派關係儲存，可同時管理多板及獨立取消。系統管理員的主機維運仍使用現有管理 CLI，不新增 SSH 主機控制能力。會員讀取由同一 SQLite Reader 使用有效會員身分與指派關係判斷；Telnet 保持訪客 Reader；Web HTML 依有效工作階段選擇 Reader，公開 API 與 Feed 不因登入而擴大可見範圍。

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

匯入器目前支援 `athena-freebsd-i386`。舊站作者顯示名與來源索引會保留，署名獨立於新版帳號。另有 UTF-8 CSV 會員身分對照及私信／最愛看板匯入，與公開內容匯入分開授權及交易；不直接解析舊站私有二進位資料。操作方式見 [舊站資料匯入](LEGACY.md) 與 [單機維運](OPERATIONS.md)。

## SQLite 資料模型與遷移

`storage/sqlite/store.go` 依 `PRAGMA user_version` 順序執行 migration，最新為 14。

| 版本 | 增量 |
| --- | --- |
| 1–5 | 看板／文章、帳號、看板規則、舊站來源與站內信 |
| 6–9 | 看板 metadata、角色、推文、文章生命週期 |
| 10–11 | 個人閱讀狀態、樹狀精華區 |
| 12–14 | 公開內容、會員身分、私信及最愛看板來源對照 |

公開可見性、工作階段世代及受指派板主的權限由共用領域與 SQLite 儲存操作共同維持。個人閱讀及精華區持久化；在線追蹤、Web 工作階段及即時通訊不持久化。

## 終端與可見性限制

Telnet 每次重繪文章前重新透過訪客 Reader 確認當下可見性；不可讀時清除文章狀態並返回更新後的列表。已傳送至用戶端的畫面無法收回。終端跨行／跨頁延續目前支援的 SGR 樣式，而非保留所有歷史控制碼。

## R25 在線狀態

`internal/presence` 保存程序內工作階段生命週期；app 組裝單一 Tracker 供 Web 與 SSH 共用。在線名單只向有效會員顯示帳號名稱，查詢時再次檢查身分世代。SSH 連線終止及 Web 登出撤銷工作階段；到期狀態不列入名單。無持久化資料或 migration，重啟清空狀態。Telnet 不新增會員操作。

## R26 即時通訊

`internal/communication` 封裝水球、私談、聊天室與站務禁言規則，app 組裝共用服務供 SSH/Web 使用。訊息佇列與聊天室參與狀態按會員、認證世代及連續在線期間區分；查詢時清理已失效的在線期間。程序內有界佇列不與持久站內信共享；無資料庫 migration。

## R27 瀏覽器 BBS 終端

HTTPS Web 會員登入工作階段內保存個別瀏覽狀態，互斥處理每次輸入。`transport/browse` 提供逐次操作介面，重用原有選單、搜尋、精華區及終端尺寸規則；`transport/web` 透過固定表單操作與同源鍵盤腳本呈現，不提供主機命令或轉送任意網路連線。沿用會員世代驗證與登入期限，無資料庫 migration。

訪客復古閱讀 `/retro` 重用逐次終端操作與 ANSI 渲染，但固定使用 GuestReader，與會員 `/terminal` 的身分、Cookie 及導覽狀態隔離。訪客工作階段有界且到期清理，不計入在線會員。現代文章以等寬字型與水平捲動保留文字排版。詳見 [Web 復古閱讀設計](../docs/WEB-RETRO-READING.md)。

## R28 公開整合

`transport/web` 的 API 與 Atom/RSS 固定接收 GuestReader，而非依 Cookie 選擇會員 Reader。沿用既有分頁與公開可見性，僅序列化核准的欄位，不公開儲存層或寫入操作。無資料庫 migration。
