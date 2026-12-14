// Package totp проверяет коды приложений-аутентификаторов (RFC 6238): SHA-1, 6
// цифр, 30 секунд. Другие параметры поддерживают не все приложения.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	period = 30 // секунд
	// keyBytes - длина ключа, которую рекомендует RFC 4226.
	keyBytes = 20
)

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// ErrInvalidKey не содержит сам ключ.
var ErrInvalidKey = errors.New("totp: key must be base32 and at least 20 bytes long")

// Key - общий секрет сервера и приложения.
type Key []byte

// NewKey создаёт случайный ключ.
func NewKey() Key {
	key := make(Key, keyBytes)
	rand.Read(key) // не возвращает ошибку: при сбое программа завершается
	return key
}

// ParseKey читает ключ, записанный методом Encode.
func ParseKey(s string) (Key, error) {
	key, err := encoding.DecodeString(strings.ToUpper(strings.TrimSpace(s)))
	if err != nil || len(key) < keyBytes {
		return nil, ErrInvalidKey
	}
	return key, nil
}

// Encode записывает ключ так, как его вводят в приложение.
func (k Key) Encode() string { return encoding.EncodeToString(k) }

// String скрывает ключ, если его случайно напечатают или запишут в лог.
func (k Key) String() string { return "***" }

// Check ищет интервал, которому принадлежит код. Соседние интервалы тоже
// подходят: часы телефона могут отставать или спешить. По номеру интервала
// вызывающий не даёт использовать код повторно.
func (k Key) Check(code string, now time.Time) (step int64, ok bool) {
	current := Step(now)
	for _, candidate := range []int64{current, current - 1, current + 1} {
		if subtle.ConstantTimeCompare([]byte(k.Code(candidate)), []byte(code)) == 1 {
			return candidate, true
		}
	}
	return 0, false
}

// Step - номер интервала для момента now.
func Step(now time.Time) int64 { return now.Unix() / period }

// Code вычисляет код интервала (RFC 4226, раздел 5.3).
func (k Key) Code(step int64) string {
	mac := hmac.New(sha1.New, k)
	binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	number := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff
	return fmt.Sprintf("%06d", number%1_000_000)
}
