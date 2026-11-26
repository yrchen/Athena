# Athena Go 整合驗收紀錄（R01–R29）

截至 2026-11-26，`feature/10-docker-package` 已整合 R01–R29；這是候選版的實作狀態，不是正式發布或部署狀態。原始範圍及驗收條件見 [工作項目](REFACTORING-WORK-ITEMS.md)，各介面的使用方式見 [Go README](../athena-go/README.md)。

## 版本與交付

- 合併後的整合 SHA：`501020f8b5b8ba1233089d02005578e5f1c6300e`，[CI #6955](https://gitlab.atcity.org/yrchen/Athena/-/pipelines/6955) 通過。
- R29 審查與本機驗證 SHA：`533f5678a4e12c52ce98b9a0aeb3807b24d60a88`，[MR !30](https://gitlab.atcity.org/yrchen/Athena/-/merge_requests/30) CI #6954 通過；合併後 Git tree 比對一致。
- 「已合併」表示程式碼進入整合分支，不代表原始 GitLab 議題自動關閉、已合併至預設分支或已正式發布。

| 階段 | 已整合範圍 | 合併 MR／最後整合 SHA |
| --- | --- | --- |
| M1 R01–R06 | 模組化、SQLite 契約、終端與跨介面回歸 | !6／`8e822e63`；[M1 驗收](M1-VALIDATION.md) |
| M2 R07–R10 | 看板與角色、永久 ID、推文、內容生命週期 | !8–!11／`d5cb5753` |
| M3 R11–R12 | 共用終端導覽、尺寸與分頁 | !12–!13／`99323fe5` |
| M4 R13–R16 | Web 公開閱讀、文章渲染、分頁、搜尋 | !14–!17／`a610492c` |
| M5 R17–R20 | HTTPS 會員、寫入、個人閱讀及板務 | !18–!21／`7e84f03a` |
| M6 R21–R24 | 精華區、公開內容及會員／私有資料匯入 | !22–!25／`c6cb1a25` |
| M7 R25–R27 | 在線會員、即時通訊及瀏覽器 BBS 終端 | !26–!28／`1347f35b` |
| M8 R28–R29 | 公開 API／Feed、發布候選版及維運演練 | !29–!30／`501020f8` |
| M8 R30 | 正式版本發布 | [#42](https://gitlab.atcity.org/yrchen/Athena/-/issues/42)，待個別授權 |

## 驗證證據與範圍

| 驗證 | 對應版本與實際結果 |
| --- | --- |
| GitLab CI | `501020f8` 的 #6955 通過；`go build`、`gofmt`、`go test -race -count=1 ./...`、`go vet`。 |
| 本機 | `533f5678` 的 Go build/race/vet/gofmt、Python 終端 harness 通過。 |
| 容器 | `533f5678` 的 ARM64 原生及 AMD64 模擬 Docker smoke 通過；含空站、雙編碼 Telnet、SSH 會員／站內信、公開 Web、持久化、健康檢查、SIGTERM 正常關閉及獨立資料庫還原。 |
| 同資料卷升級 | ARM64 R23 `02816d1` → R29 `533f5678` 合成資料演練通過，文章、帳號、站內信、SSH 主機金鑰及備份保留；獨立資料庫還原耗時 0.74 秒。 |
| 乾淨資料卷復原 | ARM64 R29 `533f5678` 額外人工演練通過，原隔離 volume 移除後以合成快照及原測試 SSH 主機金鑰還原；SQLite check、文章、會員登入、站內信、健康狀態通過，耗時 5.67 秒。見 MR !30 驗證留言。 |
| 瀏覽器 | R27 `5b4c8107` 本機 Chromium、測試 HTTPS 憑證及合成會員，登入、Enter、40×10 尺寸、PageDown、Q、CSS 通過；非正式站驗收。 |

所有演練使用合成資料。上述資料庫還原時間僅代表該次測試資料量與環境，不是正式環境復原時間保證。

## 尚未執行或未驗證

- R30 正式 Git tag、版本化雙架構 Registry 映像與 Release Notes 發布尚未執行；部署不會隨映像發布自動進行。
- 尚未在原生 AMD64 主機執行 Docker smoke，AMD64 模擬結果不可替代真機驗收。
- 正式站 HTTPS 反向代理、正式環境及真實舊站備份尚未驗證；舊站私有資料只支援已確認的 CSV 對照，不代表任意二進位格式已支援。
- 臨時 Web 工作階段、在線狀態與即時通訊不跨程序重啟保存；Telnet 始終維持訪客唯讀。

發布及復原步驟見 [單機維運](../athena-go/OPERATIONS.md)，資料來源範圍見 [舊站資料匯入](../athena-go/LEGACY.md)。
