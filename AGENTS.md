# Athena 專案工作指南

## 開始工作

- 使用繁體中文與台灣用語。先確認 Git 根目錄、分支、基準 SHA 與工作目錄狀態。開發優先使用獨立 worktree，保留主 checkout 和既有修改。
- 分支工作流程遵循 [git-flow-next](https://git-flow.sh/docs/commands/)。建立分支前先核對 repo 的 Git Flow 設定與基準分支。尚未初始化時，依本次授權的基準作業，將工作流程初始化列為獨立變更。
- 修改 Go 版行為前，讀取 [第一版 ADR](docs/adr/0001-go-telnet-first-milestone.md)。調整站內用語時，查閱並同步更新 [GLOSSARY.md](GLOSSARY.md)。修改舊 C 版安裝或操作流程時，先依 Big5 讀取 [doc/INSTALL](doc/INSTALL)。
- 架構、呼叫關係與程式碼導覽：若目前 checkout 有 `graphify-out/graph.json`，優先使用 `graphify query "<問題>"` 或 `graphify explain "<符號>"` 定位，再以原始碼核對；圖譜缺失或過時時使用原始碼搜尋，或以 graphify 技能建立／更新目前 checkout 的圖譜。
- Graphify 本機設定：`graphify --version` 確認安裝，`graphify hook status` 確認主 checkout 的自動更新 hooks；文件語意變更使用 `$graphify --update`。獨立 worktree 的圖譜各自維護，產物放在忽略的 `graphify-out/`。

## 編碼與文件

- 舊 C 原始碼、設定與站台文字主要使用 Big5，部分檔案含 CP950 擴充或無法解碼的位元組。先檢查檔案編碼，以 Big5 或 CP950 解碼檢視。修改時保留檔案原編碼，遇到解碼例外要保留原始位元組。
- 新增的 Go 原始碼與 Markdown 文件使用 UTF-8。Big5 測試資料保留 Big5 並明確標示編碼。測試與公開產物只使用合成資料。
- 將安裝、執行及驗證步驟放在所屬版本的 README，領域詞彙放在 `GLOSSARY.md`，有取捨且難回復的架構決策放在 `docs/adr/NNNN-主題.md`。用相對連結引用各自的原始文件，程式行為或指令改動時同步更新對應文件。

## 驗證與交付

- 開發工作使用 GitLab Issue 記錄範圍、驗收條件與進度。提交時引用對應的 Issue，並在 Issue 或 MR 附上同一 commit 的 GitLab pipeline 與本機驗證結果。
- 採最小完整修改。修正問題前先追查呼叫端，建立可重現失敗的測試，再驗證修正。Go 版在 `athena-go/` 以 `gofmt` 檢查格式並執行 `go test ./...`，終端行為依 ADR 驗收。
- 回報實際執行的檢查、對應的 Git 版本、未驗證項目與剩餘風險。推送、建立 PR、標示 Ready、合併與部署各依本次授權處理。
