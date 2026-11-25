package main

import (
	"athena-go/internal/encoding"
	"athena-go/internal/storage/sqlite"
	termutil "athena-go/internal/terminal"
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/traditionalchinese"
)

func TestGuestReadsBig5Article(t *testing.T) {
	path := filepath.Join(t.TempDir(), "athena.sqlite")
	catalog, err := sqlite.Open(t.Context(), path, fixtures, t.Logf)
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
			go func() { finished <- runSession(t.Context(), server, catalog, t.Logf) }()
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
			negotiation := make([]byte, 12)
			if _, err := io.ReadFull(in, negotiation); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(negotiation, []byte{255, 251, 0, 255, 251, 1, 255, 251, 3, 255, 253, 3}) {
				t.Fatalf("Telnet 協商 %v", negotiation)
			}
			readThrough("1) Big5  2) UTF-8 [1] ")
			exchange("\xff\xfd\x00"+mode.input, "請輸入訪客帳號 guest：")
			output := exchange("guest\r\n", "Q 離站")
			requireText(output, "站務公告")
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

func TestDecodeArticlePreservesTextAroundInvalidBytes(t *testing.T) {
	for _, item := range []struct {
		encoding string
		raw      []byte
	}{
		{"Big5", []byte("A\xa4\x20\xa4\xa4\xa4")},
		{"UTF-8", []byte("A\xff 中\xff")},
	} {
		t.Run(item.encoding, func(t *testing.T) {
			var offsets []int
			got, err := encoding.DecodeArticle(item.raw, item.encoding, func(offset int) {
				offsets = append(offsets, offset)
			})
			if err != nil || got != "A? 中?" || !slices.Equal(offsets, []int{1, len(item.raw) - 1}) {
				t.Fatalf("內文 %q，錯誤位置 %v，錯誤 %v", got, offsets, err)
			}
		})
	}
	var logs []string
	got := encoding.PrepareBig5("中🐱文", "測試文章", func(format string, values ...any) {
		logs = append(logs, fmt.Sprintf(format, values...))
	})
	if got != "中?文" || !slices.Equal(logs, []string{"測試文章: UTF-8 位元組位置 3 無法以 Big5 顯示"}) {
		t.Fatalf("內文 %q，紀錄 %v", got, logs)
	}
}

func TestWrapUsesTerminalColumns(t *testing.T) {
	const yellow = "\x1b[33m"
	content := strings.Repeat("中", 39) + "a"
	got := termutil.ArticleLines(yellow + content + "文B" + termutil.ResetStyle)
	want := []string{yellow + content, yellow + "文B" + termutil.ResetStyle}
	if !slices.Equal(got, want) {
		t.Fatalf("換行 %q，預期 %q", got, want)
	}
	if got := termutil.ClipTitle(content+"文B", termutil.Columns); got != content {
		t.Fatalf("標題截斷 %q", got)
	}
}
