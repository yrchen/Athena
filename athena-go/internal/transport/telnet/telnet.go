package telnet

import (
	"bufio"
	"io"
	"strings"

	termutil "athena-go/internal/terminal"
)

const (
	iac                = 255
	do                 = 253
	dont               = 254
	will               = 251
	wont               = 252
	sub                = 250
	endSub             = 240
	binaryTransmission = 0
	echo               = 1
	suppressGoAhead    = 3
	naws               = 31
)

type terminal struct {
	input   *bufio.Reader
	output  io.Writer
	afterCR bool
	size    termutil.SizeTracker
}

func (term *terminal) readByte() (byte, error) {
	for {
		char, err := term.input.ReadByte()
		if err != nil {
			return 0, err
		}
		if char == iac {
			command, err := term.input.ReadByte()
			if err != nil {
				return 0, err
			}
			if command != iac {
				if err := term.control(command); err != nil {
					return 0, err
				}
				continue
			}
		}
		if term.afterCR {
			term.afterCR = false
			if char == '\n' || char == 0 {
				continue
			}
		}
		if char == '\r' {
			term.afterCR = true
			return '\n', nil
		}
		if char != 0 {
			return char, nil
		}
	}
}

func (term *terminal) control(command byte) error {
	switch command {
	case do, dont, will, wont:
		option, err := term.input.ReadByte()
		if err != nil {
			return err
		}
		switch {
		case command == do && option != binaryTransmission && option != echo && option != suppressGoAhead:
			return term.send(iac, wont, option)
		case command == will && option != suppressGoAhead && option != naws:
			return term.send(iac, dont, option)
		}
	case sub:
		option, err := term.input.ReadByte()
		if err != nil {
			return err
		}
		var data [4]byte
		count := 0
		for {
			char, err := term.input.ReadByte()
			if err != nil {
				return err
			}
			if char == iac {
				end, err := term.input.ReadByte()
				if err != nil {
					return err
				}
				if end == endSub {
					if option == naws && count == len(data) {
						term.size.Set(int(data[0])*256+int(data[1]), int(data[2])*256+int(data[3]))
					}
					return nil
				}
				if end != iac {
					continue
				}
			}
			if count < len(data) {
				data[count] = char
			}
			if count <= len(data) {
				count++
			}
		}
	}
	return nil
}

func (term *terminal) send(data ...byte) error {
	_, err := term.output.Write(data)
	return err
}

func (term *terminal) readLine() (string, error) {
	line := make([]byte, 0, 32)
	for {
		char, err := term.readByte()
		if err != nil {
			return "", err
		}
		switch {
		case char == '\n':
			return strings.TrimSpace(string(line)), term.send('\r', '\n')
		case char == 8 || char == 127:
			if len(line) > 0 {
				line = line[:len(line)-1]
				if err := term.send(8, ' ', 8); err != nil {
					return "", err
				}
			}
		case char >= ' ' && char <= '~' && len(line) < cap(line):
			line = append(line, char)
			if err := term.send(char); err != nil {
				return "", err
			}
		}
	}
}

func (term *terminal) readKey() (termutil.Key, error) { return termutil.ReadKey(term.readByte) }
