# 舊站公開內容匯入

目前支援 `athena-freebsd-i386`，依 Athena C 原始碼的 FreeBSD i386 小端序配置讀取 512-byte `.BOARDS` 及 `boards/看板/.LIST` 的 128-byte 記錄。其他版型需另行確認。請從唯讀副本作業，逐一指定經授權且已確認公開的看板名稱。

```sh
./athena -legacy-root /backup/athena -legacy-format athena-freebsd-i386 preflight Public
./athena -db ./athena.sqlite -legacy-root /backup/athena -legacy-format athena-freebsd-i386 import Public
```

先檢查預檢的 JSON，內容包含可讀文章數、缺檔、跳過項目與 Big5 解碼例外。看板限制、不明旗標、非一般文章和符號連結會跳過。確認結果後再匯入，建議在寫入服務停止時執行。每篇來源內文目前限 4 MiB。

同看板、同檔名的舊文在重跑時會保留第一次匯入的資料，原始內文雜湊不同時會列入診斷。新版保留舊站索引順序、索引中的短日期和原作者顯示名。能從檔名確認的 Unix 時間另存為時間欄位。署名與新版帳號分開。

這個工具只讀取指定的公開看板資料，舊站帳號、私人信件和其他目錄由另外的規劃處理。
