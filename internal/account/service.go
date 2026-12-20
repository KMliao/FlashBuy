// Package account owns credentials, signed sessions and their revocation.
package account

import (
	"context"
	"crypto/rand"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"flashbuy/internal/model"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type Service struct {
	DB     *gorm.DB
	Cache  *redis.Client
	Secret []byte
}

type Claims struct {
	jwt.RegisteredClaims
	Name  string
	Admin bool
}

var username = regexp.MustCompile(`^[\p{Han}a-zA-Z0-9_-]{2,20}$`)
var ErrCredentials = errors.New("账号或密码错误")
var ErrUnavailable = errors.New("账号服务暂不可用")
var dummy, _ = bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)

func (s Service) Register(ctx context.Context, name, password string) (model.User, error) {
	u := model.User{Name: strings.TrimSpace(name)}
	if !username.MatchString(u.Name) {
		return u, errors.New("用户名限 2–20 位中文、字母、数字、下划线或短横线")
	}
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 || strings.TrimSpace(password) == "" {
		return u, errors.New("密码至少 8 个字符，最多 72 字节")
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if e != nil {
		return u, ErrUnavailable
	}
	u.PasswordHash = string(hash)
	if e = s.DB.WithContext(ctx).Create(&u).Error; e != nil {
		if errors.Is(e, gorm.ErrDuplicatedKey) {
			return u, errors.New("用户名已被占用，请更换")
		}
		return u, ErrUnavailable
	}
	return u, nil
}

func (s Service) Login(ctx context.Context, name, password string) (model.User, error) {
	var u model.User
	e := s.DB.WithContext(ctx).Where("name=?", strings.TrimSpace(name)).Take(&u).Error
	if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
		return u, ErrUnavailable
	}
	if u.PasswordHash == "" {
		bcrypt.CompareHashAndPassword(dummy, []byte(password))
		return u, ErrCredentials
	}
	if len(password) > 72 || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return u, ErrCredentials
	}
	return u, nil
}

func (s Service) Issue(u model.User) (string, error) {
	claims := Claims{RegisteredClaims: jwt.RegisteredClaims{
		Issuer: "flashbuy", Subject: strconv.FormatUint(uint64(u.ID), 10), ID: rand.Text(),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(12 * time.Hour)),
	}, Name: u.Name, Admin: u.Admin}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.Secret)
}

func (s Service) Verify(ctx context.Context, raw string) (*Claims, uint, error) {
	c := &Claims{}
	_, e := jwt.ParseWithClaims(raw, c, func(*jwt.Token) (any, error) { return s.Secret, nil }, jwt.WithIssuer("flashbuy"), jwt.WithExpirationRequired(), jwt.WithValidMethods([]string{"HS256"}))
	id, err := strconv.ParseUint(c.Subject, 10, 64)
	if e != nil || err != nil || id == 0 || c.ID == "" {
		return nil, 0, ErrCredentials
	}
	revoked, e := s.Cache.Exists(ctx, "revoked:"+c.ID).Result()
	if e != nil {
		return nil, 0, ErrUnavailable
	}
	if revoked > 0 {
		return nil, 0, ErrCredentials
	}
	return c, uint(id), nil
}

func (s Service) Logout(ctx context.Context, c *Claims) error {
	left := time.Until(c.ExpiresAt.Time)
	if left <= 0 {
		return nil
	}
	return s.Cache.Set(ctx, "revoked:"+c.ID, 1, left).Err()
}
