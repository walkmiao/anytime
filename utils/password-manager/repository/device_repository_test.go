package repository

import (
	"path/filepath"
	"testing"

	"password-manager/database"
	"password-manager/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestDeviceRepositoryGetByIPNotFound(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "password.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&model.Device{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	oldDB := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
	})

	repo := NewDeviceRepository()
	device, found, err := repo.GetByIP("192.168.1.100")
	if err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
	if found {
		t.Fatalf("expected not found")
	}
	if device != nil {
		t.Fatalf("expected nil device, got %#v", device)
	}
}
