package account

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

const (
	// MinPassword и MaxPassword - длина пароля в знаках.
	MinPassword = 8
	MaxPassword = 128

	// Параметры argon2id по рекомендации OWASP. Записаны в каждом хеше, поэтому
	// после их смены старые пароли подходят.
	memoryKiB  = 19 * 1024
	iterations = 2
	saltBytes  = 16
	keyBytes   = 32
)

// common - пароли длиной от MinPassword, с которых начинают подбор.
var common = map[string]bool{
	"12345678": true, "123456789": true, "1234567890": true, "87654321": true, "0123456789": true,
	"987654321": true, "12344321": true, "11223344": true, "12341234": true, "123123123": true,
	"password": true, "password1": true, "password123": true, "qwertyui": true, "qwertyuiop": true,
	"qwerty123": true, "qwerty12": true, "1q2w3e4r": true, "1qaz2wsx": true, "q1w2e3r4": true,
	"йцукенгш": true, "йцукен123": true, "iloveyou": true, "admin123": true, "tajikistan": true,
	"dushanbe": true, "таджикистан": true, "тоҷикистон": true, "onlinemarket": true,
}

// acceptable проверяет новый пароль. phone - номер в формате E.164.
func acceptable(password, phone string) bool {
	if !utf8.ValidString(password) {
		return false
	}
	if n := utf8.RuneCountInString(password); n < MinPassword || n > MaxPassword {
		return false
	}
	lower := strings.ToLower(password)
	first, _ := utf8.DecodeRuneInString(lower)
	repeated := strings.Trim(lower, string(first)) == ""
	national := phone[len(phone)-9:]
	return !common[lower] && !repeated && !strings.Contains(password, national)
}

func newHash(password string) string {
	salt := make([]byte, saltBytes)
	rand.Read(salt) // не возвращает ошибку: при сбое программа завершается
	key := argon2.IDKey([]byte(password), salt, iterations, memoryKiB, 1, keyBytes)
	encode := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=1$%s$%s", argon2.Version, memoryKiB, iterations, encode(salt), encode(key))
}

// matches сравнивает пароль с хешем за время, которое не зависит от пароля.
func matches(password, hash string) (bool, error) {
	var version, memory, time uint32
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errBadHash
	}
	if _, err := fmt.Sscanf(parts[2]+" "+parts[3], "v=%d m=%d,t=%d,p=1", &version, &memory, &time); err != nil || version != argon2.Version {
		return false, errBadHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, errBadHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) != keyBytes {
		return false, errBadHash
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, 1, keyBytes)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
