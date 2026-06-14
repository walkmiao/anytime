package database

import (
	"password-manager/model"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var DB *gorm.DB

func Init() error {

	db, err := gorm.Open(
		sqlite.Open("./data/password.db"),
		&gorm.Config{},
	)
	if err != nil {
		return err
	}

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
