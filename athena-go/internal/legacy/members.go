package legacy

import (
	"athena-go/internal/identity"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
)

type MemberReport struct {
	Imported  int `json:"imported"`
	Unchanged int `json:"unchanged"`
}

type PrivateImporter interface {
	ImportLegacyPrivate(context.Context, string, io.Reader) (MemberReport, error)
}

type MemberImporter interface {
	ImportLegacyMembers(context.Context, io.Reader) (MemberReport, error)
}

// ScanMembers validates an operator-approved identity map without retaining credentials.
func ScanMembers(input io.Reader, visit func(row int, id int64, name string) error) error {
	reader := csv.NewReader(input)
	reader.FieldsPerRecord = 2
	header, err := reader.Read()
	if err != nil || header[0] != "source_id" || header[1] != "name" {
		return errors.New("會員對照表格式錯誤")
	}
	seen := map[int64]bool{}
	for row := 2; ; row++ {
		fields, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		invalid := fmt.Errorf("會員對照表第 %d 筆格式錯誤或身分衝突", row)
		if err != nil {
			return invalid
		}
		id, err := strconv.ParseInt(fields[0], 10, 64)
		name := fields[1]
		if err != nil || id <= 0 || seen[id] || !identity.ValidAccountName(name) {
			return invalid
		}
		seen[id] = true
		if err := visit(row, id, name); err != nil {
			return err
		}
	}
}
