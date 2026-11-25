package identity

import (
	"context"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"regexp"
	"time"
)

var (
	ErrDenied         = errors.New("權限不足")
	ErrUnavailable    = errors.New("找不到可用項目")
	ErrSessionExpired = errors.New("登入已失效")
	ErrCredentials    = errors.New("帳號或認證資料無效")
	accountName       = regexp.MustCompile(`^[a-z][a-z0-9_]{2,23}$`)
)

type Principal struct {
	ID         int64
	Generation int64
	Name       string
	Staff      bool
}
type Accounts interface {
	Bootstrap(context.Context, string, string) (Principal, error)
	Authenticate(context.Context, string, string) (Principal, error)
	CheckSession(context.Context, Principal) error
	IssueCode(context.Context, Principal, string, time.Time) (string, error)
	Redeem(context.Context, bool, string, string, string, time.Time) (Principal, error)
}

func ValidAccountName(name string) bool {
	return accountName.MatchString(name) && name != "guest" && name != "register" && name != "reset"
}

func PasswordHash(password string) ([]byte, error) {
	if len(password) < 12 || len(password) > 72 {
		return nil, errors.New("密碼須為 12 至 72 個 UTF-8 位元組")
	}
	return bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
}
