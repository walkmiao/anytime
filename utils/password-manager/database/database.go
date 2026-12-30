package database

import (
	"password-manager/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

func Init() error {

	db, err := gorm.Open(
		sqlite.Open("./data/password.db"),
		&gorm.Config{Logger: logger.Default.LogMode(logger.Silent)},
	)
	if err != nil {
		return err
	}

	// SQLite writes are serialized; device network operations remain concurrent.
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	sqlDB.SetMaxOpenConns(1)
	err = db.AutoMigrate(
		&model.Device{},
		&model.PasswordChangeJob{},
		&model.PasswordHistory{},
	)

	if err != nil {
		return err
	}

	DB = db

	return nil
}
