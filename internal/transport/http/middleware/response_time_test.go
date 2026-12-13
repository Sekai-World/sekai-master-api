package middleware

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	responseTimeTestDelay = 20 * time.Millisecond
	// Wide, so a slow runner cannot push the first byte past it.
	responseTimeFirstByteGap = 500 * time.Millisecond
)

func responseTimeMillis(t *testing.T, recorder *httptest.ResponseRecorder) float64 {
	t.Helper()
	// Result() holds the headers as they were sent, not the live map.
	value := recorder.Result().Header.Get(ResponseTimeHeader)
	number, found := strings.CutSuffix(value, "ms")
	if !found {
		t.Fatalf("expected %s to end in ms, got %q", ResponseTimeHeader, value)
	}
	millis, err := strconv.ParseFloat(number, 64)
	if err != nil {
		t.Fatalf("expected %s to carry a number, got %q", ResponseTimeHeader, value)
	}
	return millis
}

func TestResponseTimeIsSetHoweverTheAnswerIsSent(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := map[string]gin.HandlerFunc{
		"json body":       func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) },
		"string body":     func(c *gin.Context) { c.String(http.StatusOK, "ok") },
		"raw write":       func(c *gin.Context) { _, _ = c.Writer.Write([]byte("ok")) },
		"flush first":     func(c *gin.Context) { c.Writer.Flush() },
		"header only":     func(c *gin.Context) { c.Status(http.StatusNoContent) },
		"header sent now": func(c *gin.Context) { c.Status(http.StatusNotModified); c.Writer.WriteHeaderNow() },
		"aborted":         func(c *gin.Context) { c.AbortWithStatus(http.StatusServiceUnavailable) },
	}

	for name, handler := range cases {
		t.Run(name, func(t *testing.T) {
			router := gin.New()
			router.Use(ResponseTime())
			router.GET("/", func(c *gin.Context) {
				time.Sleep(responseTimeTestDelay)
				handler(c)
			})

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

			millis := responseTimeMillis(t, recorder)
			minimum := float64(responseTimeTestDelay / time.Millisecond)
			if millis < minimum {
				t.Fatalf("expected at least %vms, got %vms", minimum, millis)
			}
		})
	}
}

func TestResponseTimeIsSetForUnmatchedRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(ResponseTime())

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/missing", nil))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", recorder.Code)
	}
	responseTimeMillis(t, recorder)
}

func TestResponseTimeStopsAtTheFirstByte(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(ResponseTime())
	router.GET("/", func(c *gin.Context) {
		c.String(http.StatusOK, "first")
		time.Sleep(responseTimeFirstByteGap)
		c.String(http.StatusOK, "second")
	})

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	maximum := float64(responseTimeFirstByteGap / time.Millisecond)
	if millis := responseTimeMillis(t, recorder); millis >= maximum {
		t.Fatalf("expected the time to the first byte, below %vms, got %vms", maximum, millis)
	}
}
