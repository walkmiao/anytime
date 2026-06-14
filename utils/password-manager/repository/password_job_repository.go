package repository

import (
	"password-manager/database"
	"password-manager/model"
)

type PasswordJobRepository struct{}

func NewPasswordJobRepository() *PasswordJobRepository {
	return &PasswordJobRepository{}
}

func (r *PasswordJobRepository) Create(job *model.PasswordChangeJob) error {
	return database.DB.Create(job).Error
}

func (r *PasswordJobRepository) Update(job *model.PasswordChangeJob) error {
	return database.DB.Save(job).Error
}

func (r *PasswordJobRepository) GetByID(id uint) (*model.PasswordChangeJob, error) {
	var job model.PasswordChangeJob
	if err := database.DB.First(&job, id).Error; err != nil {
		return nil, err
	}
	return &job, nil
}

func (r *PasswordJobRepository) List(page, pageSize int) ([]model.PasswordChangeJob, int64, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	var items []model.PasswordChangeJob
	var total int64

	query := database.DB.Model(&model.PasswordChangeJob{})
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.Order("id desc").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error
	return items, total, err
}
