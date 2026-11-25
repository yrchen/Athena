# pttbbs：PTT 核心架構研究

## 結論

PTT 核心不只是傳統 C 語言的檔案式 BBS。此研究版本已引入 BoF（Birds Of Feather）領域 API 與儲存介面，將終端操作和文章寫入、權限判斷及儲存細節逐步分離；另外已有 Go 實作的選用文章後端 nest.svc。對 Athena 的啟示是優先建立清楚的領域邊界、單一資料權威與相容投影，而非照搬 PTT 的多程序、共享記憶體、資料庫組合或服務部署。

## 研究版本

- 上游：[ptt/pttbbs，49ca870dbe177e0331b08714fb0679f9b034b6ef](https://github.com/ptt/pttbbs/tree/49ca870dbe177e0331b08714fb0679f9b034b6ef)，2026-11-25，透過公開 Git clone 取得。
- Athena：`c6f4699eb5ecc2780fffe54a7bfed3efe13edcfc`（`feature/10-docker-package`），參考 [Go 架構](../../athena-go/ARCHITECTURE.md)、[第一版 ADR](../adr/0001-go-telnet-first-milestone.md) 與 [pttweb 研究](pttweb.md)。
- 以下描述的是原始碼所提供的選項，不代表正式 PTT 正在運行這個 commit 或已開啟所有選項。

## 程序與資料流

```mermaid
flowchart LR
    T[終端用戶端] --> L[logind／mbbsd]
    L --> U[mbbsd 終端工作階段]
    U --> B[BoF C 領域 API]
    B --> F[預設：檔案後端]
    B --> N[選用：nest.svc 後端]
    F --> D[(.DIR、M.* 文章)]
    N --> DB[(Pebble 與 SQLite)]
    N --> D
    U --> S[(共享記憶體、帳號與看板)]
    W[瀏覽器] --> P[pttweb Go HTTP 前端]
    P --> R[boardd gRPC]
    R --> D
    R --> S
    P --> M[mand gRPC]
    M --> G[(man 精華區檔案)]
```

| 職責 | 原始碼證據 |
| --- | --- |
| 終端與連線 | [mbbsd 主程式](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/mbbsd/mbbsd.c) 提供終端工作階段及 fork 模型；[logind](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/daemon/logind/logind.c) 提供登入前導與連線分流。 |
| 帳號、看板與執行中狀態 | [common.h](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/include/common.h) 定義使用者檔 `.PASSWDS`、看板清單 `.BRD` 和文章索引 `.DIR`。[pttstruct.h](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/include/pttstruct.h) 及 [shm.c](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/common/bbs/shm.c) 定義並附著站台共用的看板快取、使用者與線上狀態，支援 POSIX / System V 共享記憶體。 |
| 領域 API | [BoF README](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/bof/README.md)、[bof.h](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/include/bof.h) 定義人員、看板、文章、推文、檢舉、板務、識別與讀取規則等介面。不是僅有規劃：[post.c](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/mbbsd/post.c) 呼叫建立文章與推文的 BoF 函式；[read.c](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/mbbsd/read.c) 呼叫文章列表與批次板務操作；[board.c](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/mbbsd/board.c) 使用 BoF 看板閱讀規則。 |
| 儲存後端 | [storage.c](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/bof/storage.c) 透過單一 backend 操作表分派；[config.h](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/include/config.h) 預設採 files backend，`CONFIG_NEST_SVC` 可切換為 nest backend。 |
| 其他服務 | [daemon/Makefile](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/daemon/Makefile) 固定建置 logind，依組態條件建置 angelbeats、fromd、mand、boardd、regmaild；[service/Makefile](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/service/Makefile) 列出 friend、ipc、mail、nest、rotatelog、search、stat、utmp 等服務建置目標。是否全部啟用需看實際部署組態。 |

### BoF 與 nest.svc：遷移中的模組邊界

[BoF README](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/bof/README.md) 明確以在程序內連結的函式庫取代終端直接操作儲存的模式；儲存介面由 [bof_storage.h](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/include/bof_storage.h) 定義。核心規則與檔案原語分離，並可選擇檔案或服務後端。文件採 Lemmy API 術語以利將來接入其他用戶端，但 gateway 仍是發展方向，不等同 pttweb 已遷移到 BoF，也不是所有 PTT 功能都已抽離。

依 [nest 遷移文件](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/docs/nest_migration.md)：

- 預設模式下，文章索引與內文檔本身是文章資料權威。
- 選用 nest.svc 後，文章、推文和評分資料以服務資料庫為權威，原本的 `.DIR` 與文章檔是相容快取；看板標頭 `.BRD` 仍為檔案並同步到服務。
- [Go engine](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/service/nest/storage/engine.go) 實際開啟 Pebble 的文章、推文、評分資料庫及 SQLite metadata。
- 寫入必須通過 BoF；不再允許舊工具獨立修改相容快取。這反映遷移需要明確資料權威和統一的寫入邊界。

## pttweb 的後端與轉碼位置

此版本 [boardd/board.proto](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/daemon/boardd/board.proto) 與 [mand/man.proto](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/daemon/mand/man.proto) 的服務名稱及基本 RPC 與 pttweb 研究版本對應。未實際跨版本執行整合測試。

- [boardd.c](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/daemon/boardd/boardd.c) 進入 BBSHOME、附著共享記憶體並啟動 gRPC。
- [board_service_impl.cpp](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/daemon/boardd/board_service_impl.cpp) 查詢公開看板、從 `.DIR` 讀取文章索引與置底文章，讀取指定內文檔。這條既有讀取路徑直接依賴檔案與快取，不是直接連接 nest.svc 的資料庫 API。
- 看板、作者及標題欄位由 [strings.cpp](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/daemon/boardd/strings.cpp) 做 Big5 → UTF-8 轉換。文章內文由 [convert.c](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/daemon/boardd/convert.c) 將 Big5 資料轉為 UTF-8，同時處理 ANSI 及雙位元組字元內切換色彩的表示。文章回傳的偏移量及長度來自原始檔案選取結果，不應將其當成轉碼後的字元數。
- [man_directory_impl.cpp](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/daemon/mand/man_directory_impl.cpp) 讀取精華區目錄索引，[man_service_impl.cpp](https://github.com/ptt/pttbbs/blob/49ca870dbe177e0331b08714fb0679f9b034b6ef/daemon/mand/man_service_impl.cpp) 在返回文章前同樣呼叫 UTF-8 轉碼。
- 因此上一份 pttweb 研究留下的轉碼問題可由本次原始碼回答：Web 讀取服務的 Big5 → UTF-8 轉換發生在核心端的 boardd／mand，而 Go pttweb 負責 UTF-8 ANSI 渲染與 HTML 呈現。

## 對 Athena Go 重構的啟示

| 方向 | 建議 |
| --- | --- |
| 領域模組 | 先以既有看板閱讀、文章與板務、帳號、站內信等功能為分工依據；明確定義操作及使用者身分，終端與 Web 不直接管理資料表。BoF 證明這類分工不必是網路服務。 |
| 儲存 | 保留 SQLite 作為單一資料權威；舊版 Big5 備份作為匯入來源，而非新增同步寫入。若未來要產生舊格式相容輸出，應從權威資料單向產生。 |
| 編碼 | 新領域資料維持 UTF-8；Big5／ANSI 相容限制集中在匯入與終端呈現邊界。不同用戶端仍應共用相同的文章與權限語意。 |
| 公開閱讀 | 沿用 Athena 現有 guest reader 與 SQLite，先以相同領域操作服務終端和 Web；不必先引入 boardd、mand、gRPC 或 Memcached。 |
| 擴充 | 需要推文、精華區、收藏、即時互動等功能時分別確認需求與領域語意；PTT 的功能清單不是 Athena 第一階段的必做範圍。 |
| 識別 | 採穩定的領域 ID，避免以磁碟位置或舊站檔名作為新系統身分。既有舊站來源映射可供回溯。 |

## 驗證與限制

已確認 Git SHA、上游實際程式碼與設定、選用儲存後端、終端 caller、公開 RPC schema 及轉碼路徑。未執行建置、測試、資料遷移、正式站探測或跨版本整合；亦未確認正式站的 BoF / nest.svc 啟用狀況。上游文件提及 GPL v2 為核心一般授權，BoF 部分檔案採 BSD / GPL 雙授權；本文僅整理設計，不直接搬移程式碼。
