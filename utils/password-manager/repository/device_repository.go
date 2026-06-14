package repository

import (
	"strings"
	"time"

	"password-manager/database"
	"password-manager/model"

	"gorm.io/gorm"
)

type DeviceRepository struct{}

func NewDeviceRepository() *DeviceRepository {
	return &DeviceRepository{}
}

func (r *DeviceRepository) Create(device *model.Device) error {
	return database.DB.Create(device).Error
}

func (r *DeviceRepository) Update(device *model.Device) error {
	return database.DB.Save(device).Error
}

func (r *DeviceRepository) Delete(id uint) error {
	return database.DB.Delete(
		&model.Device{},
		id,
	).Error
}

func (r *DeviceRepository) GetByID(id uint) (*model.Device, error) {

	var device model.Device

	err := database.DB.
		First(&device, id).
		Error

	if err != nil {
		return nil, err
	}

	return &device, nil
}

type DeviceListFilter struct {
	Keyword  string
	Branch   string
	IP       string
	Username string
}

func (r *DeviceRepository) List(
	page int,
	pageSize int,
	filter DeviceListFilter,
) ([]model.Device, int64, error) {

	var devices []model.Device

	var total int64

	query := database.DB.Model(&model.Device{})
	if keyword := strings.TrimSpace(filter.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where(
			"name LIKE ? OR ip LIKE ? OR branch LIKE ? OR username LIKE ?",
			like, like, like, like,
		)
	}
	if branch := strings.TrimSpace(filter.Branch); branch != "" {
		query = query.Where("branch LIKE ?", "%"+branch+"%")
	}
	if ip := strings.TrimSpace(filter.IP); ip != "" {
		query = query.Where("ip LIKE ?", "%"+ip+"%")
	}
	if username := strings.TrimSpace(filter.Username); username != "" {
		query = query.Where("username LIKE ?", "%"+username+"%")
	}

	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	err := query.
		Order("id desc").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&devices).
		Error

	return devices, total, err
}

func (r *DeviceRepository) ListAll() ([]model.Device, error) {
	var devices []model.Device
	err := database.DB.
		Order("id desc").
		Find(&devices).
		Error
	return devices, err
}

func (r *DeviceRepository) ListEnabledAll() ([]model.Device, error) {
	var devices []model.Device
	err := database.DB.
		Where("status = ?", 1).
		Order("id desc").
		Find(&devices).
		Error
	return devices, err
}

func (r *DeviceRepository) CountAll() (int64, error) {
	var total int64
	err := database.DB.Model(&model.Device{}).
		Count(&total).
		Error
	return total, err
}

func (r *DeviceRepository) CountEnabled() (int64, error) {
	var total int64
	err := database.DB.Model(&model.Device{}).
		Where("status = ?", 1).
		Count(&total).
		Error
	return total, err
}

func (r *DeviceRepository) CountOnline() (int64, error) {
	var total int64
	err := database.DB.Model(&model.Device{}).
		Where("status = ?", 1).
		Where("telnet_online = ?", true).
		Count(&total).
		Error
	return total, err
}

func (r *DeviceRepository) UpdateOnlineState(id uint, online bool, checkedAt time.Time) error {
	return database.DB.Model(&model.Device{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"telnet_online":     online,
			"telnet_checked_at": checkedAt,
		}).Error
}

func (r *DeviceRepository) GetByIP(ip string) (*model.Device, bool, error) {
	var device model.Device

	err := database.DB.
		Where("ip = ?", ip).
		First(&device).
		Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, false, nil
		}
		return nil, false, err
	}

	return &device, true, nil
}
