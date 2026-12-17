package account

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode"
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

// common - пароли, с которых начинают подбор. Остальные частые пароли не
// проходят и так: в них нет букв или цифр.
var common = map[string]bool{
	"password1": true, "password12": true, "password123": true, "passw0rd": true, "p@ssw0rd": true,
	"qwerty12": true, "qwerty123": true, "qwerty1234": true, "qwerty12345": true, "123456qwerty": true,
	"1q2w3e4r": true, "1q2w3e4r5t": true, "q1w2e3r4": true, "q1w2e3r4t5": true, "1qaz2wsx": true,
	"abcd1234": true, "abc12345": true, "a1234567": true, "a12345678": true, "admin123": true,
	"йцукен12": true, "йцукен123": true, "пароль12": true, "пароль123": true, "парол123": true,
}

// acceptable проверяет новый пароль: длина, хотя бы одна буква и одна цифра, не
// из частых и без номера phone (E.164). Те же правила видны на странице.
func acceptable(password, phone string) bool {
	if !utf8.ValidString(password) {
		return false
	}
	if n := utf8.RuneCountInString(password); n < MinPassword || n > MaxPassword {
		return false
	}
	if !strings.ContainsFunc(password, unicode.IsLetter) || !strings.ContainsFunc(password, unicode.IsDigit) {
		return false
	}
	national := phone[len(phone)-9:]
	return !common[strings.ToLower(password)] && !strings.Contains(password, national)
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
