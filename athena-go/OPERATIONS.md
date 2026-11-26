# 單機維運與釋出驗收

本文件適用於 R29 整合候選版；實際演練證據、版本與未驗證事項見 [整合驗收紀錄](../docs/INTEGRATED-VALIDATION.md)。目前尚未正式發布或部署。

## 部署

以候選 commit 建置執行檔，準備可持久化的目錄，將 SQLite、SSH 主機金鑰及服務啟動設定放在站務管理的受保護位置。初次啟動及建立首位站務的方式見 [README](README.md)。範例位址使用本機 loopback。

## 容器維運

Docker Compose 版以 named volume 保存 `/data/athena.sqlite` 和 SSH 主機金鑰 `/data/ssh_host_ed25519_key`。主要維運指令如下，於 `athena-go/` 執行。

```sh
docker compose run --rm athena backup /data/new.sqlite
docker compose run --rm athena -db /data/new.sqlite check
```

快照會存在資料 volume。依單機備份流程另行保存到受保護的備份位置，並保存主機金鑰及 Compose 設定。還原前停止服務，將快照副本與原主機金鑰放入乾淨的 volume 再啟動。保留前一版映像以便版本回復。

## 備份與還原

1. 執行 `./athena -db /srv/athena/athena.sqlite backup /safe/new.sqlite`。指令建立一致性快照、驗證資料庫，並拒絕覆寫目的檔案。同步保存同一套啟動設定及 SSH 主機金鑰。備份檔只能由授權的站務讀取。
2. 在乾淨目錄還原備份副本、原啟動設定及主機金鑰。使用 `./athena -db /restore/athena.sqlite check` 驗證完整性與外鍵。
3. 以還原資料啟動服務。比對會員、看板、主文、回覆與板務狀態，並量測從開始還原到流程可用的時間。

## 升級與回復

1. 停止會寫入的服務，確認前一版執行檔、啟動設定與升級前快照都可用。
2. 使用新版開啟資料庫並執行遷移，驗證公開看板、會員登入和板務流程。
3. 若要回復，停止新版並保存現況供診斷。用升級前快照還原到乾淨目錄，再用對應的前一版執行檔啟動。重跑該版的關鍵流程，確認資料沒有因直接降轉 schema 而受損。

## 候選版本的證據

記錄候選 commit、GitLab CI、實際終端用戶端的 80×24 Big5／UTF-8 畫面、SSH 會員發文與板務、重啟、資料核對、還原時間及回復結果。CI 與本機測試使用合成資料。

## Web 會員連線

公開 HTTP 預設不接受會員登入。正式站啟用會員功能時使用 `-web-tls-cert` 與 `-web-tls-key` 指定有效 TLS 憑證及私鑰，並以 HTTPS 連線；憑證與私鑰應由維運者管理、不得提交至版本庫。`-web-local-http`／`ATHENA_WEB_LOCAL_HTTP=1` 僅供隔離合成資料測試。工作階段僅存在程序記憶體，服務重啟後需重新登入。正式站依 [重構規劃](../docs/REFACTORING.md) 使用 HTTPS 反向代理；代理端也以 HTTPS 連至 Athena 的 TLS 監聽位址，驗證上游憑證及主機名稱，保留外部 Host 供瀏覽器同來源檢查。後端監聽限制於代理可達的私有網路，不使用本機 HTTP 測試模式。

## R29 候選版演練

在乾淨 worktree 固定候選 SHA，依序執行：

```sh
git rev-parse HEAD
cd athena-go
go build ./...
go test -race -count=1 ./...
go vet ./...
test -z "$(gofmt -l .)"
python3 -m unittest discover -s tests -p 'test_smoke_terminal.py'
python3 tests/docker_smoke.py --platform linux/arm64
python3 tests/docker_smoke.py --platform linux/amd64
```

在 ARM64 主機上的 AMD64 容器屬模擬或轉譯環境，不能視為原生 AMD64 驗收。可另外指定 `--baseline-image` 使用已保留的上一版本機映像，在同資料卷驗證升級；演練只使用合成資料與獨立 Compose 資源。記錄兩架構的實際映像與執行環境、最終 SHA、CI、回歸、備份還原時間，以及未執行項目。正式發布及 Registry 推送另依發布授權執行。此腳本還原至獨立資料庫檔，但沿用合成資料卷與 SSH 主機金鑰；另有一次 ARM64 合成資料乾淨 volume 災難復原演練通過（見整合驗收紀錄）。正式站仍須自行驗證備份、回復與 HTTPS 反向代理。

`GET /healthz` 為不含站台內容的健康探測，資料庫可讀時回傳 200，失敗回傳 503；預設容器以 `athena -db /data/athena.sqlite health http://127.0.0.1:8080/healthz` 探測。HTTPS 容器應將 HEALTHCHECK 改為對應 HTTPS URL，並確保探測程序信任維運方的憑證鏈及主機名稱。健康探測非完整性檢查，不取代維護期間的 `check`。

SIGTERM/SIGINT 會關閉終端監聽與既有連線，Web 最多等待 10 秒結束現有請求，再關閉資料庫。Compose 停止等待時間建議至少 15 秒。不要直接刪除資料卷。

反向代理範例（Nginx，外部站台與後端皆使用 TLS）：

```nginx
server {
    listen 443 ssl;
    server_name bbs.example.org;
    ssl_certificate /etc/nginx/tls/fullchain.pem;
    ssl_certificate_key /etc/nginx/tls/privkey.pem;
    location / {
        proxy_pass https://athena.internal:8080;
        proxy_ssl_server_name on;
        proxy_ssl_name athena.internal;
        proxy_ssl_verify on;
        proxy_ssl_trusted_certificate /etc/nginx/tls/upstream-ca.pem;
        proxy_set_header Host $host;
    }
}
```

後端使用 `-web-tls-cert`、`-web-tls-key` 與 `-web-public-origin https://bbs.example.org`；憑證、監聽網路及 Docker healthcheck 依實際環境配置。上述為設定範例，需在發布前驗證實際憑證與代理，不將範例視為正式部署證據。
