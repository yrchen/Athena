package encoding_test

import (
	"fmt"
	"slices"
	"testing"

	"athena-go/internal/encoding"
)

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
