# M1 驗收紀錄

## R01 — 重構前基準（#11）

- 基準提交：`63c0991810ade7c9c1dc71049c225057b3dab658`；Go/Docker 程式碼與 `c6f4699eb5ecc2780fffe54a7bfed3efe13edcfc` 相同。遠端 Draft !4、!5 SHA 已核對。
- Go 1.27.4 darwin/arm64：`go build`、`go test -race ./...`、`go vet ./...`、`gofmt -l .` 通過。
- SQLite migration 版本：5（catalog、account、board、legacy、mail）。
- Docker 29.8.2、ARM64：以獨立 Compose 專案、映像 `athena-go:m1-baseline-63c0991` 及合成資料通過空站、雙編碼 Telnet、Web、SSH 登入及發文、站務 bootstrap、backup/check；重建後資料與 SSH 主機金鑰保留。未更動展示容器。
- 既有待修問題：#17（Telnet 可見性）、#18（ANSI 狀態）；未混入純搬移。
- 未驗證：AMD64、真實舊站備份、人工終端畫面及部署。以上為本機基準，不代表新 SHA 的 CI。
