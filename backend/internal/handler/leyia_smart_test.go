package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLeyiaTerminalProbe(t *testing.T) {
	for _, tt := range []struct {
		name, wire string
		want       int
	}{
		{"success", "event: response.completed\ndata: {\"type\":\"response.completed\"}\n\n", 0},
		{"text", "data: {\"type\":\"response.output_text.delta\",\"delta\":\"response.failed\"}\n\n", 0},
		{"failed", "data: {\"type\":\"response.failed\",\"response\":{\"error\":{\"code\":\"invalid_request\"}}}\n\n", 400},
		{"limited", "event: error\r\ndata: {\"error\":{\"type\":\"rate_limit_error\"}}\r\n\r\n", 429},
		{"incomplete frame", "data: {\"type\":\"error\",\"error\":{\"type\":\"upstream_error\"}}", 502},
		{"json", "{\"type\":\"error\"}", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
			w := acquireOpsCaptureWriter(c.Writer)
			defer releaseOpsCaptureWriter(w)
			w.setContext(c)
			split := len(tt.wire) / 2
			if _, err := w.WriteString(tt.wire[:split]); err != nil {
				t.Fatal(err)
			}
			w.Flush()
			if !rec.Flushed || rec.Body.String() != tt.wire[:split] {
				t.Fatal("visible stream delayed")
			}
			if _, err := w.Write([]byte(tt.wire[split:])); err != nil {
				t.Fatal(err)
			}
			if got := w.LeyiaTerminalStatus(); got != tt.want {
				t.Fatalf("got %d want %d", got, tt.want)
			}
			if rec.Body.String() != tt.wire || w.Status() != 200 {
				t.Fatal("wire response modified")
			}
			w.finalizeCapture()
			_, found := w.capturedTerminalError()
			if found != (tt.want != 0) {
				t.Fatal("original Ops signal lost")
			}
		})
	}
}
