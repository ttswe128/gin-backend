package middleware

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ttswe128/gin-backend/internal/apperror"
)

type problem struct {
	Title    string            `json:"title"`
	Status   int               `json:"status"`
	Detail   string            `json:"detail"`
	Instance string            `json:"instance"`
	Errors   map[string]string `json:"errors,omitempty"`
}

func ErrorHandler(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 || c.Writer.Written() {
			return
		}
		writeError(c, logger, c.Errors.Last().Err)
	}
}

func Recovery(logger *slog.Logger) gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, rec any) {
		logger.Error("Unhandled panic while processing request", "panic", rec)
		writeProblem(c, http.StatusInternalServerError, "Internal Server Error", "Unexpected server error", nil)
	})
}

func writeError(c *gin.Context, logger *slog.Logger, err error) {
	var (
		notFound     *apperror.NotFoundError
		badRequest   *apperror.BadRequestError
		validation   *apperror.ValidationError
		typeMismatch *apperror.TypeMismatchError
		unreadable   *apperror.UnreadableBodyError
		httpErr      *apperror.HTTPError
		pgErr        *pgconn.PgError
	)
	switch {
	case errors.As(err, &notFound):
		writeProblem(c, http.StatusNotFound, "Resource Not Found", notFound.Message, nil)
	case errors.As(err, &badRequest):
		writeProblem(c, http.StatusBadRequest, "Bad Request", badRequest.Message, nil)
	case errors.As(err, &validation):
		writeProblem(c, http.StatusBadRequest, "Bad Request", "Validation failed", validation.Errors)
	case errors.As(err, &typeMismatch):
		writeProblem(c, http.StatusBadRequest, "Bad Request", typeMismatch.Error(), nil)
	case errors.As(err, &unreadable):
		writeProblem(c, http.StatusBadRequest, "Bad Request", "Malformed request body", nil)
	case errors.As(err, &pgErr) && strings.HasPrefix(pgErr.Code, "23"): // class 23: integrity constraint violation
		logger.Warn("Database constraint violation", "error", pgErr.Message)
		writeProblem(c, http.StatusBadRequest, "Bad Request", "Database constraint violation", nil)
	case errors.As(err, &httpErr):
		writeProblem(c, httpErr.Status, httpErr.Title, httpErr.Detail, nil)
	default:
		logger.Error("Unhandled error while processing request", "error", err)
		writeProblem(c, http.StatusInternalServerError, "Internal Server Error", "Unexpected server error", nil)
	}
}

func writeProblem(c *gin.Context, status int, title, detail string, errs map[string]string) {
	c.Header("Content-Type", "application/problem+json")
	c.AbortWithStatusJSON(status, problem{
		Title:    title,
		Status:   status,
		Detail:   detail,
		Instance: c.Request.URL.Path,
		Errors:   errs,
	})
}
