package service

import (
	"password-manager/model"
	"password-manager/repository"
	"time"
)

type DeviceService struct {
	repo *repository.DeviceRepository
}

type DeviceListFilter = repository.DeviceListFilter

func NewDeviceService() *DeviceService {
	return &DeviceService{
		repo: repository.NewDeviceRepository(),
	}
}

func (s *DeviceService) Create(
	device *model.Device,
) error {
	if device.Username == "" {
		device.Username = "root"
	}
	if device.Port == "" {
		device.Port = "23"
	}
	if device.PasswordEnc == "" {
		device.PasswordEnc = "root"
	}
	if device.Branch == "" {
		device.Branch = "未填写"
	}
	device.Status = 1

	encryptedPassword, err := encryptPasswordValue(device.PasswordEnc)
	if err != nil {
		return err
	}
	device.PasswordEnc = encryptedPassword

	return s.repo.Create(device)
}

func (s *DeviceService) Update(
	id uint,
	req *model.Device,
) error {

	device, err := s.repo.GetByID(id)
	if err != nil {
		return err
	}

	device.Name = req.Name
	device.IP = req.IP
	device.Port = req.Port
	if device.Port == "" {
		device.Port = "23"
	}
	device.Branch = req.Branch
	device.Location = req.Location
	device.Username = req.Username
	if req.PasswordEnc != "" {
		encryptedPassword, err := encryptPasswordValue(req.PasswordEnc)
		if err != nil {
			return err
		}
		device.PasswordEnc = encryptedPassword
	}
	device.ShadowHash = req.ShadowHash
	device.Remark = req.Remark
	device.Status = req.Status
	if device.Status == 0 {
		device.TelnetOnline = false
		device.TelnetCheckedAt = nil
	}

	return s.repo.Update(device)
}

func (s *DeviceService) Delete(id uint) error {
	return s.repo.Delete(id)
}

func (s *DeviceService) Get(id uint) (*model.Device, error) {
	device, err := s.repo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if device.PasswordEnc != "" {
		password, err := decryptPasswordValue(device.PasswordEnc)
		if err != nil {
			return nil, err
		}
		device.PasswordEnc = password
	}
	return device, nil
}

func (s *DeviceService) List(
	page int,
	pageSize int,
	filter DeviceListFilter,
) ([]model.Device, int64, error) {
	devices, total, err := s.repo.List(page, pageSize, filter)
	if err != nil {
		return nil, 0, err
	}
	for i := range devices {
		if devices[i].PasswordEnc == "" {
			continue
		}
		password, err := decryptPasswordValue(devices[i].PasswordEnc)
		if err != nil {
			return nil, 0, err
		}
		devices[i].PasswordEnc = password
	}
	return devices, total, nil
}

func (s *DeviceService) GetByIP(ip string) (*model.Device, bool, error) {
	device, found, err := s.repo.GetByIP(ip)
	if err != nil || !found || device == nil {
		return device, found, err
	}
	if device.PasswordEnc != "" {
		password, err := decryptPasswordValue(device.PasswordEnc)
		if err != nil {
			return nil, false, err
		}
		device.PasswordEnc = password
	}
	return device, true, nil
}

func (s *DeviceService) ListAll() ([]model.Device, error) {
	devices, err := s.repo.ListAll()
	if err != nil {
		return nil, err
	}
	for i := range devices {
		if devices[i].PasswordEnc == "" {
			continue
		}
		password, err := decryptPasswordValue(devices[i].PasswordEnc)
		if err != nil {
			return nil, err
		}
		devices[i].PasswordEnc = password
	}
	return devices, nil
}

func (s *DeviceService) ListEnabledAll() ([]model.Device, error) {
	devices, err := s.repo.ListEnabledAll()
	if err != nil {
		return nil, err
	}
	for i := range devices {
		if devices[i].PasswordEnc == "" {
			continue
		}
		password, err := decryptPasswordValue(devices[i].PasswordEnc)
		if err != nil {
			return nil, err
		}
		devices[i].PasswordEnc = password
	}
	return devices, nil
}

func (s *DeviceService) EnsureEncryptedStorage() error {
	devices, err := s.repo.ListAll()
	if err != nil {
		return err
	}
	for i := range devices {
		if devices[i].PasswordEnc == "" || isEncryptedPassword(devices[i].PasswordEnc) {
			continue
		}
		encrypted, err := encryptPasswordValue(devices[i].PasswordEnc)
		if err != nil {
			return err
		}
		devices[i].PasswordEnc = encrypted
		if err := s.repo.Update(&devices[i]); err != nil {
			return err
		}
	}

	historyRepo := repository.NewPasswordHistoryRepository()
	histories, err := historyRepo.ListAll()
	if err != nil {
		return err
	}
	for i := range histories {
		changed := false
		if histories[i].BeforePassword != "" && !isEncryptedPassword(histories[i].BeforePassword) {
			encrypted, err := encryptPasswordValue(histories[i].BeforePassword)
			if err != nil {
				return err
			}
			histories[i].BeforePassword = encrypted
			changed = true
		}
		if histories[i].AfterPassword != "" && !isEncryptedPassword(histories[i].AfterPassword) {
			encrypted, err := encryptPasswordValue(histories[i].AfterPassword)
			if err != nil {
				return err
			}
			histories[i].AfterPassword = encrypted
			changed = true
		}
		if changed {
			if err := historyRepo.Update(&histories[i]); err != nil {
				return err
			}
		}
	}

	return nil
}

func (s *DeviceService) UpdateOnlineState(id uint, online bool, checkedAt time.Time) error {
	return s.repo.UpdateOnlineState(id, online, checkedAt)
}

func (s *DeviceService) CountOnline() (int64, error) {
	return s.repo.CountOnline()
}

func (s *DeviceService) CountAll() (int64, error) {
	return s.repo.CountAll()
}

func (s *DeviceService) CountEnabled() (int64, error) {
	return s.repo.CountEnabled()
}
