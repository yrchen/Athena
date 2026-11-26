package terminal

import (
	"strconv"
	"strings"
)

// styleState retains only the current supported SGR attributes, not their history.
type styleState [18]string

func (s *styleState) apply(sequence string) {
	params := strings.Split(sequence[2:len(sequence)-1], ";")
	for i := 0; i < len(params); i++ {
		param := params[i]
		if param == "" {
			param = "0"
		}
		n, err := strconv.ParseUint(param, 10, 8)
		if err != nil {
			continue
		}
		code := strconv.FormatUint(n, 10)
		switch {
		case n == 0:
			*s = styleState{}
		case n == 5 || n == 6:
			s[4], s[5] = "", ""
			s[n-1] = code
		case n >= 1 && n <= 9:
			s[n-1] = code
		case n >= 10 && n <= 19:
			if n == 10 {
				s[12] = ""
			} else {
				s[12] = code
			}
		case n == 20:
			s[2] = code
		case n == 26:
			s[13] = code
		case n == 50:
			s[13] = ""
		case n == 51 || n == 52:
			s[14] = code
		case n == 54:
			s[14] = ""
		case n == 53:
			s[15] = code
		case n == 55:
			s[15] = ""
		case n >= 60 && n <= 64:
			s[16] = code
		case n == 65:
			s[16] = ""
		case n == 73 || n == 74:
			s[17] = code
		case n == 75:
			s[17] = ""
		case n == 21:
			s[3] = code
		case n == 22:
			s[0], s[1] = "", ""
		case n == 23:
			s[2] = ""
		case n == 24:
			s[3] = ""
		case n == 25:
			s[4], s[5] = "", ""
		case n >= 27 && n <= 29:
			s[n-21] = ""
		case n >= 30 && n <= 37 || n >= 90 && n <= 97:
			s[9] = code
		case n >= 40 && n <= 47 || n >= 100 && n <= 107:
			s[10] = code
		case n == 39:
			s[9] = ""
		case n == 49:
			s[10] = ""
		case n == 59:
			s[11] = ""
		case n == 38 || n == 48 || n == 58:
			slot := 9
			if n == 48 {
				slot = 10
			} else if n == 58 {
				slot = 11
			}
			if i+1 >= len(params) {
				continue
			}
			count := 0
			mode, err := strconv.ParseUint(params[i+1], 10, 8)
			if err != nil {
				continue
			}
			switch mode {
			case 5:
				count = 2
			case 2:
				count = 4
			}
			if count == 0 || i+count >= len(params) {
				continue
			}
			parts := []string{code}
			valid := true
			for _, value := range params[i+1 : i+count+1] {
				v, err := strconv.ParseUint(value, 10, 8)
				if err != nil {
					valid = false
					break
				}
				parts = append(parts, strconv.FormatUint(v, 10))
			}
			if valid {
				s[slot] = strings.Join(parts, ";")
			}
			i += count
		}
	}
}

func (s styleState) prefix() string {
	var params []string
	for _, value := range s {
		if value != "" {
			params = append(params, value)
		}
	}
	if len(params) == 0 {
		return ""
	}
	return "\x1b[" + strings.Join(params, ";") + "m"
}
