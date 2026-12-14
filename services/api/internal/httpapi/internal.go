package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/netip"
)

const (
	internalKeyHeader = "X-Internal-Key"
	clientIPHeader    = "X-Client-IP"
)

// requireInternalKey пропускает только запросы от Next.js (ADR-003). Ключ не
// заменяет проверку сессии, роли и членства в магазине.
func requireInternalKey(key string) func(http.Handler) http.Handler {
	// Хеши одинаковой длины: время сравнения не раскрывает длину ключа.
	want := sha256.Sum256([]byte(key))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got := sha256.Sum256([]byte(r.Header.Get(internalKeyHeader)))
			if key == "" || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
				writeError(w, http.StatusUnauthorized, codeInvalidInternalKey)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

var errNoClientIP = errors.New("X-Client-IP is missing or invalid")

// clientNetwork возвращает сеть клиента, по которой считают лимиты: один адрес
// IPv4 или /64 для IPv6, потому что клиент обычно получает такую сеть целиком.
// Ошибка означает неверную настройку: обработчик отвечает 500, а не пропускает
// лимит. Доверять адресу можно только после requireInternalKey.
//
// TODO(stage-3): подключить к лимитам отправки OTP.
func clientNetwork(r *http.Request) (netip.Prefix, error) {
	values := r.Header.Values(clientIPHeader)
	if len(values) != 1 {
		return netip.Prefix{}, errNoClientIP
	}
	addr, err := netip.ParseAddr(values[0])
	if err != nil || addr.Zone() != "" {
		return netip.Prefix{}, errNoClientIP
	}
	addr = addr.Unmap() // ::ffff:192.0.2.1 - это IPv4
	if addr.Is4() {
		return addr.Prefix(32)
	}
	return addr.Prefix(64)
}
