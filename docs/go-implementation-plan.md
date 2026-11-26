# Athena Go 版實作規劃

> 歷史規劃（GitLab #2 初版，2026-11-24）：保留當時的範圍、驗收與決策。現行實作及交付狀態見 [重構規劃](REFACTORING.md) 與 [整合驗收紀錄](INTEGRATED-VALIDATION.md)。

Go 版要成為可長期營運的 Athena 後繼站台。第一個可營運版本以終端看板社群為主，讀者能註冊、登入、發文和回覆，板主能管理看板，站務能備份、還原與升級。完整規劃與決策紀錄由 [GitLab Issue #2](https://gitlab.atcity.org/yrchen/Athena/-/work_items/2) 追蹤。

## 交付順序

| 階段 | 交付及完成條件 | 前置工作 |
| --- | --- | --- |
| [#1 唯讀 Telnet](https://gitlab.atcity.org/yrchen/Athena/-/work_items/1) | 訪客能在 80×24 終端以 Big5 或 UTF-8 瀏覽公開看板與文章。同一篇 Big5 合成文章在兩種模式顯示中文與 ANSI，轉碼不改寫原檔。 | [第一版 ADR](adr/0001-go-telnet-first-milestone.md) |
| [#3 SQLite 與讀取權限](https://gitlab.atcity.org/yrchen/Athena/-/work_items/3) | 建立資料庫及升級流程。公開及會員限定看板在重啟後仍可讀，兩種終端的清單與單篇查詢使用同一套權限。 | #1 |
| [#4 SSH 與帳號](https://gitlab.atcity.org/yrchen/Athena/-/work_items/4) | 建立首位站務，會員在 UTF-8 SSH 用邀請碼註冊、登入，並能重設密碼。 | #3 |
| [#5 發文、回覆與板務](https://gitlab.atcity.org/yrchen/Athena/-/work_items/5) | 會員能發文和回覆，板主可隱藏與恢復文章，站務可建板和指派板主。寫入在重啟後仍可驗證。 | #4 |
| [#6 單機上線演練](https://gitlab.atcity.org/yrchen/Athena/-/work_items/6) | 以全新資料完成首個可營運版本的驗收，並演練備份、還原、升級及回復。 | #5 |
| [#7 舊站公開內容匯入](https://gitlab.atcity.org/yrchen/Athena/-/work_items/7) | 驗證預檢、公開看板與文章的匯入、來源追查及重跑。 | 預檢可平行進行。寫入新版資料庫前完成 #3。 |
| [#8 Web 公開閱讀](https://gitlab.atcity.org/yrchen/Athena/-/work_items/8) | 瀏覽器可讀公開看板清單與文章，沿用終端公開讀取規則。 | #6 |
| [#9 會員站內信](https://gitlab.atcity.org/yrchen/Athena/-/work_items/9) | 會員可收發站內信。清單及直接查詢皆只顯示該會員有權讀取的信件。 | #8 |

唯讀版已在 `764f9ab` 通過 GitLab CI 與本機雙編碼 TCP 測試。實際終端用戶端的 80×24 畫面仍待人工驗收。[Pipeline #6712](https://gitlab.atcity.org/yrchen/Athena/-/pipelines/6712) · [Issue #1 驗證紀錄](https://gitlab.atcity.org/yrchen/Athena/-/work_items/1#note_16693)

## 終端與權限

Go 版在 `athena-go/` 獨立建置。Telnet 的 Big5 與 UTF-8 工作階段一律是 `guest` 完全唯讀。瀏覽不改動內容、已讀標記、帳號或個人偏好。UTF-8 SSH 提供註冊、登入、發文與板務。[終端與寫入權限 ADR](adr/0007-telnet-read-only-ssh-member-access.md)

| 身分 | 首版權限 |
| --- | --- |
| 訪客 | 讀取公開看板與可見文章。 |
| 會員 | 讀取公開及會員限定看板，並可發文及回覆。 |
| 板主 | 在被指派的看板查看、隱藏與恢復文章。 |
| 站務 | 建立看板、指派板主、查看隱藏文章，以及發放邀請碼與重設碼。 |

首位站務由主機管理員建立。邀請碼只能完成一次註冊。密碼重設碼限時且只能使用一次，會員設定新密碼後，舊工作階段失效。

看板或文章的列表、直接編號查詢與後續的 Web 路徑都適用同一套可見性規則。測試包含訪客嘗試直接讀取會員限定文章、會員讀取隱藏文章，以及板主操作未被指派的看板。

## 文章、回覆與儲存

首版採一層回覆，依發表順序排列。隱藏主文時，讀者也無法讀取或直接開啟其回覆。恢復主文後，各則回覆維持原本的隱藏狀態。隱藏及恢復皆保留全文、原排序、操作人、時間和原因。

帳號、看板、文章及板務紀錄使用同一台主機上的 SQLite。實作時讓 Telnet 與 SSH 都呼叫相同的看板與文章讀取規則，將終端輸入輸出與資料庫寫入分開。以交易驗證一次性憑證的使用、發文及板務紀錄，並測試操作中斷或並行時的資料一致性。[單機 SQLite ADR](adr/0008-sqlite-on-single-host.md)

## 舊站資料與相容性

逐項訂定舊站相容承諾。每項 Issue 應記錄舊 C 程式或可重現行為、適用範圍、例外及驗收方式。已有承諾包括雙編碼 Telnet 閱讀及舊站匯入的文章順序與署名。

首階段匯入公開看板與文章。先預檢可讀筆數、缺檔和轉碼例外，再驗證來源格式、文章順序、原作者顯示名、可確認的時間和內文。能回查原始資料及例外。同一份備份重跑不得產生重複文章，新版同名帳號也不會自動取得舊文作者權限。

以合成資料驗證工具，經授權的舊站備份用於實際相容性驗收。由備份確認欄位偏移、格式版本與編碼。舊帳號、密碼和私人信件的匯入另案評估。首個可營運版本可以用全新資料上線。

## 上線驗收

1. 用候選釋出 commit 在乾淨的單機環境完成部署。用合成資料驗證 Telnet 唯讀、SSH 邀請與登入、發文、板務和重啟後的狀態。
2. 從備份還原 SQLite 資料與站台設定，比對還原前後的帳號、看板、主文、回覆及板務狀態，記錄資料檢查結果和實際還原時間。
3. 執行升級及回復演練。驗證回到前一版時能取得相容的應用程式與資料，並重跑上述關鍵流程。
4. 在 GitLab Issue 或 MR 附上同一 commit 的本機測試、GitLab CI 與真實終端驗收。CI 至少包含 Go 格式、建置、競態偵測測試和靜態檢查。真實終端驗收雙編碼、ANSI、欄寬與操作按鍵。

## 後續功能與舊版查證入口

Web 公開唯讀接續首個可營運版本，之後交付會員站內信。聊天室、對外轉信、投票、站幣與遊戲各自依需求排入。這些功能的範圍與外部相依在相應 Issue 確認。

| 功能 | 舊版入口 |
| --- | --- |
| 帳號、進站與權限 | [WD/mbbsd.c](../WD/mbbsd.c)、[SO/register.c](../SO/register.c)、[WD/board.c](../WD/board.c)、[include/perm.h](../include/perm.h) |
| 發文、板務與精華 | [WD/bbs.c](../WD/bbs.c)、[WD/edit.c](../WD/edit.c)、[SO/bm.c](../SO/bm.c)、[WD/announce.c](../WD/announce.c) |
| 站內通訊與轉信 | [WD/mail.c](../WD/mail.c)、[WD/talk.c](../WD/talk.c)、[innbbsd/doc/README](../innbbsd/doc/README) |
| 其他歷史功能 | [WD/menu.c](../WD/menu.c)、[SO/](../SO/)、[game/](../game/) |
| 舊站二進位資料 | [include/struct.h](../include/struct.h)、[WD/cache.c](../WD/cache.c)、[WD/record.c](../WD/record.c) |
