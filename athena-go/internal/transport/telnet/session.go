package telnet

import (
	"bufio"
	"context"
	"io"
	"strings"

	"athena-go/internal/board"
	"athena-go/internal/encoding"
	"athena-go/internal/transport/browse"
)

const clearScreen = "\x1b[0m\x1b[2J\x1b[H"

type session struct {
	terminal
	big5 bool
}

func RunSession(ctx context.Context, conn io.ReadWriter, reader board.Reader, report func(string, ...any)) error {
	s := session{
		terminal: terminal{input: bufio.NewReader(conn), output: conn},
	}
	if err := s.send(iac, will, binaryTransmission, iac, will, echo, iac, will, suppressGoAhead, iac, do, suppressGoAhead, iac, do, naws); err != nil {
		return err
	}
	for {
		if err := s.write("1) Big5  2) UTF-8 [1] "); err != nil {
			return err
		}
		line, err := s.readLine()
		if err != nil {
			return err
		}
		if line == "" || line == "1" || line == "2" {
			s.big5 = line != "2"
			break
		}
	}
	for {
		if err := s.write("請輸入訪客帳號 guest："); err != nil {
			return err
		}
		line, err := s.readLine()
		if err != nil {
			return err
		}
		if strings.EqualFold(line, "guest") {
			break
		}
	}
	if err := browse.Run(ctx, reader, s.write, s.readByte, s.big5, "公開看板", "Q 離站", s.size.Get, report); err != nil {
		return err
	}
	return s.write(clearScreen + "下次見！\n")
}
func (s *session) write(text string) error {
	text = strings.ReplaceAll(text, "\n", "\r\n")
	if s.big5 {
		encoded, err := encoding.EncodeBig5(text)
		if err != nil {
			return err
		}
		text = encoded
	}
	_, err := io.WriteString(s.output, text)
	return err
}
