// Package auth 提供密码哈希(argon2id)与令牌签发。
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"golang.org/x/crypto/argon2"
)

// argon2id 参数(OWASP 推荐)。
const (
	argonTime    = 3
	argonMemory  = 64 * 1024 // 64 MiB
	argonThreads = 2
	argonKeyLen  = 32
	saltLen      = 16
)

// ErrInvalidHash 表示密码哈希格式非法。
var ErrInvalidHash = errors.New("密码哈希格式非法")

// HashPassword 用 argon2id 计算密码哈希,返回自描述格式:
// argon2id$v=19$m=<mem>,t=<time>,p=<threads>$<salt-b64>$<hash-b64>
func HashPassword(password string) ([]byte, error) {
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("生成盐值: %w", err)
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)

	enc := fmt.Sprintf("argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash))
	return []byte(enc), nil
}

// 随机密码字符集(默认管理员引导用)。
const (
	pwUpper   = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	pwLower   = "abcdefghijklmnopqrstuvwxyz"
	pwDigits  = "0123456789"
	pwSymbols = "!@#$%^&*()-_=+"
)

// GeneratePassword 生成 n 位随机强密码,保证至少包含大写字母、小写字母、
// 数字与特殊字符各一个(部署时自动创建默认管理员账户用;n<8 时按 16 处理)。
func GeneratePassword(n int) (string, error) {
	if n < 8 {
		n = 16
	}
	pools := []string{pwUpper, pwLower, pwDigits, pwSymbols}
	all := pwUpper + pwLower + pwDigits + pwSymbols

	b := make([]byte, n)
	// 前 4 位保证每类字符至少出现一次
	for i, pool := range pools {
		c, err := randPick(pool)
		if err != nil {
			return "", err
		}
		b[i] = c
	}
	// 其余位从全集随机
	for i := len(pools); i < n; i++ {
		c, err := randPick(all)
		if err != nil {
			return "", err
		}
		b[i] = c
	}
	// Fisher-Yates 洗牌,消除前 4 位的类别顺序规律
	for i := n - 1; i > 0; i-- {
		j, err := randInt(i + 1)
		if err != nil {
			return "", err
		}
		b[i], b[j] = b[j], b[i]
	}
	return string(b), nil
}

// randPick 从字符集中随机取一个字符。
func randPick(set string) (byte, error) {
	v, err := randInt(len(set))
	if err != nil {
		return 0, err
	}
	return set[v], nil
}

// randInt 返回 [0, n) 的加密安全随机数。
func randInt(n int) (int, error) {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, err
	}
	return int(v.Int64()), nil
}

// VerifyPassword 校验密码是否与哈希匹配。
func VerifyPassword(encoded []byte, password string) (bool, error) {
	parts := strings.Split(string(encoded), "$")
	if len(parts) != 5 || parts[0] != "argon2id" {
		return false, ErrInvalidHash
	}

	// 格式: argon2id$v=19$m=<mem>,t=<time>,p=<threads>$<salt>$<hash>
	var version int
	if _, err := fmt.Sscanf(parts[1], "v=%d", &version); err != nil || version != argon2.Version {
		return false, ErrInvalidHash
	}

	var mem, timeCost, threads int
	if _, err := fmt.Sscanf(parts[2], "m=%d,t=%d,p=%d", &mem, &timeCost, &threads); err != nil {
		return false, ErrInvalidHash
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false, ErrInvalidHash
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, ErrInvalidHash
	}

	actual := argon2.IDKey([]byte(password), salt, uint32(timeCost), uint32(mem), uint8(threads), uint32(len(expected)))
	if subtle.ConstantTimeCompare(actual, expected) != 1 {
		return false, nil
	}
	return true, nil
}
