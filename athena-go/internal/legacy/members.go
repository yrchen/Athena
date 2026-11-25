package legacy

import (
	"context"
	"io"
)

type MemberReport struct {
	Imported  int `json:"imported"`
	Unchanged int `json:"unchanged"`
}

type MemberImporter interface {
	ImportLegacyMembers(context.Context, io.Reader) (MemberReport, error)
}
