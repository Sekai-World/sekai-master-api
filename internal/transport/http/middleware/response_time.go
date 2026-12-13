package middleware

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

// ResponseTimeHeader reports how long the server took to produce the answer,
// in milliseconds, for example "12.345ms" (docs/api.md, "Response Time
// Header").
const ResponseTimeHeader = "X-Response-Time"

// ResponseTime sets ResponseTimeHeader on every answer. The time runs from
// the moment the request reaches this handler to the moment the response
// headers are sent, so install it first: for a buffered answer that is the
// whole handler time, for a streamed one the time to the first byte.
func ResponseTime() gin.HandlerFunc {
	return func(c *gin.Context) {
		writer := &responseTimeWriter{ResponseWriter: c.Writer, start: time.Now()}
		c.Writer = writer
		c.Next()
		// An answer without a body is committed by gin after the handlers
		// return, on its own writer, so stamp it here.
		writer.stamp()
	}
}

// responseTimeWriter stamps the header just before the response headers are
// sent. Every method that can send them is overridden, because gin's writer
// calls its own WriteHeaderNow, not this one's.
type responseTimeWriter struct {
	gin.ResponseWriter
	start time.Time
}

func (w *responseTimeWriter) stamp() {
	if w.Written() {
		return
	}
	elapsed := float64(time.Since(w.start)) / float64(time.Millisecond)
	w.Header().Set(ResponseTimeHeader, strconv.FormatFloat(elapsed, 'f', 3, 64)+"ms")
}

func (w *responseTimeWriter) WriteHeaderNow() {
	w.stamp()
	w.ResponseWriter.WriteHeaderNow()
}

func (w *responseTimeWriter) Write(data []byte) (int, error) {
	w.stamp()
	return w.ResponseWriter.Write(data)
}

func (w *responseTimeWriter) WriteString(data string) (int, error) {
	w.stamp()
	return w.ResponseWriter.WriteString(data)
}

func (w *responseTimeWriter) Flush() {
	w.stamp()
	w.ResponseWriter.Flush()
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (w *responseTimeWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
