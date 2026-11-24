# Athena Go 版

這是 Athena BBS 的唯讀 Telnet 版本。可使用合成資料體驗，或從 SQLite 檔案讀取公開看板與文章。

## 執行

在此目錄使用 Go 1.25 或更新版本。SQLite 驅動程式需要啟用 CGO 並具備 C 編譯器。以下指令使用記憶體資料庫啟動示範站。

```sh
go run .
```

用支援 ANSI 的 Telnet 用戶端連到 `127.0.0.1:2323`，終端尺寸設為 80×24。先選 Big5 或 UTF-8，並將終端設為相同編碼。預設為 Big5。輸入 `guest` 進入公開看板。

| 按鍵 | 操作 |
| --- | --- |
| ↑、↓ | 選取看板或文章。在文章內翻頁。 |
| Enter、→ | 開啟看板或文章。 |
| PgUp、PgDn、空白鍵 | 在文章內翻頁。空白鍵往下翻。 |
| ← | 返回上層。 |
| Q | 離站。 |

## SQLite 資料庫

```sh
go run . -db ./athena.sqlite
```

首次啟動會建立空資料庫並套用當前 schema。若要在新檔案放入內嵌的合成資料，加上 `-demo`。重啟時會重用現有資料庫，示範資料只在初始化時寫入一次。Telnet 工作階段只讀取公開看板與可見文章。

## 驗證

```sh
go test -race ./...
go vet ./...
```

`fixtures/boards.json` 宣告文章的來源編碼。公告以 Big5 儲存並含 ANSI 色彩，編碼測試文章以 UTF-8 儲存並含 Big5 無法表示的字元。測試會檢查兩種輸出模式、訪客瀏覽、文章翻頁、全形字換行、轉碼例外、SQLite 重啟持久性與讀取權限。

[第一版的範圍與決策](../docs/adr/0001-go-telnet-first-milestone.md)
