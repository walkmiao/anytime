package repository

import (
	"password-manager/database"
	"password-manager/model"
)

type PasswordHistoryRepository struct{}

func NewPasswordHistoryRepository() *PasswordHistoryRepository {
	return &PasswordHistoryRepository{}
}

func (r *PasswordHistoryRepository) Create(history *model.PasswordHistory) error {
	return database.DB.Create(history).Error
}

func (r *PasswordHistoryRepository) Update(history *model.PasswordHistory) error {
	return database.DB.Save(history).Error
}

func (r *PasswordHistoryRepository) GetByID(id uint) (*model.PasswordHistory, error) {
	var history model.PasswordHistory
	if err := database.DB.First(&history, id).Error; err != nil {
		return nil, err
	}
	return &history, nil
}

func (r *PasswordHistoryRepository) ListByDeviceID(deviceID uint, page, pageSize int) ([]model.PasswordHistory, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	var items []model.PasswordHistory
	var total int64

	query := database.DB.Model(&model.PasswordHistory{})
	if deviceID > 0 {
		query = query.Where("device_id = ?", deviceID)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.Order("id desc").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error
	return items, total, err
}

func (r *PasswordHistoryRepository) ListAll() ([]model.PasswordHistory, error) {
	var items []model.PasswordHistory
	err := database.DB.Order("id desc").Find(&items).Error
	return items, err
}
