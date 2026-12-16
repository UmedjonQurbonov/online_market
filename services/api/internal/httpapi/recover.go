package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/go-chi/chi/v5"
)

// recoverer отвечает 500, если обработчик запаниковал. В лог идёт шаблон
// маршрута, а не адрес: в адресе бывает токен заказа.
func recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			reason := recover()
			if reason == nil {
				return
			}
			if reason == http.ErrAbortHandler {
				panic(reason) // так обработчик обрывает соединение намеренно
			}
			slog.Error("panic", "error", fmt.Sprint(reason), "route", r.Method+" "+chi.RouteContext(r.Context()).RoutePattern(), "stack", string(debug.Stack()))
			writeError(w, http.StatusInternalServerError, codeInternal)
		}()
		next.ServeHTTP(w, r)
	})
}
