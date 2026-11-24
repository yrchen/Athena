package main

import (
	"bufio"
	"io"
	"strings"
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
)

type terminal struct {
	input   *bufio.Reader
	output  io.Writer
	afterCR bool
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
		case command == will && option != suppressGoAhead:
			return term.send(iac, dont, option)
		}
	case sub:
		for {
			char, err := term.input.ReadByte()
			if err != nil {
				return err
			}
			if char == iac {
				end, err := term.input.ReadByte()
				if err != nil || end == endSub {
					return err
				}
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

type key byte

const (
	keyUp key = iota + 1
	keyDown
	keyOpen
	keyBack
	keyNextPage
	keyPrevPage
	keyQuit
)

func (term *terminal) readKey() (key, error) {
	for {
		char, err := term.readByte()
		if err != nil {
			return 0, err
		}
		switch char {
		case '\n':
			return keyOpen, nil
		case 'q', 'Q', 3:
			return keyQuit, nil
		case ' ':
			return keyNextPage, nil
		case 27:
			prefix, err := term.readByte()
			if err != nil {
				return 0, err
			}
			if prefix != '[' && prefix != 'O' {
				continue
			}
			code, err := term.readByte()
			if err != nil {
				return 0, err
			}
			switch code {
			case 'A':
				return keyUp, nil
			case 'B':
				return keyDown, nil
			case 'C':
				return keyOpen, nil
			case 'D':
				return keyBack, nil
			case '5', '6':
				suffix, err := term.readByte()
				if err != nil {
					return 0, err
				}
				if suffix == '~' {
					if code == '5' {
						return keyPrevPage, nil
					}
					return keyNextPage, nil
				}
			}
		}
	}
}
