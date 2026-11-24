package main

import (
	"embed"
	"flag"
	"log"
	"net"
	"time"
)

//go:embed fixtures
var fixtures embed.FS

func main() {
	addr := flag.String("listen", "127.0.0.1:2323", "Telnet 監聽位址")
	flag.Parse()

	boards, err := loadBoards(fixtures, log.Printf)
	if err != nil {
		log.Fatal(err)
	}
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
			runSession(conn, boards)
		}()
	}
}
