package encoding

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/traditionalchinese"
)

func PrepareBig5(text, name string, report func(string, ...any)) string {
	encoder := traditionalchinese.Big5.NewEncoder()
	if _, err := encoder.String(text); err == nil {
		return text
	}
	var big5 strings.Builder
	for offset, char := range text {
		if _, err := encoder.String(string(char)); err != nil {
			report("%s: UTF-8 位元組位置 %d 無法以 Big5 顯示", name, offset)
			char = '?'
		}
		big5.WriteRune(char)
	}
	return big5.String()
}

func DecodeArticle(raw []byte, encoding string, report func(int)) (string, error) {
	var result strings.Builder
	switch encoding {
	case "UTF-8":
		for offset := 0; offset < len(raw); {
			char, size := utf8.DecodeRune(raw[offset:])
			if char == utf8.RuneError && size == 1 {
				report(offset)
				char = '?'
			}
			result.WriteRune(char)
			offset += size
		}
	case "Big5":
		decoder := traditionalchinese.Big5.NewDecoder()
		for offset := 0; offset < len(raw); {
			lead := raw[offset]
			if lead < 0x80 {
				result.WriteByte(lead)
				offset++
				continue
			}
			if lead >= 0x81 && lead <= 0xfe && offset+1 < len(raw) {
				trail := raw[offset+1]
				if (trail >= 0x40 && trail <= 0x7e) || (trail >= 0xa1 && trail <= 0xfe) {
					decoded, err := decoder.Bytes(raw[offset : offset+2])
					if err == nil && !strings.ContainsRune(string(decoded), utf8.RuneError) {
						result.Write(decoded)
						offset += 2
						continue
					}
					if trail >= 0x80 {
						report(offset)
						result.WriteByte('?')
						offset += 2
						continue
					}
				}
			}
			report(offset)
			result.WriteByte('?')
			offset++
		}
	default:
		return "", fmt.Errorf("未知的文章編碼 %q", encoding)
	}
	return result.String(), nil
}

func EncodeBig5(text string) (string, error) {
	return traditionalchinese.Big5.NewEncoder().String(text)
}
