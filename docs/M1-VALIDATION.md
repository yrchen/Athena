# M1 驗收紀錄

## R01 — 重構前基準（#11）

- 基準提交：`63c0991810ade7c9c1dc71049c225057b3dab658`；Go/Docker 程式碼與 `c6f4699eb5ecc2780fffe54a7bfed3efe13edcfc` 相同。遠端 Draft !4、!5 SHA 已核對。
- Go 1.27.4 darwin/arm64：`go build`、`go test -race ./...`、`go vet ./...`、`gofmt -l .` 通過。
- SQLite migration 版本：5（catalog、account、board、legacy、mail）。
- Docker 29.8.2、ARM64：以獨立 Compose 專案、映像 `athena-go:m1-baseline-63c0991` 及合成資料通過空站、雙編碼 Telnet、Web、SSH 登入及發文、站務 bootstrap、backup/check；重建後資料與 SSH 主機金鑰保留。未更動展示容器。
- 既有待修問題：#17（Telnet 可見性）、#18（ANSI 狀態）；未混入純搬移。
- 未驗證：AMD64、真實舊站備份、人工終端畫面及部署。以上為本機基準，不代表新 SHA 的 CI。


## R02–R06 — 重構後回歸

- R02：編碼、80×24 排版與按鍵解析移入純邏輯套件，既有雙編碼、ANSI、全半形、翻頁測試維持。
- R03–R04：SQLite migration 仍為 5；領域服務負責非儲存規則（含驗證碼生命週期）；SQLite 原交易及 SQL 可見性條件保留；通過舊版 migration／rollback、帳號、板務、站內信、舊站預檢匯入及備份還原測試。
- R05：獨立 `cmd/athena`、app、Telnet／SSH／Web；Dockerfile、CI 及操作文件同步。Go package 無循環相依；領域與 transport 不匯入 SQLite 或 database/sql。
- R06：可重現的 [Docker smoke](../athena-go/tests/docker_smoke.py) 使用隔離專案與合成資料，驗收兩種 Telnet 編碼、Web、OpenSSH、邀請註冊、發文、站內信及 backup/check；重建後文章、會員、信件與 SSH 主機金鑰保留。原生 ARM64 已通過中間版本；腳本另支援 `--baseline-image` 驗證既有 volume 跨映像升級，切換後重新驗證雙編碼 Telnet 與 SSH 發文；新版完整 smoke 仍須單獨執行。未執行真實備份、人工畫面驗收或正式部署。最終 SHA 與架構別結果記錄於 MR。
- #17、#18 於 M1 純重構之後分別實作：文章重繪重新確認訪客讀取權限、終端樣式採有限狀態。正常讀取及常見 SGR 樣式回歸已建立；不宣稱原缺陷重現或非標準 SGR 完整相容性。Issue 結案依實際 MR 狀態。
- 最終提交的本機與 GitLab CI 證據記錄於對應 issue／MR，避免將重構前或中間 SHA 的結果當成最終驗收。

- 中間 SHA 的一次煙霧測試在 macOS 的 PTY 子程序清理停於 waitpid；程序取樣確認為測試工具的無界等待，隔離容器及 volume 已清理。修正為先關閉 PTY、限時回收／終止子程序，新增忽略 SIGTERM 的合成子程序回歸測試。此失敗不計為通過；最終重跑另記於 MR。
