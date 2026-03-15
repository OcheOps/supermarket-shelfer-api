package middleware

import (
	"log/slog"
	"net/http"

	"github.com/supermarket-shelfer/shelfer-api/internal/http/response"
	"github.com/supermarket-shelfer/shelfer-api/internal/types"
)

func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Error("panic recovered", "panic", rec, "path", r.URL.Path)
					response.Err(w, http.StatusInternalServerError, types.CodeInternalError, "internal server error")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
