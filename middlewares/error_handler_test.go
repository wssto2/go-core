package middlewares_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/wssto2/go-core/apperr"
	"github.com/wssto2/go-core/middlewares"
)

func TestAClientThatWentAwayIsLoggedAsAWarningWith499(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	log := slog.New(slog.NewTextHandler(&out, nil))

	ctx, cancel := context.WithCancel(t.Context())

	engine := gin.New()
	engine.Use(middlewares.RequestLogger(log), middlewares.ErrorHandler(log, nil, false))
	engine.GET("/offers", func(c *gin.Context) {
		cancel()

		_ = c.Error(apperr.Internal(c.Request.Context().Err()))
	})

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/offers", nil))

	assert.Equal(t, apperr.StatusClientClosedRequest, rec.Code)
	assert.Contains(t, out.String(), "level=WARN")
	assert.Contains(t, out.String(), "status=499")
	assert.Contains(t, out.String(), "latency=")
	assert.NotContains(t, out.String(), "level=ERROR")
}
