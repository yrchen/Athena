package transport

import (
	"strconv"

	"athena-go/internal/identity"
)

func PositiveID(value string) (int64, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		return 0, identity.ErrUnavailable
	}
	return id, nil
}
