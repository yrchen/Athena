# Athena Go 版

Athena BBS 的 Go 版提供 Big5／UTF-8 唯讀 Telnet、UTF-8 SSH 會員操作、Web 公開閱讀及 HTTPS 會員操作，以及公開唯讀 API 與 Feed。可用合成資料試用，或指定本機 SQLite 檔案。

程式入口、權限與資料流見 [架構](ARCHITECTURE.md)，遷移見 [舊站資料匯入](LEGACY.md)，版本與驗收狀態見 [整合驗收紀錄](../docs/INTEGRATED-VALIDATION.md)。正式版本尚未發布。

## 執行

在此目錄使用 Go 1.26 或更新版本（`go.mod` 的最低版本；CI 與 Docker 建置使用 Go 1.27.4）。SQLite 驅動程式需要啟用 CGO 並具備 C 編譯器。以下指令使用記憶體資料庫啟動示範站。

```sh
go run ./cmd/athena
```

用支援 ANSI 的 Telnet 用戶端連到 `127.0.0.1:2323`，終端預設 80×24，支援 Telnet NAWS 與 SSH PTY 尺寸協商（40–240 欄、10–100 列），尺寸變更於下一次鍵盤操作重繪時套用。先選 Big5 或 UTF-8，並將終端設為相同編碼。預設為 Big5。輸入 `guest` 進入公開看板。

| 按鍵 | 操作 |
| --- | --- |
| ↑、↓ | 選取看板或文章。在文章內翻頁。 |
| Enter、→ | 開啟看板或文章。 |
| PgUp、PgDn、空白鍵 | 在清單與文章內翻頁。空白鍵往下翻。 |
| C | 從看板清單開啟分類選單。 |
| A | 從文章清單進入該看板精華區。 |
| S | 從看板清單或搜尋結果開啟搜尋，選欄位後輸入關鍵字。 |
| N、P | 搜尋結果的下一頁、上一頁。 |
| ← | 返回上層。 |
| Q | 離站。 |

## Docker

在 `athena-go/` 透過 Docker Compose 建置並啟動：

```sh
docker compose up -d --build
```

第一次試用時可改用 `ATHENA_DEMO=1 docker compose up -d --build` 建立含合成文章的資料庫。示範資料只在初始化新資料庫時加入，之後的啟動會重用既有內容。

| 介面 | 本機預設位址 |
| --- | --- |
| Telnet | `127.0.0.1:2323` |
| SSH | `127.0.0.1:2222` |
| Web | `http://127.0.0.1:8080/` |

建立首位站務兼系統管理員：

```sh
docker compose run --rm athena bootstrap operator
ssh -p 2222 operator@127.0.0.1
```

容器首次啟動會在持久化的 `/data` 產生 SSH 主機金鑰。SQLite 與金鑰共用 `athena-data` named volume，重新建立容器會保留。可透過 `ATHENA_TELNET_PORT`、`ATHENA_SSH_PORT` 和 `ATHENA_WEB_PORT` 調整主機端連接埠。

```sh
docker compose run --rm athena check
docker compose run --rm athena backup /data/athena-backup.sqlite
docker compose down
```

上列停止指令會保留 volume。Docker 映像以 UID/GID 10001 執行，若改用主機 bind mount，資料目錄需允許此身分讀寫。完整維運見 [單機維運](OPERATIONS.md)。

## SQLite 資料庫

```sh
go run ./cmd/athena -db ./athena.sqlite
```

首次啟動會建立空資料庫並套用目前 schema（版本 14）。既有資料庫透過版本化 migration 保留原看板、文章與帳號 ID，並補上看板名稱、分類、說明、狀態與系統管理員角色。後續 migration 亦建立推文、文章生命週期、個人閱讀、精華區及舊站來源對照；詳見 [資料模型](ARCHITECTURE.md#sqlite-資料模型與遷移)。若要在新檔案放入內嵌的合成資料，加上 `-demo`。重啟時會重用現有資料庫，示範資料只在初始化時寫入一次。Telnet 工作階段只讀取公開看板與可見文章。

## SSH 會員與站務

SSH 指令模式輸入 browse，可使用與 Telnet 共用的閱讀選單；上下鍵、Enter、左鍵、PgUp/PgDn 及 Q，C 開啟分類。Q 返回 SSH 指令模式，既有會員寫入指令保留。

先以主機管理員建立首位站務兼系統管理員。密碼由終端隱藏輸入。SSH 使用 UTF-8 與你提供的主機金鑰。

```sh
ssh-keygen -t ed25519 -N '' -f ./athena_host_key
go run ./cmd/athena -db ./athena.sqlite bootstrap operator
go run ./cmd/athena -db ./athena.sqlite -ssh-listen 127.0.0.1:2222 -ssh-key ./athena_host_key
ssh -p 2222 operator@127.0.0.1
```

站務用 `invite` 發邀請碼（24 小時有效），讀者從 `ssh -p 2222 register@127.0.0.1` 註冊。設定新密碼時，站務輸入 `reset-code 帳號`，會員從 `ssh -p 2222 reset@127.0.0.1` 使用一次性重設碼（30 分鐘有效）。重設後舊工作階段失去權限。系統管理員帳號的復原需由兼任系統管理員的站務操作。SSH 內輸入 `help` 查看指令。

## 發文與板務

`boards` 列出看板，`list 看板編號` 列出文章，`read 文章編號` 讀取內容。會員用 `post 看板編號` 發文、用 `reply 主文編號` 回覆，內文以單獨一行句點送出。

系統管理員可用 `staff 帳號 on`／`staff 帳號 off` 任免站務；被任免者須重新登入。站務用 `mkboard public` 或 `mkboard members` 建板，用 `moderator 看板編號 帳號` 指派板主、`unmoderator 看板編號 帳號` 取消指派；同一會員可管理多個受指派看板。板主可用 `hide 文章編號` 和 `restore 文章編號` 更新自己管理看板的文章，並用 `audit 文章編號` 查看板務紀錄。

維運步驟見 [單機維運](OPERATIONS.md)。舊資料預檢與匯入見 [舊站資料匯入](LEGACY.md)。

會員可用 push／boo／comment 文章編號新增推、噓或中立留言，以 reactions 文章編號查詢推文；推文獨立保存，不修改原文。

板主可透過 delete／undelete 文章編號進行邏輯刪除及復原，與 hide／restore 隱藏分開；audit 查詢操作原因與紀錄。原文、回覆與推文均保留，不提供永久清除指令。

## Web 公開閱讀

啟動時加上 `-web-listen 127.0.0.1:8080`。瀏覽 `http://127.0.0.1:8080/` 可查看公開看板。Web 和 Telnet 使用相同的訪客讀取規則。公開閱讀介面使用內嵌 HTML 模板與原生 CSS，不需要 JavaScript。可從公開看板進入文章列表及文章，透過頁首導覽返回看板；手機版導覽會隨螢幕寬度換行；文章內文使用等寬字型、保留空白與原始換行，長行可水平捲動；全形／寬字元以共用終端欄寬規則配置兩格，合成「終端編碼測試」文章提供框線範例。鍵盤可使用 Tab 選取連結、Enter 開啟，首個焦點提供「跳至主要內容」。文章顯示作者及時間（UTC）、ANSI 前景／背景色（含 256 色、RGB）、粗體、斜體、底線、刪除線與反白；其他樣式不呈現。HTTP/HTTPS 網址可直接點選。推、噓及留言依原始順序顯示於文章下方，不改動原文。看板與文章列表固定每頁 20 筆，以 `?page=2` 等頁碼切換。首頁無項目時顯示空清單；不存在的後續頁回傳 404，無效頁碼回傳 400。看板依 ID、文章依舊站索引順序後接新文章 ID 排序；`/boards/{id}` 與 `/articles/{id}` 永久連結不受分頁影響。頁首「搜尋」可依看板名稱／標題、文章標題、作者、內文或日期查詢；終端使用 S，欄位 1–5 對應上述順序。文字採 SQLite 字串包含比對（ASCII 不分大小寫，繁中依原字串），日期為 UTC `YYYY-MM-DD` 精確比對。搜尋結果固定每頁 20 筆，沿用目前訪客或會員的閱讀權限。

### Web 會員登入

預設 HTTP 維持公開唯讀。正式會員登入使用 HTTPS：在 `-web-listen` 之外，指定 `-web-tls-cert` 及 `-web-tls-key`，瀏覽 `https://` 站台。Web 與 SSH 共用帳號、密碼與閱讀權限。

僅在隔離的本機測試，可加上 `-web-local-http`，或使用 `ATHENA_WEB_LOCAL_HTTP=1 docker compose up -d --build`（Compose 預設僅發布至主機回環位址）；此模式不加密傳輸，不應用於正式站或真實帳號。不可與 HTTPS 同時啟用。

登入工作階段期限為 12 小時，登出即撤銷；重啟服務亦需重新登入。帳號密碼重設及權限世代變更沿用 SSH 的撤銷規則。瀏覽器使用 HttpOnly、SameSite=Strict Cookie，HTTPS 模式另設 Secure；登入及登出採 POST 與標準跨來源保護。未登入或工作階段失效時仍可公開閱讀。登入後可在看板列表底部發表文章，在主文下方回覆或新增推／噓／留言；頁首「站內信」可查看收件匣、閱讀及寄送。Web 與 SSH 共用文章與站內信領域操作、內容限制及資料，Telnet 維持唯讀。

會員可從 Web 頁首「在線會員」或 SSH 指令 `online` 查看有效登入的會員帳號名稱。同一會員多重連線只列一次。SSH 斷線、登出或期限到達後不再計入該工作階段；Web 使用既有 12 小時登入期限，關閉分頁或 HTTP 連線不等同登出。重設密碼或權限世代變更後舊工作階段不列入名單。訪客及 Telnet 不提供在線名單。

會員可在看板加入／取消我的最愛，在文章加入／取消收藏、標為已讀或未讀、手動儲存 0–100% 閱讀進度；頁首「個人閱讀」集中顯示收藏。已讀與進度為獨立狀態，依會員保存於 SQLite，Web 與 SSH 共用。SSH 指令：`favorites`、`favorite 看板編號 on/off`、`collections`、`collect 文章編號 on/off`、`reading 文章編號`、`markread 文章編號 on/off`、`progress 文章編號 0-100`。

### Web 板主與站務管理

受指派板主可在該看板文章下方進行隱藏／恢復顯示、邏輯刪除／復原刪除，必須填寫原因。板主與站務可查看既有板務稽核紀錄（UTC）。站務可由「站務管理」建立看板，在看板頁「管理看板」更新名稱、標題、分類、說明、狀態與指派／取消板主；系統管理員可指派或取消站務。站務不會自動取得所有看板板主權限，與 SSH 共用既有領域規則。管理結果立即反映於公開閱讀；永久清除不在此介面。

### 精華區

每個看板有獨立樹狀精華區。Web 看板頁「精華區」及 Telnet／SSH 文章清單的 A 鍵可進入分類，採原有閱讀規則。受指派板主可新增、改名、移除空分類及收錄／取消收錄同看板文章。收錄是連結原文章永久 ID，不複製內容；來源隱藏或邏輯刪除時公開精華區同步不顯示，恢復後重新出現。移除收錄不刪除原文章；來源與分類身分的取捨見 [ADR](../docs/adr/0005-archive-live-references.md)。

SSH 指令：`archive 看板編號 分類編號`（0 為根目錄）、`archive-mkdir 看板編號 上層編號`、`archive-rename 看板編號 分類編號`、`archive-rmdir 看板編號 分類編號`、`archive-add`／`archive-detach 看板編號 分類編號 文章編號`。Telnet 維持唯讀。

## 站內信

登入 SSH 後用 `send 帳號` 寄給一位會員，`inbox` 查看自己的收件匣，`mail 信件編號` 開啟信件。主旨最多 120 字，內文最多 16 KiB。

## 即時通訊（R26）

會員使用 Web 頁首「即時通訊」，或 SSH 指令 `waterball 帳號 訊息`、`talk 帳號 訊息`、`room join`／`room leave`、`chat 訊息`、`messages`。Web 按「接收新訊息」、SSH 輸入 `messages` 取得待收訊息，接收後移除該批訊息；目前採主動接收而非伺服器推播。水球與私談需對方在線，聊天室須先加入。訊息限 120 字，每位會員最多暫存 100 則；佇列滿時拒絕寄送。站務可用 `mute 帳號 on/off` 或 Web 通訊管理禁言／解除禁言。

即時訊息不寫入 SQLite 或站內信。會員多重連線共享待收訊息及聊天室狀態；完全離線後再次登入不延續舊訊息或聊天室參與。禁言為程序內管理狀態，重啟清空。Telnet 不提供即時通訊。

## 瀏覽器 BBS 終端（R27）

使用 HTTPS 會員站台登入後，選擇頁首「BBS 終端」。點選畫面後可用方向鍵、Enter、PgUp/PgDn、C、A、Q，或使用同頁按鈕；搜尋使用欄位與關鍵字表單。欄數 40–240、列數 10–100，預設 80×24，可透過「調整尺寸」重新排版。畫面採既有 ANSI 色彩呈現與逐次 HTTPS 表單操作，不需額外終端代理或 SSH 連線。離站清除瀏覽狀態，Web 登出清除登入工作階段；普通 HTTP 不提供會員終端。終端為會員閱讀介面，寫入仍使用既有 Web/SSH 操作；Telnet 保持訪客唯讀。

### 訪客復古閱讀

首頁「復古閱讀」或 `/retro` 可在 HTTP／HTTPS 直接使用共用 BBS 閱讀選單，不需要登入。畫面採 Athena 自有的終端配色、等寬字型、預設 80×24；按鍵與尺寸設定同會員終端。即使已登入，復古閱讀仍只顯示訪客可見的公開內容；不發文、不寫入個人閱讀狀態。點選「現代閱讀」返回一般網頁，Q 離站會清除復古導覽狀態。復古狀態與會員登入隔離，以 Cookie 識別、30 分鐘到期、最多 256 個工作階段，不跨程序重啟保存。

## 公開唯讀 API 與 Feed（R28）

公開看板可透過 `GET /api/v1/boards?page=1` 取得清單、`GET /api/v1/boards/{id}/articles?page=1` 取得文章清單、`GET /api/v1/articles/{id}` 取得文章。JSON 清單包含 `entries`、`page`、`has_next`，每頁 20 筆，超出最後一頁回傳 404，項目提供 `id`、`title`、`url`；文章另提供 `board_id`、`author`、`body`、`created_at`（Unix 秒，未知為 null）。連結使用既有永久 ID 與 HTML 路徑。

公開看板提供 `/boards/{id}/atom.xml?page=1` 與 `/boards/{id}/rss.xml?page=1`，使用相同文章排序與分頁，正式站台與 HTTPS 反向代理使用 `-web-public-origin https://bbs.example.org` 指定公開 HTTP(S) origin，未指定時依目前請求的站台主機及協定產生連結；RSS 及 Atom 提供頁面導航。來源沒有日期時，RSS 省略日期、Atom 使用 Unix epoch 表示未知。所有端點固定使用訪客讀取規則，不因登入會員而擴大範圍；不提供內部寫入、私信或管理 API。

## 驗證

```sh
go build -o /tmp/athena ./cmd/athena
go test -race ./...
go vet ./...
test -z "$(gofmt -l cmd internal)"
```

`internal/app/fixtures/boards.json` 宣告文章的來源編碼。公告以 Big5 儲存並含 ANSI 色彩，編碼測試文章以 UTF-8 儲存並含 Big5 無法表示的字元。測試會檢查兩種輸出模式、訪客瀏覽、文章翻頁、全形字換行、轉碼例外、SQLite 重啟持久性與讀取權限。

### 容器端到端驗收

在具 Docker Compose、Python 3（POSIX PTY）及 OpenSSH client 的環境執行：

```sh
python3 -m unittest discover -s tests -p 'test_smoke_terminal.py'
python3 tests/docker_smoke.py --platform linux/arm64
python3 tests/docker_smoke.py --platform linux/amd64
```

若已有基準版的本機映像，另可使用 `python3 tests/docker_smoke.py --baseline-image <image>`，先由基準映像建立資料，再切換至新映像使用相同資料卷。

此測試使用獨立映像名稱、Compose 專案及臨時資料卷；以合成帳號與文章驗收空站、Big5/UTF-8 Telnet、Web、SSH 註冊與發文、站內信、備份還原、健康檢查、SIGTERM 正常關閉，以及容器重建後的 SQLite 資料與主機金鑰。AMD64 在 ARM64 主機執行時為模擬或轉譯驗收。測試只清理自己的容器與資料卷，不會停止或重用展示服務。

[第一版的範圍與決策](../docs/adr/0001-go-telnet-first-milestone.md)
