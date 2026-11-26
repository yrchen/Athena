# 舊站資料匯入

新版由三種獨立流程處理公開內容、會員身分及核准的私有資料。以下流程僅以合成資料驗收，真實備份與實際轉移仍須個別授權。

## 公開內容匯入

目前支援 `athena-freebsd-i386`，依 Athena C 原始碼的 FreeBSD i386 小端序配置讀取 512-byte `.BOARDS` 及 `boards/看板/.LIST`、`man/boards/看板/.DIR` 的 128-byte 記錄。其他版型需另行確認。請從唯讀副本作業，逐一指定經授權且已確認公開的看板名稱。

```sh
./athena -legacy-root /backup/athena -legacy-format athena-freebsd-i386 preflight Public
./athena -db ./athena.sqlite -legacy-root /backup/athena -legacy-format athena-freebsd-i386 import Public
```

先檢查預檢的 JSON，內容包含可讀文章數、缺檔、跳過項目與 Big5 解碼例外。看板限制、不明旗標、非一般文章和符號連結會跳過。確認結果後再匯入，建議在寫入服務停止時執行。每篇來源內文目前限 4 MiB。

同看板、同檔名的舊文在重跑時會保留第一次匯入的資料，原始內文雜湊不同時會列入診斷。新版保留舊站索引順序、索引中的短日期和原作者顯示名。能從檔名確認的 Unix 時間另存為時間欄位。署名與新版帳號分開。

### R22 看板設定、分類與精華區

取自 C 版 `include/struct.h` 的 `boardheader`、`SO/admin.c:m_newbrd` 與 `WD/board.c` 的 7-byte 標題前綴（4-byte 分類、空格、2-byte 類型符號）、`WD/record.c:stampdir` 及 `WD/announce.c:a_perm`。支援 FreeBSD i386 的原始看板名稱、辨識後的分類與標題、3×80-byte 說明。未辨識的標題保留原樣；舊旗標、文章上限與保留期保存在來源對照資料中，不對新版自動套用未定義的行為。已匯入且尚未被人工修改的看板補一次 metadata；重跑保留本機修改。名稱衝突不合併不同看板。

精華區預檢循 `man/boards/看板/.DIR` 與 `D%X` 子分類，僅讀取受授權公開看板中一般目錄與文章；有存取限制的項目及未支援的連線、符號連結、異常索引跳過並記錄。預檢增加 `archive_folders`、`archive_readable`；匯入增加 `archive_imported`、`archive_existing`。根目錄轉為「舊站精華區」分類。若同看板一般文章的原始內文雜湊與作者有唯一對照，收錄使用原文章 ID；否則保留獨立精華文章，不混入一般文章清單。來源路徑對照與雜湊負責重跑去重；內文變動列入診斷，不覆寫先前資料。若板主僅取消收錄但分類保留，重跑不重新加入；若已移除舊站分類而再次匯入，重建分類時使用既有來源文章 ID，不新增重複原文。此策略與 [ADR 0005](../docs/adr/0005-archive-live-references.md) 的來源連結原則一致。

合成資料驗收不代表已確認真實站台版型或內容授權；實際備份須另行確認及預檢。

公開內容匯入只讀取指定的公開看板資料；舊站帳號與核准的私人資料使用下列獨立 CSV 流程，不因公開內容驗收而自動匯入。

## 會員遷移（R23）

會員與公開文章匯入分開執行。先備份新站資料庫並完成 `bootstrap`，再由獲授權的管理者確認舊站身分、帳號命名與衝突，準備僅有兩欄的 UTF-8 CSV 對照表（下列為合成資料）：

```csv
source_id,name
42,member42
43,member43
```

`source_id` 是經確認的單一舊站正整數會員 ID；`name` 必須符合新版帳號規則。不要提供舊站密碼、雜湊、權限或其他個人欄位。命名衝突應先由管理者核對並選擇未使用的新版帳號，不可自動合併既有會員。對照表須獨立保護，不納入版本控制。停站維護期間執行：

```sh
go run ./cmd/athena -db /path/to/station.sqlite import-members /path/to/member-map.csv
```

輸出僅含新增及未變更數量。任何格式或身分衝突使整批資料回復；相同對照可重複執行，不會重設已啟用帳號。匯入會員一律無站務或系統管理員權限，亦無有效密碼；管理者透過既有帳號重設流程核對本人並交付一次性重設碼，完成後才可登入。舊站公開文章署名不會因此變更。對照表不是舊站二進位會員檔的通用解析器，真實資料來源版型、身分確認及轉移須個別授權與驗收。

## 私信與個人設定（R24）

各資料類型單獨確認授權與來源版型，由管理者準備 UTF-8 CSV；目前不直接解析舊站私人目錄。先完成來源會員對照，最愛看板另須完成授權公開看板匯入。停站、備份後分別執行（範例均為合成資料）：

```csv
source_id,sender_id,recipient_id,subject,body,sent_at
1,42,43,synthetic subject,synthetic body,1700000000
```

```sh
./athena -db ./athena.sqlite import-private mail /protected/mail.csv
```

私信來源 ID 必須唯一且為正整數；寄件者及收件者使用來源會員 ID，時間使用正整數 Unix 秒數。標題及內文依新版長度與 UTF-8 規則驗證。重跑相同私信不新增副本，來源變動或無對照時拒絕整批。匯入不授予額外閱讀權限。

```csv
member_id,board_name
42,Public
```

```sh
./athena -db ./athena.sqlite import-private favorites /protected/favorites.csv
```

最愛看板須有已匯入的公開看板對照。重跑不恢復會員自行移除的最愛。兩類資料皆整批交易，報告只有新增與未變更數量；確認總數及抽樣結果後才恢復服務。對照表應獨立保護，不納入版本控制。其他歷史功能（個人精華收藏、閱讀進度、舊站個人檔案與其他未對照設定）另行確認格式及優先級，不在本次匯入範圍。真實資料尚未驗證。
