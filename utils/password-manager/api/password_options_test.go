package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"net/http/httptest"
	"password-manager/database"
	"password-manager/model"
	"password-manager/service"
	"strings"
	"testing"
	"time"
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

func TestAuthenticatedPasswordRevealInBothModes(t *testing.T) {
	old := database.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	database.DB = db
	t.Cleanup(func() { database.DB = old; conn, _ := db.DB(); conn.Close() })
	if err := db.AutoMigrate(&model.Device{}, &model.PasswordHistory{}); err != nil {
		t.Fatal(err)
	}
	device := model.Device{PasswordEnc: service.BuiltinPassword}
	history := model.PasswordHistory{BeforePassword: "fixture-before", AfterPassword: service.BuiltinPassword}
	if err := db.Create(&device).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&history).Error; err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		r := gin.New()
		r.Use(PasswordOptions(enabled))
		r.POST("/devices/:id/password", GetDevicePassword)
		r.POST("/history/:id/password", RevealHistoryPassword)
		for _, tc := range []struct{ url, field, want string }{
			{fmt.Sprintf("/devices/%d/password", device.ID), "", service.BuiltinPassword},
			{fmt.Sprintf("/history/%d/password", history.ID), "before", "fixture-before"},
			{fmt.Sprintf("/history/%d/password", history.ID), "after", service.BuiltinPassword},
		} {
			body, _ := json.Marshal(map[string]string{"authPassword": service.ExpectedAuthPassword(time.Now()), "field": tc.field})
			req := httptest.NewRequest("POST", tc.url, bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			var got struct {
				Password string `json:"password"`
			}
			json.Unmarshal(w.Body.Bytes(), &got)
			if w.Code != 200 || got.Password != tc.want || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("authenticated reveal failed")
			}
		}
	}
}
