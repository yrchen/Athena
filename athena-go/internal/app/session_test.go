package app

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"athena-go/internal/transport/telnet"

	"golang.org/x/text/encoding/traditionalchinese"
)

func TestGuestReadsBig5Article(t *testing.T) {
	path := filepath.Join(t.TempDir(), "athena.sqlite")
	catalog, err := openStation(t.Context(), path, fixtures, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	defer catalog.Close()
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct {
		name  string
		input string
		big5  bool
	}{
		{"default Big5", "\r\n", true},
		{"UTF-8", "2\r\x00", false},
	} {
		t.Run(mode.name, func(t *testing.T) {
			server, client := net.Pipe()
			defer client.Close()
			defer server.Close()
			if err := client.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
				t.Fatal(err)
			}

			finished := make(chan error, 1)
			go func() { finished <- telnet.RunSession(t.Context(), server, catalog.GuestReader(), t.Logf) }()
			in := bufio.NewReader(client)
			readThrough := func(marker string) string {
				t.Helper()
				wire := marker
				if mode.big5 {
					var err error
					wire, err = traditionalchinese.Big5.NewEncoder().String(marker)
					if err != nil {
						t.Fatal(err)
					}
				}
				var stream bytes.Buffer
				for !bytes.HasSuffix(stream.Bytes(), []byte(wire)) {
					char, err := in.ReadByte()
					if err != nil {
						t.Fatalf("等待 %q 時收到 %q: %v", marker, stream.Bytes(), err)
					}
					stream.WriteByte(char)
				}
				if mode.big5 {
					decoded, err := traditionalchinese.Big5.NewDecoder().Bytes(stream.Bytes())
					if err != nil {
						t.Fatal(err)
					}
					return string(decoded)
				}
				return stream.String()
			}
			exchange := func(input, end string) string {
				t.Helper()
				written := make(chan error, 1)
				go func() {
					_, err := io.WriteString(client, input)
					written <- err
				}()
				output := readThrough(end)
				if err := <-written; err != nil {
					t.Fatal(err)
				}
				return output
			}
			requireText := func(output, content string) {
				t.Helper()
				if !strings.Contains(output, content) {
					t.Errorf("缺少 %q，收到 %q", content, output)
				}
			}
			negotiation := make([]byte, 15)
			if _, err := io.ReadFull(in, negotiation); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(negotiation, []byte{255, 251, 0, 255, 251, 1, 255, 251, 3, 255, 253, 3, 255, 253, 31}) {
				t.Fatalf("Telnet 協商 %v", negotiation)
			}
			readThrough("1) Big5  2) UTF-8 [1] ")
			exchange("\xff\xfd\x00"+mode.input, "請輸入訪客帳號 guest：")
			output := exchange("guest\r\n", "Q 離站")
			requireText(output, "站務公告")
			exchange("s", "欄位：")
			exchange("2\r", "關鍵字：")
			query := "第一篇"
			if mode.big5 {
				query, err = traditionalchinese.Big5.NewEncoder().String(query)
				if err != nil {
					t.Fatal(err)
				}
			}
			requireText(exchange(query+"\r", "搜尋頁 1"), "雅典娜的第一篇公告")
			requireText(exchange("\r", "Q 離站"), "歡迎來到雅典娜")
			requireText(exchange("\x1b[D", "搜尋頁 1"), "雅典娜的第一篇公告")
			exchange("\x1b[D", "C 分類")
			exchange("s", "欄位：")
			exchange("5\r", "關鍵字：")
			invalid := exchange("2026-02-31\r", "C 分類")
			requireText(invalid[strings.LastIndex(invalid, "\x1b[2J"):], "搜尋條件不合法")

			// Normal NAWS size negotiation followed by a navigation key.
			narrow := "\xff\xfa\x1f\x00\x32\x00\x0e\xff\xf0"
			requireText(exchange(narrow+"\x1b[B", "Q 離站"), "↑↓ Enter ←")
			wide := "\xff\xfa\x1f\x00\x50\x00\x18\xff\xf0"
			requireText(exchange(wide+"\x1b[A", "Q 離站"), "上下鍵選擇")
			requireText(exchange("c", "Q 離站"), "未分類")
			requireText(exchange("\x1b[B", "Q 離站"), "> 未分類")
			requireText(exchange("\r\n", "C 分類"), "站務公告")
			if strings.Contains(output, "站務專用看板") {
				t.Fatal("訪客看到站務專用看板")
			}
			requireText(exchange("\x1b[B", "Q 離站"), "> 空看板")
			requireText(exchange("\r\x00", "Q 離站"), "目前沒有項目")
			exchange("\x1b[D", "Q 離站")
			exchange("\x1b[A", "Q 離站")
			requireText(exchange("\x1b[C", "Q 離站"), "雅典娜的第一篇公告")
			output = exchange("\r\n", "Q 離站")
			requireText(output, "\x1b[1;33m歡迎來到雅典娜！\x1b[0m")
			requireText(output, "混合欄寬｜Athena BBS｜中文與 English。")
			requireText(output, "第 1/2 頁")
			output = exchange("\x1b[6~", "Q 離站")
			requireText(output, "第二頁的第一行")
			requireText(output, "第 2/2 頁")
			requireText(exchange("\x1b[5~", "Q 離站"), "第 1/2 頁")
			exchange("\x1b[D", "Q 離站")
			exchange("\x1b[B", "Q 離站")
			output = exchange("\r\n", "Q 離站")
			if mode.big5 {
				requireText(output, "→ ?")
			} else {
				requireText(output, "→ 🐱")
			}
			exchange("q", "下次見！\r\n")
			if err := <-finished; err != nil {
				t.Fatal(err)
			}
		})
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("Telnet 閱讀改寫了 SQLite 檔案")
	}

}
