# pttweb：PTT 公開 Web 閱讀前端研究

## 結論

pttweb 是 Go 開發的公開 BBS 閱讀前端，不是完整 BBS 伺服器。它透過 gRPC 向既有 BBS 後端查詢看板及文章，利用快取、ANSI 解析器與 HTML 模板提供瀏覽器閱讀。Athena 已有單機 SQLite、Telnet／SSH／Web 共用資料與權限規則，現階段最值得借鏡的是 **ANSI 文章渲染、文章分頁、搜尋與穩定連結**，不必先引入 gRPC、Memcached 或額外服務。

## 研究範圍與版本

- 上游：[ptt/pttweb 確切版本 `8033d61`](https://github.com/ptt/pttweb/tree/8033d61a7e684a64197ad922573f86b4d64a73f4)，2026-11-15 的合併 commit。透過公開 Git clone 取得程式碼，逐一閱讀下列來源。
- Athena 比較基準：`c6f4699eb5ecc2780fffe54a7bfed3efe13edcfc`（`feature/10-docker-package`）。參考 [Go 版架構](../../athena-go/ARCHITECTURE.md)、[第一版 ADR](../adr/0001-go-telnet-first-milestone.md) 與實際 [Web handler](https://gitlab.atcity.org/yrchen/Athena/-/blob/c6f4699eb5ecc2780fffe54a7bfed3efe13edcfc/athena-go/web.go)、[Compose](../../athena-go/compose.yaml)。
- 上游 [README](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/README.md) 宣告用於 PTT 網頁並採 MIT 授權；這是專案自己的描述，並不等同已確認正式站執行此 commit。

## 架構與資料流

```mermaid
flowchart LR
    B[瀏覽器] --> H[Go HTTP Router]
    H --> P[看板查詢與公開閱讀檢查]
    P --> M[程序內看板快取]
    M --> G[gRPC BoardService]
    H --> C[Memcached 與 singleflight]
    C --> G
    C --> S[搜尋服務，可沿用 BoardService]
    C --> D[gRPC ManService 精華區]
    C --> R[ANSI 解析和文章渲染]
    R --> T[HTML 模板]
    H --> T
    T --> B
```

| 職責 | 實作與證據 |
| --- | --- |
| HTTP 入口 | [`pttweb.go` 的 `main`、`createRouter`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/pttweb.go)：Gorilla mux 建立分類、熱門看板、文章列表、搜尋、單篇文章、AID、Atom feed、精華區等路由。另有選用的文章更新與驗證功能。 |
| BBS 後端介面 | [`pttbbs/struct.go`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/pttbbs/struct.go) 定義 `Pttbbs` 查詢介面；[`pttbbs/grpc.go`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/pttbbs/grpc.go) 實作對 BoardService 的轉接。 |
| 遠端資料契約 | [`proto/api/board.proto`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/proto/api/board.proto) 定義 Board、List、Hotboard、Content、Search RPC；Content 帶內容、offset、length、total length 與 consistency token。[`proto/man/man.proto`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/proto/man/man.proto) 定義精華區服務。未見會員認證、發文或站內信 RPC。 |
| 看板文章列表 | [`cached_ops.go` 的 `generateBbsIndex`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/cached_ops.go)：每頁 20 篇，使用 offset 查詢，最後一頁另取置底文章，產生前後頁連結。搜尋則可切換另一個遠端位址。 |
| 單篇文章 | `handleArticleCommon` 先查詢看板及閱讀條件，再透過 `generateArticle` 取得內容並渲染；一般取得前 100 KiB，長文可補後 50 KiB，標示截斷及保存後續 offset。渲染結果送入頁面模板，選用輪詢更新。來源同上 `pttweb.go`、`cached_ops.go`。 |
| 模板 | [`page/template.go`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/page/template.go) 由外部目錄載入 `html/template` 檔案，組合 layout、common 與各頁面模板。 |

### 快取與閱讀限制

[`cached_inproc.go`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/cached_inproc.go) 以看板名稱建立五分鐘程序內快取；[`cache/cache.go`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/cache/cache.go) 使用 Memcached 保存序列化的列表、文章渲染結果，以 singleflight 合併同鍵的產生工作，並透過 gate 控制快取連線並行量。`pttweb.go` 設定單篇文章十分鐘、一般列表五分鐘、最新列表一分鐘快取效期。

`getBoardByName` 在讀取內容前執行 `hasPermViewBoard`，後端回傳資料也預期是公開看板（`pttbbs/grpc.go` 的 `toBoard`）。成人看板另外處理年齡確認。這是和既有 BBS 後端分工的模型，非 Athena 會員與板務權限模型。對 Athena 而言，若日後加入內容快取，必須驗證隱藏文章後不能從公開介面取得舊快取，不能單憑固定 TTL 取代權限及失效機制。

## 編碼與 ANSI

- `proto/api/board.proto` 將看板及文章標題等欄位宣告為 protobuf string，文章內文則是 bytes。`pttbbs/grpc.go` 將收到的內容直接傳給文章渲染器。
- [`article/render.go`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/article/render.go) 呼叫 [`ansi/ansi_convert.go` 的 `ConvertFromUTF8`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/ansi/ansi_convert.go)，以 UTF-8 解析 rune 與 ANSI 控制碼。無效解碼會被略過。pttweb 本身沒有展示舊站 Big5 資料轉成 UTF-8 的流程；實際轉碼位置需查核 BoardService 後端，不能將上游 Web 程式當作 Big5 匯入器。
- [`article/terminal.go`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/article/terminal.go) 管理 SGR 前景、背景、亮色及特殊半形色彩狀態，`article/render.go` 將狀態轉成 span 片段，另解析文章標頭與推文等結構。文字經 [`article/util.go`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/article/util.go) 的 HTML 跳脫後組合為 HTML。
- Athena [ADR](../adr/0001-go-telnet-first-milestone.md) 另有 Big5／UTF-8 模式、無法表示字元以 `?` 替代及記錄的行為要求；目前 Web 透過 `html/template` 輸出 UTF-8，並移除 ANSI 色碼。可借鏡渲染器分離的做法，但需保留現有轉碼契約，不直接複製上游略過無效字元的策略。

## 建置與部署

- [`go.mod`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/go.mod) 宣告 Go 1.15、gRPC、Gorilla mux、Memcached 與 Redis 等依賴。RPC 產生程式碼未納入 Git 檔案；[`proto/api/Makefile`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/proto/api/Makefile) 呼叫 protoc 與 Go protobuf / gRPC 外掛，[`.travis.yml`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/.travis.yml) 也有 proto 產生步驟。
- [`config.go`](https://github.com/ptt/pttweb/blob/8033d61a7e684a64197ad922573f86b4d64a73f4/config.go) 與 `pttweb.go` 讀取 JSON 設定，包含 Bind、BoarddAddress、SearchAddress、MandAddress、MemcachedAddress、TemplateDirectory 等。啟動時建立 boardd、mand 客戶端及快取管理器；搜尋位址未指定則沿用 boardd。驗證、推文更新及額外快取等功能另有設定。
- HTTP 可監聽 TCP 或 Unix socket，設定讀寫 timeout，接收 SIGTERM 後執行 graceful shutdown。模板和靜態檔需由外部目錄提供。此 commit 不含 Dockerfile、Compose、正式環境設定或模板檔案；僅 clone 此 repo 並不具備完整 BBS 或正式網頁重現所需的所有元件。正式站的反向代理、TLS、拓撲與服務版本均未查證。

## 對 Athena 的建議

| 可借鏡方向 | Athena 目前 | 建議 |
| --- | --- | --- |
| Web 文章觀感 | `web.go` 將 ANSI 色碼移除後呈現純文字。 | 若需要保留終端色彩，以小型、可測試的 ANSI → 安全 HTML 渲染器實作；使用合成文章測試色彩、半形色彩、換行及 HTML 跳脫。不要複製 PTT 視覺資產。 |
| 看板分頁與搜尋 | 公開看板、文章清單目前一次查詢。 | 資料量增加時優先在既有 SQLite 查詢加入有界分頁、穩定排序與索引，再視需求加入搜尋。 |
| 文章永久連結 | 使用 Athena 數字 ID；舊站來源另有匯入資訊。 | 維持 Athena 自身 ID；若需保存舊網址另設來源識別映射，不將 PTT AID 視為 Athena 自身主鍵。 |
| 服務與權限邊界 | Web、Telnet 皆沿用 guest reader；SSH 可寫入。 | 保留單一資料與權限來源。不因 pttweb 的 gRPC 介面具備可替換後端的能力就先拆微服務。 |
| 快取 | 公開 Web 回應 `Cache-Control: no-store`。 | 先量測瓶頸；若確實需要加入快取，優先建立可驗證的文章失效及權限更新規則，再衡量 Memcached 等服務。 |
| 部署 | 已有 Dockerfile／Compose、SQLite 持久化 volume。 | 優先維持單容器與明確資料卷備份；只有實際出現跨機負載、獨立 BBS 後端等需求時才評估分散式架構。 |

## 驗證邊界

已驗證：公開 repo clone、完整 commit SHA、相關實際原始碼及 Git 追蹤檔案清單、Athena 比較基準的現有 Go Web handler、架構文件及 Compose 設定。

未執行上游編譯或測試、未取得外部模板及 boardd／mand 服務、未連線探測正式站、未確認 Big5 轉碼發生位置或實際部署拓撲。本文件是靜態原始碼研究，不是正式站驗收或架構遷移決策。
