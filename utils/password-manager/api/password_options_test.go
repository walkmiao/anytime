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
		if (h.BeforePassword != "") != enabled {
			t.Fatal("custom history filtering incorrect")
		}
	}
}
