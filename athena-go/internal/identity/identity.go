package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrDenied         = errors.New("權限不足")
	ErrUnavailable    = errors.New("找不到可用項目")
	ErrSessionExpired = errors.New("登入已失效")
	ErrCredentials    = errors.New("帳號或認證資料無效")
	accountName       = regexp.MustCompile(`^[a-z][a-z0-9_]{2,23}$`)
)

type Principal struct {
	ID          int64
	Generation  int64
	Name        string
	Staff       bool
	SystemAdmin bool
}
type Accounts interface {
	SetStaff(context.Context, Principal, string, bool) error
	Authenticate(context.Context, string, string) (Principal, error)
	CheckSession(context.Context, Principal) error
	IssueCode(context.Context, Principal, string, time.Time) (string, error)
	Redeem(context.Context, bool, string, string, string, time.Time) (Principal, error)
}

func ValidAccountName(name string) bool {
	return accountName.MatchString(name) && name != "guest" && name != "register" && name != "reset"
}

func passwordHash(password string) ([]byte, error) {
	if len(password) < 12 || len(password) > 72 {
		return nil, errors.New("密碼須為 12 至 72 個 UTF-8 位元組")
	}
	return bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
}

// Repository is the atomic persistence boundary for identity operations.
type Repository interface {
	ChangeStaff(context.Context, Principal, string, bool) error
	CreateFirstAccount(context.Context, string, []byte) (Principal, error)
	Credentials(context.Context, string) (Principal, []byte, error)
	CheckSession(context.Context, Principal) error
	SaveCode(context.Context, Principal, string, [32]byte, time.Time, time.Time) error
	ConsumeCode(context.Context, bool, string, []byte, [32]byte, time.Time) (Principal, error)
}

type Service struct{ store Repository }

func New(store Repository) Service { return Service{store: store} }

func (s Service) Bootstrap(ctx context.Context, name, password string) (Principal, error) {
	if !ValidAccountName(name) {
		return Principal{}, ErrCredentials
	}
	hash, err := passwordHash(password)
	if err != nil {
		return Principal{}, err
	}
	return s.store.CreateFirstAccount(ctx, name, hash)
}

func (s Service) Authenticate(ctx context.Context, name, password string) (Principal, error) {
	if !ValidAccountName(name) || len(password) > 72 {
		return Principal{}, ErrCredentials
	}
	p, hash, err := s.store.Credentials(ctx, name)
	if err != nil || bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil {
		return Principal{}, ErrCredentials
	}
	return p, s.store.CheckSession(ctx, p)
}

func (s Service) CheckSession(ctx context.Context, p Principal) error {
	return s.store.CheckSession(ctx, p)
}

func (s Service) IssueCode(ctx context.Context, p Principal, account string, now time.Time) (string, error) {
	if !p.Staff {
		return "", ErrDenied
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	code := hex.EncodeToString(secret[:])
	digest := sha256.Sum256([]byte(code))
	lifetime := 24 * time.Hour
	if account != "" {
		lifetime = 30 * time.Minute
	}
	if err := s.store.SaveCode(ctx, p, account, digest, now, now.Add(lifetime)); err != nil {
		return "", err
	}
	return code, nil
}

func (s Service) Redeem(ctx context.Context, reset bool, name, password, code string, now time.Time) (Principal, error) {
	if !ValidAccountName(name) || len(code) != 64 {
		return Principal{}, ErrCredentials
	}
	code = strings.ToLower(code)
	if _, err := hex.DecodeString(code); err != nil {
		return Principal{}, ErrCredentials
	}
	hash, err := passwordHash(password)
	if err != nil {
		return Principal{}, err
	}
	digest := sha256.Sum256([]byte(code))
	return s.store.ConsumeCode(ctx, reset, name, hash, digest, now)
}

func (s Service) SetStaff(ctx context.Context, p Principal, name string, enabled bool) error {
	if !p.SystemAdmin {
		return ErrDenied
	}
	if !ValidAccountName(name) {
		return ErrCredentials
	}
	return s.store.ChangeStaff(ctx, p, name, enabled)
}

var _ Accounts = Service{}
