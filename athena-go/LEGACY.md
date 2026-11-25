# 舊站公開內容匯入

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

這個工具只讀取指定的公開看板資料，舊站帳號、私人信件和其他目錄由另外的規劃處理。
