package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRequestSourceIP(t *testing.T) {
	gin.SetMode(gin.TestMode)

	req := httptest.NewRequest(http.MethodPost, "http://example.com", nil)
	req.Header.Set("X-Forwarded-For", "10.1.2.3, 10.1.2.4")
	req.Header.Set("X-Real-IP", "10.9.9.9")
	req.RemoteAddr = "[::1]:12345"

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = req

	if got := RequestSourceIP(c); got != "10.1.2.3" {
		t.Fatalf("unexpected ip: %s", got)
	}
}
