package api

import (
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"password-manager/model"
	"password-manager/service"
	"strings"
	"testing"
)

func TestDefaultRejectsCustomPassword(t *testing.T) {
	r := gin.New()
	r.Use(PasswordOptions(false))
	r.POST("/change", BatchChangePasswords)
	req := httptest.NewRequest("POST", "/change", strings.NewReader(`{"passwordMode":"custom","newPassword":"Ab12345"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "--password") {
		t.Fatalf("unexpected response: %d %s", w.Code, w.Body.String())
	}
}

func TestHistorySecretsFiltered(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Set("allowCustomPassword", enabled)
		h := model.PasswordHistory{BeforePassword: "custom-value", AfterPassword: service.BuiltinPassword, BeforeShadowHash: "fixture", AfterShadowHash: "fixture"}
		hideHistorySecrets(c, &h)
		if h.AfterPassword != "" || h.BeforeShadowHash != "" || h.AfterShadowHash != "" {
			t.Fatal("builtin or hashes exposed")
		}
		if h.BeforePassword != "" {
			t.Fatal("custom history filtering incorrect")
		}
	}
}

func TestRevealHistoryRequiresServerAuthorization(t *testing.T) {
	for _, tc := range []struct {
		enabled bool
		body    string
		code    int
	}{
		{false, `{"authPassword":"fixture","field":"before"}`, 403},
		{true, `{"authPassword":"fixture","field":"before"}`, 403},
		{true, `not-json`, 400},
	} {
		r := gin.New()
		r.Use(PasswordOptions(tc.enabled))
		r.POST("/history/:id/password", RevealHistoryPassword)
		req := httptest.NewRequest("POST", "/history/1/password", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tc.code {
			t.Fatalf("unexpected response %d", w.Code)
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("secret responses may be cached")
		}
	}
}
