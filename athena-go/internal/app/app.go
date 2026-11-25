package app

import (
	"context"
	"crypto/tls"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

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
	webAddr := flag.String("web-listen", "", "Web 監聽位址")
	webOrigin := flag.String("web-public-origin", "", "公開 Feed 站台網址，例如 https://bbs.example.org")
	webCert := flag.String("web-tls-cert", "", "Web HTTPS 憑證")
	webKey := flag.String("web-tls-key", "", "Web HTTPS 私鑰")
	webLocal := flag.Bool("web-local-http", false, "僅供隔離本機測試的 HTTP 會員登入")
	keyFile := flag.String("ssh-key", "", "SSH 主機私鑰檔案")
	legacyRoot := flag.String("legacy-root", "", "舊站備份唯讀目錄")
	legacyFormat := flag.String("legacy-format", "", "舊站備份格式")
	flag.Parse()
	if *webOrigin != "" {
		u, err := url.Parse(*webOrigin)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || u.ForceQuery {
			return errors.New("公開站台網址須為 HTTP(S) origin")
		}
		*webOrigin = strings.TrimSuffix(u.String(), "/")
	}
	if (*webCert == "") != (*webKey == "") || (*webCert != "" && *webLocal) {
		return errors.New("Web HTTPS 須同時指定憑證與私鑰，且不能與本機 HTTP 同時啟用")
	}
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
	case flag.NArg() == 2 && flag.Arg(0) == "health":
		return probeHealth(ctx, flag.Arg(1))
	case flag.NArg() == 2 && flag.Arg(0) == "backup":
		return sqlite.BackupDatabase(ctx, *database, flag.Arg(1))
	case flag.NArg() == 1 && flag.Arg(0) == "check":
		return sqlite.CheckDatabase(ctx, *database)
	case flag.NArg() != 0 && flag.Arg(0) != "import" && !(flag.NArg() == 3 && flag.Arg(0) == "import-private") && !(flag.NArg() == 2 && flag.Arg(0) == "import-members") && (flag.NArg() != 2 || flag.Arg(0) != "bootstrap"):
		return errors.New("管理指令：bootstrap 帳號、backup 目的檔案、health URL、check、preflight 看板、import 看板、import-members 對照表或 import-private 類型 對照表")
	}
	var seed fs.FS
	if *demo || *database == "" {
		seed = fixtures
	}
	c, err := openStation(ctx, *database, seed, log.Printf)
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

	if flag.Arg(0) == "import-private" {
		file, err := os.Open(flag.Arg(2))
		if err != nil {
			return err
		}
		defer file.Close()
		report, err := c.ImportLegacyPrivate(ctx, flag.Arg(1), file)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(report)
	}

	if flag.Arg(0) == "import-members" {
		file, err := os.Open(flag.Arg(1))
		if err != nil {
			return err
		}
		defer file.Close()
		report, err := c.ImportLegacyMembers(ctx, file)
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

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	var servers sync.WaitGroup
	defer func() { stop(); servers.Wait() }()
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
		servers.Add(1)
		go func() {
			defer servers.Done()
			serveConnections(ctx, "SSH", listener, 32, func(conn net.Conn) {
				sshtransport.Serve(ctx, conn, config, c)
			})
		}()
	}

	if *webAddr != "" {
		listener, err := net.Listen("tcp", *webAddr)
		if err != nil {
			return err
		}
		defer listener.Close()
		handler := web.Handler(c.GuestReader(), *webOrigin)
		var tlsConfig *tls.Config
		if *webCert != "" {
			certificate, err := tls.LoadX509KeyPair(*webCert, *webKey)
			if err != nil {
				return err
			}
			tlsConfig = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
			handler = web.MemberHandler(c, true, *webOrigin)
		} else if *webLocal {
			handler = web.MemberHandler(c, false, *webOrigin)
		}
		web := &http.Server{
			Handler: handler, TLSConfig: tlsConfig, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
			WriteTimeout: 15 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 * 1024,
		}
		defer func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := web.Shutdown(shutdownCtx); err != nil {
				web.Close()
			}
		}()
		log.Printf("Athena Web %s", listener.Addr())
		go func() {
			var err error
			if tlsConfig != nil {
				err = web.ServeTLS(listener, "", "")
			} else {
				err = web.Serve(listener)
			}
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("Web: %v", err)
			}
		}()
	}

	serveConnections(ctx, "Telnet", telnet, 128, func(conn net.Conn) {
		conn.SetDeadline(time.Now().Add(30 * time.Minute))
		telnettransport.RunSession(ctx, conn, c.GuestReader(), log.Printf)
	})
	return nil
}

func serveConnections(ctx context.Context, name string, listener net.Listener, capacity int, handle func(net.Conn)) {
	log.Printf("Athena %s %s", name, listener.Addr())
	slots := make(chan struct{}, capacity)
	var active sync.WaitGroup
	ctx, cancel := context.WithCancel(ctx)
	stopAccept := context.AfterFunc(ctx, func() { listener.Close() })
	defer stopAccept()
	defer func() { cancel(); active.Wait() }()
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
			active.Add(1)
			go func() {
				defer active.Done()
				stopConn := context.AfterFunc(ctx, func() { conn.Close() })
				defer stopConn()
				defer func() { <-slots }()
				defer conn.Close()
				handle(conn)
			}()
		default:
			conn.Close()
		}
	}
}

func probeHealth(ctx context.Context, target string) error {
	client := &http.Client{Timeout: 3 * time.Second}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("健康檢查 HTTP %d", response.StatusCode)
	}
	return nil
}
