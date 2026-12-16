package security

import (
	"errors"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"

	"ting/server/internal/httpx"
)

// 存储格式带算法前缀，与 Spring DelegatingPasswordEncoder 互通。
const bcryptPrefix = "{bcrypt}"

func HashPassword(raw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(raw), 10)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return "", httpx.Biz("密码过长")
	}
	if err != nil {
		return "", err
	}
	return bcryptPrefix + string(h), nil
}

func CheckPassword(raw, stored string) bool {
	h, ok := strings.CutPrefix(stored, bcryptPrefix)
	if !ok {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(h), []byte(raw)) == nil
}

// DummyHash 在用户不存在时也做一次比对，响应时间不暴露用户名是否存在。
var DummyHash = sync.OnceValue(func() string {
	h, _ := HashPassword("dummy-password-for-timing")
	return h
})

// ValidPassword 与原规则一致：8-64 位，至少含字母和数字。
func ValidPassword(s string) bool {
	n := 0
	var letter, digit bool
	for _, r := range s {
		n++
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letter = true
		case r >= '0' && r <= '9':
			digit = true
		case r == '\n' || r == '\r':
			return false
		}
	}
	return n >= 8 && n <= 64 && letter && digit
}

const PasswordRuleMsg = "密码 8-64 位，至少包含字母和数字"