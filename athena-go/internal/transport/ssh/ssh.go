package sshtransport

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode"

	"athena-go/internal/administration"
	"athena-go/internal/archive"
	contentpkg "athena-go/internal/article"
	"athena-go/internal/board"
	"athena-go/internal/communication"
	"athena-go/internal/identity"
	"athena-go/internal/mail"
	"athena-go/internal/reading"
	termutil "athena-go/internal/terminal"
	"athena-go/internal/transport"
	"athena-go/internal/transport/browse"

	"golang.org/x/crypto/ssh"
)

// Backend is the domain surface needed by SSH; no SQL or storage handle is exposed.
type Backend interface {
	archive.Manager
	identity.Accounts
	Open(identity.Principal, time.Time) func()
	OnlineMembers(context.Context, identity.Principal) ([]string, error)
	communication.Messenger
	MemberReader(identity.Principal) board.Reader
	board.Manager
	contentpkg.Writer
	administration.Moderation
	mail.Mailbox
	reading.Library
}

func Config(ctx context.Context, c Backend, key ssh.Signer) *ssh.ServerConfig {
	permissions := func(p identity.Principal, err error) (*ssh.Permissions, error) {
		if err != nil {
			return nil, identity.ErrCredentials
		}
		return &ssh.Permissions{Extensions: map[string]string{
			"id": strconv.FormatInt(p.ID, 10), "generation": strconv.FormatInt(p.Generation, 10),
			"name": p.Name, "staff": strconv.FormatBool(p.Staff), "system_admin": strconv.FormatBool(p.SystemAdmin),
		}}, nil
	}
	config := &ssh.ServerConfig{
		MaxAuthTries: 3,
		PasswordCallback: func(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			return permissions(c.Authenticate(ctx, meta.User(), string(password)))
		},
		KeyboardInteractiveCallback: func(meta ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			if meta.User() != "register" && meta.User() != "reset" {
				return nil, identity.ErrCredentials
			}
			answers, err := challenge("", "Athena 帳號", []string{"帳號: ", "邀請碼或重設碼: ", "新密碼: "}, []bool{true, false, false})
			if err != nil || len(answers) != 3 {
				return nil, identity.ErrCredentials
			}
			return permissions(c.Redeem(ctx, meta.User() == "reset", answers[0], answers[2], answers[1], time.Now()))
		},
	}
	config.AddHostKey(key)
	return config
}

func Serve(ctx context.Context, conn net.Conn, config *ssh.ServerConfig, c Backend) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(30 * time.Second))
	session, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer session.Close()
	deadline := time.Now().Add(30 * time.Minute)
	conn.SetDeadline(deadline)
	go ssh.DiscardRequests(requests)
	identityValues := session.Permissions.Extensions
	id, _ := strconv.ParseInt(identityValues["id"], 10, 64)
	generation, _ := strconv.ParseInt(identityValues["generation"], 10, 64)
	staff, _ := strconv.ParseBool(identityValues["staff"])
	systemAdmin, _ := strconv.ParseBool(identityValues["system_admin"])
	p := identity.Principal{ID: id, Generation: generation, Name: identityValues["name"], Staff: staff, SystemAdmin: systemAdmin}
	if c.CheckSession(ctx, p) != nil {
		return
	}
	closePresence := c.Open(p, deadline)
	defer closePresence()
	active := false
	for channel := range channels {
		if channel.ChannelType() != "session" || active {
			channel.Reject(ssh.Prohibited, "Athena allows one console only")
			continue
		}
		stream, requests, err := channel.Accept()
		if err != nil {
			return
		}
		active = true
		go func() {
			defer session.Close()
			defer stream.Close()
			size := &termutil.SizeTracker{}
			for req := range requests {
				switch req.Type {
				case "pty-req", "window-change":
					req.Reply(applySizeRequest(req, size), nil)
				case "shell":
					if err := req.Reply(true, nil); err != nil {
						return
					}
					go func() {
						for change := range requests {
							change.Reply(applySizeRequest(change, size), nil)
						}
					}()
					runConsole(ctx, stream, c, p, size)
					stream.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
					return
				default:
					req.Reply(false, nil)
				}
			}
		}()
	}
}

func applySizeRequest(req *ssh.Request, size *termutil.SizeTracker) bool {
	switch req.Type {
	case "pty-req":
		var p struct {
			Terminal                     string
			Columns, Rows, Width, Height uint32
			Modes                        string
		}
		if ssh.Unmarshal(req.Payload, &p) != nil {
			return false
		}
		size.Set(int(p.Columns), int(p.Rows))
		return true
	case "window-change":
		var p struct{ Columns, Rows, Width, Height uint32 }
		if ssh.Unmarshal(req.Payload, &p) != nil {
			return false
		}
		size.Set(int(p.Columns), int(p.Rows))
		return true
	}
	return false
}

var errInputLarge = errors.New("輸入過長")

type console struct {
	input   *bufio.Reader
	out     io.Writer
	afterCR bool
	size    *termutil.SizeTracker
}

func (term *console) print(text string) error {
	_, err := io.WriteString(term.out, strings.ReplaceAll(text, "\n", "\r\n"))
	return err
}

func (term *console) line(limit int) (string, error) {
	var line []rune
	length := 0
	overflow := false
	for {
		char, size, err := term.input.ReadRune()
		if err != nil {
			return "", err
		}
		if term.afterCR {
			term.afterCR = false
			if char == '\n' || char == 0 {
				continue
			}
		}
		switch {
		case char == '\r' || char == '\n':
			term.afterCR = char == '\r'
			if err := term.print("\n"); err != nil {
				return "", err
			}
			if overflow {
				return "", errInputLarge
			}
			return string(line), nil
		case char == 127 || char == 8:
			if len(line) > 0 && !overflow {
				last := line[len(line)-1]
				length -= len(string(last))
				line = line[:len(line)-1]
				if err := term.print(strings.Repeat("\b \b", termutil.RuneColumns(last))); err != nil {
					return "", err
				}
			}
		case unicode.IsPrint(char) && !overflow:
			length += size
			if length > limit {
				overflow = true
				continue
			}
			line = append(line, char)
			if err := term.print(string(char)); err != nil {
				return "", err
			}
		}
	}
}

func runConsole(ctx context.Context, conn io.ReadWriter, c Backend, p identity.Principal, size *termutil.SizeTracker) {
	term := &console{input: bufio.NewReader(conn), out: conn, size: size}
	if term.print("Athena BBS／UTF-8 SSH，輸入 help 查看指令。\n") != nil {
		return
	}
	for {
		if c.CheckSession(ctx, p) != nil {
			term.print("登入已失效。\n")
			return
		}
		if term.print("> ") != nil {
			return
		}
		line, err := term.line(1024)
		if errors.Is(err, errInputLarge) {
			term.print(err.Error() + "\n")
			continue
		}
		if err != nil {
			return
		}
		args := strings.Fields(line)
		if len(args) == 0 {
			continue
		}
		if args[0] == "quit" {
			return
		}
		if c.CheckSession(ctx, p) != nil {
			term.print("登入已失效。\n")
			return
		}
		if err := consoleCommand(ctx, c, p, term, args); err != nil {
			if errors.Is(err, identity.ErrSessionExpired) {
				term.print("登入已失效。\n")
				return
			}
			if term.print(commandError(err)+"\n") != nil {
				return
			}
		}
	}
}

func commandError(err error) string {
	switch {
	case errors.Is(err, communication.ErrQueueFull), errors.Is(err, identity.ErrDenied), errors.Is(err, identity.ErrUnavailable), errors.Is(err, errInputLarge), errors.Is(err, contentpkg.ErrInvalidText), errors.Is(err, reading.ErrInvalidProgress), errors.Is(err, archive.ErrNotEmpty):
		return err.Error()
	default:
		return "操作失敗"
	}
}

func consoleCommand(ctx context.Context, c Backend, p identity.Principal, term *console, args []string) error {
	reader := c.MemberReader(p)
	switch {
	case len(args) >= 3 && args[0] == "waterball":
		return c.Waterball(ctx, p, args[1], strings.Join(args[2:], " "))
	case len(args) >= 3 && args[0] == "talk":
		return c.Talk(ctx, p, args[1], strings.Join(args[2:], " "))
	case len(args) == 2 && args[0] == "room" && (args[1] == "join" || args[1] == "leave"):
		return c.JoinRoom(ctx, p, args[1] == "join")
	case len(args) >= 2 && args[0] == "chat":
		return c.Chat(ctx, p, strings.Join(args[1:], " "))
	case len(args) == 3 && args[0] == "mute" && (args[2] == "on" || args[2] == "off"):
		return c.Mute(ctx, p, args[1], args[2] == "on")
	case len(args) == 1 && args[0] == "messages":
		messages, err := c.Receive(ctx, p)
		if err != nil {
			return err
		}
		for _, m := range messages {
			if err := term.print(m.Kind + " " + m.From + ": " + m.Text + "\n"); err != nil {
				return err
			}
		}
		return nil
	case len(args) == 1 && args[0] == "online":
		names, err := c.OnlineMembers(ctx, p)
		if err != nil {
			return err
		}
		return term.print("在線會員：" + strings.Join(names, "、") + "\n")
	case len(args) == 1 && args[0] == "help":
		return term.print("browse 選單｜boards 看板｜list 看板編號｜read 文章編號｜quit 離站｜online 在線會員\nwaterball 帳號 訊息｜talk 帳號 訊息｜room join/leave｜chat 訊息｜messages 接收｜mute 帳號 on/off（站務）\ninvite 邀請｜reset-code 帳號\npost 看板編號｜reply 文章編號｜push／boo／comment 文章編號｜reactions 文章編號｜hide／restore／delete／undelete／audit 文章編號\nmkboard public／members｜moderator／unmoderator 看板編號 帳號\nstaff 帳號 on／off\ninbox 收件匣｜mail 信件編號｜send 帳號\nfavorites｜favorite 看板編號 on/off｜collections｜collect 文章編號 on/off\nreading 文章編號｜markread 文章編號 on/off｜progress 文章編號 0-100\narchive 看板編號 分類編號(0根目錄)｜archive-mkdir 看板編號 上層編號｜archive-rename 看板編號 分類編號｜archive-rmdir 看板編號 分類編號｜archive-add/archive-detach 看板編號 分類編號 文章編號\n")
	case len(args) == 1 && args[0] == "browse":
		readByte := func() (byte, error) {
			for {
				b, err := term.input.ReadByte()
				if err != nil {
					return 0, err
				}
				if term.afterCR {
					term.afterCR = false
					if b == '\n' || b == 0 {
						continue
					}
				}
				if b == '\r' {
					term.afterCR = true
					return '\n', nil
				}
				return b, nil
			}
		}
		if err := browse.Run(ctx, reader, term.print, readByte, false, "會員看板", "Q 返回指令", term.size.Get, func(string, ...any) {}); err != nil {
			return err
		}
		return term.print("\n")
	case len(args) == 1 && args[0] == "boards":
		items, err := reader.Boards(ctx)
		return printEntries(term, items, err)
	case len(args) == 2 && args[0] == "list":
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		items, err := reader.Articles(ctx, id)
		return printEntries(term, items, err)
	case len(args) == 2 && args[0] == "read":
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		article, err := reader.Article(ctx, id)
		if err != nil {
			return identity.ErrUnavailable
		}
		title := contentpkg.PlainText(article.Title)
		if byline := article.Byline(); byline != "" {
			title += "\n" + byline
		}
		return term.print(title + "\n" + contentpkg.PlainText(article.Body) + "\n")
	case len(args) == 2 && (args[0] == "push" || args[0] == "boo" || args[0] == "comment"):
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		body, err := term.ask("推文: ")
		if err != nil {
			return err
		}
		if _, err := c.React(ctx, p, id, contentpkg.Evaluation(args[0]), body); err != nil {
			return err
		}
		return term.print("已新增推文。\n")
	case len(args) == 2 && args[0] == "reactions":
		id, err := transport.PositiveID(args[1])
		if err != nil {
			return err
		}
		items, err := reader.Reactions(ctx, id)
		if err != nil {
			return identity.ErrUnavailable
		}
		for _, item := range items {
			label := map[contentpkg.Evaluation]string{contentpkg.Push: "推", contentpkg.Boo: "噓", contentpkg.Comment: "→"}[item.Kind]
			if err := term.print(fmt.Sprintf("%s %s: %s\n", label, contentpkg.PlainText(item.Author), contentpkg.PlainText(item.Body))); err != nil {
				return err
			}
		}
		return nil
	case len(args) == 1 && args[0] == "invite":
		code, err := c.IssueCode(ctx, p, "", time.Now())
		if err != nil {
			return err
		}
		return term.print("邀請碼 " + code + "\n")
	case len(args) == 2 && args[0] == "reset-code":
		code, err := c.IssueCode(ctx, p, args[1], time.Now())
		if err != nil {
			return err
		}
		return term.print("重設碼 " + code + "\n")
	case args[0] == "archive" || strings.HasPrefix(args[0], "archive-"):
		return consoleArchive(ctx, c, p, term, args)
	case args[0] == "favorites" || args[0] == "favorite" || args[0] == "collections" || args[0] == "collect" || args[0] == "reading" || args[0] == "markread" || args[0] == "progress":
		return consoleReading(ctx, c, p, term, args)
	case args[0] == "inbox" || args[0] == "mail" || args[0] == "send":
		return consoleMailCommand(ctx, c, p, term, args)
	default:
		return consoleBoardCommand(ctx, c, p, term, args)
	}
}

func printEntries(term *console, entries []contentpkg.Entry, err error) error {
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := term.print(fmt.Sprintf("%d %s\n", entry.ID, contentpkg.PlainText(entry.Title))); err != nil {
			return err
		}
	}
	return nil
}
