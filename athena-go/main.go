package main

import (
	"context"
	"embed"
	"flag"
	"io/fs"
	"log"
	"net"
	"time"
)

//go:embed fixtures
var fixtures embed.FS

func main() {
	addr := flag.String("listen", "127.0.0.1:2323", "Telnet 監聽位址")
	database := flag.String("db", "", "SQLite 檔案路徑，省略時使用記憶體示範站")
	demo := flag.Bool("demo", false, "以合成資料初始化新資料庫")
	flag.Parse()

	var seed fs.FS
	if *demo || *database == "" {
		seed = fixtures
	}
	ctx := context.Background()
	catalog, err := openCatalog(ctx, *database, seed, log.Printf)
	if err != nil {
		log.Fatal(err)
	}
	defer catalog.Close()
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	log.Printf("Athena Telnet %s", listener.Addr())

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go func() {
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(30 * time.Minute))
			runSession(ctx, conn, catalog, log.Printf)
		}()
	}
}
