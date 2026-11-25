package telnet

import (
	"bufio"
	"bytes"
	"testing"

	termutil "athena-go/internal/terminal"
)

func TestNAWSUpdatesTerminalSize(t *testing.T) {
	var out bytes.Buffer
	input := []byte{iac, sub, naws, 0, 60, 0, 18, iac, endSub, 'x'}
	term := terminalForTest(input, &out)
	if b, err := term.readByte(); err != nil || b != 'x' {
		t.Fatalf("輸入：%q %v", b, err)
	}
	if got := term.size.Get(); got != (termutil.Size{Columns: 60, Rows: 18}) {
		t.Fatalf("尺寸：%+v", got)
	}
}
func terminalForTest(input []byte, out *bytes.Buffer) *terminal {
	return &terminal{input: bufio.NewReader(bytes.NewReader(input)), output: out}
}
