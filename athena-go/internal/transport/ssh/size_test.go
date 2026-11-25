package sshtransport

import (
	termutil "athena-go/internal/terminal"
	"golang.org/x/crypto/ssh"
	"testing"
)

func TestWindowChangeUpdatesTerminalSize(t *testing.T) {
	size := &termutil.SizeTracker{}
	initial := struct {
		Terminal                     string
		Columns, Rows, Width, Height uint32
		Modes                        string
	}{"vt100", 80, 24, 0, 0, ""}
	if !applySizeRequest(&ssh.Request{Type: "pty-req", Payload: ssh.Marshal(initial)}, size) {
		t.Fatal("PTY")
	}
	change := struct{ Columns, Rows, Width, Height uint32 }{60, 18, 0, 0}
	if !applySizeRequest(&ssh.Request{Type: "window-change", Payload: ssh.Marshal(change)}, size) {
		t.Fatal("resize")
	}
	if got := size.Get(); got != (termutil.Size{Columns: 60, Rows: 18}) {
		t.Fatalf("尺寸：%+v", got)
	}
}
