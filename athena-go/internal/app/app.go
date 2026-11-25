package app

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"athena-go/internal/board"
	"athena-go/internal/legacy"
	"athena-go/internal/storage/sqlite"
	"athena-go/internal/transport/ssh"
	telnettransport "athena-go/internal/transport/telnet"
	"athena-go/internal/transport/web"

	"golang.org/x/crypto/ssh"
	"golang.org/x/term"
)

//go:embed fixtures
var fixtures embed.FS

func Run() error {
	addr := flag.String("listen", "127.0.0.1:2323", "Telnet 監聽位址")
	database := flag.String("db", "", "SQLite 檔案路徑，省略時使用記憶體示範站")
	demo := flag.Bool("demo", false, "以合成資料初始化新資料庫")
	sshAddr := flag.String("ssh-listen", "", "UTF-8 SSH 監聽位址")
	webAddr := flag.String("web-listen", "", "Web 唯讀瀏覽監聽位址")
	keyFile := flag.String("ssh-key", "", "SSH 主機私鑰檔案")
	legacyRoot := flag.String("legacy-root", "", "舊站備份唯讀目錄")
	legacyFormat := flag.String("legacy-format", "", "舊站備份格式")
	flag.Parse()
	if flag.Arg(0) == "preflight" {
		report, err := legacy.Scan(*legacyRoot, *legacyFormat, flag.Args()[1:], nil, nil)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(report)
	}
	if (*sshAddr != "" || flag.NArg() != 0) && *database == "" {
		return errors.New("SSH 與管理指令須指定 -db")
	}
	if (*sshAddr == "") != (*keyFile == "") {
		return errors.New("-ssh-listen 與 -ssh-key 須一起指定")
	}
	ctx := context.Background()
	switch {
	case flag.NArg() == 2 && flag.Arg(0) == "backup":
		return sqlite.BackupDatabase(ctx, *database, flag.Arg(1))
	case flag.NArg() == 1 && flag.Arg(0) == "check":
		return sqlite.CheckDatabase(ctx, *database)
	case flag.NArg() != 0 && flag.Arg(0) != "import" && (flag.NArg() != 2 || flag.Arg(0) != "bootstrap"):
		return errors.New("管理指令：bootstrap 帳號、backup 目的檔案、check、preflight 看板或 import 看板")
	}
	var seed fs.FS
	if *demo || *database == "" {
		seed = fixtures
	}
	c, err := sqlite.Open(ctx, *database, seed, log.Printf)
	if err != nil {
		return err
	}
	defer c.Close()
	if flag.Arg(0) == "import" {
		report, err := c.ImportLegacy(ctx, *legacyRoot, *legacyFormat, flag.Args()[1:])
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(report)
	}

	if flag.NArg() != 0 {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return errors.New("請在終端機輸入站務密碼")
		}
		fmt.Fprint(os.Stderr, "站務密碼: ")
		password, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		if _, err := c.Bootstrap(ctx, flag.Arg(1), string(password)); err != nil {
			return err
		}
		return nil
	}

	telnet, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	defer telnet.Close()

	if *sshAddr != "" {
		key, err := os.ReadFile(*keyFile)
		if err != nil {
			return err
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return err
		}
		listener, err := net.Listen("tcp", *sshAddr)
		if err != nil {
			return err
		}
		defer listener.Close()
		config := sshtransport.Config(ctx, c, signer)
		go serveConnections("SSH", listener, 32, func(conn net.Conn) {
			sshtransport.Serve(ctx, conn, config, c)
		})
	}

	if *webAddr != "" {
		listener, err := net.Listen("tcp", *webAddr)
		if err != nil {
			return err
		}
		defer listener.Close()
		web := &http.Server{
			Handler: web.Handler(c.Reader(board.GuestAccess)), ReadHeaderTimeout: 5 * time.Second,
			WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 * 1024,
		}
		defer web.Close()
		log.Printf("Athena Web %s", listener.Addr())
		go func() {
			if err := web.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("Web: %v", err)
			}
		}()
	}

	serveConnections("Telnet", telnet, 128, func(conn net.Conn) {
		conn.SetDeadline(time.Now().Add(30 * time.Minute))
		telnettransport.RunSession(ctx, conn, c.Reader(board.GuestAccess), log.Printf)
	})
	return nil
}

func serveConnections(name string, listener net.Listener, capacity int, handle func(net.Conn)) {
	log.Printf("Athena %s %s", name, listener.Addr())
	slots := make(chan struct{}, capacity)
	for {
		conn, err := listener.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				log.Printf("%s: %v", name, err)
			}
			return
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				defer conn.Close()
				handle(conn)
			}()
		default:
			conn.Close()
		}
	}
}
