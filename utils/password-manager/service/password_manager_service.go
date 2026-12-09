package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"anytime/utils/ftp"
	"password-manager/model"
	"password-manager/repository"
)

const (
	jobStatusQueued   = "queued"
	jobStatusRunning  = "running"
	jobStatusSuccess  = "success"
	jobStatusPartial  = "partial_success"
	jobStatusFailed   = "failed"
	historyStatusRun  = "running"
	historyStatusOK   = "success"
	historyStatusFail = "failed"
	actionBatchChange = "batch_change"
	actionRollback    = "rollback"
)

type PasswordBatchChangeRequest struct {
	DeviceIDs    []uint `json:"deviceIds"`
	NewPassword  string `json:"newPassword"`
	Reboot       bool   `json:"reboot"`
	Operator     string `json:"operator"`
	Remark       string `json:"remark"`
	AuthPassword string `json:"authPassword"`
	ActionIP     string `json:"actionIp"`
}

type PasswordRollbackRequest struct {
	Operator     string `json:"operator"`
	Remark       string `json:"remark"`
	AuthPassword string `json:"authPassword"`
	ActionIP     string `json:"actionIp"`
}

type PasswordManagerService struct {
	deviceRepo  *repository.DeviceRepository
	historyRepo *repository.PasswordHistoryRepository
	jobRepo     *repository.PasswordJobRepository
}

func NewPasswordManagerService() *PasswordManagerService {
	return &PasswordManagerService{
		deviceRepo:  repository.NewDeviceRepository(),
		historyRepo: repository.NewPasswordHistoryRepository(),
		jobRepo:     repository.NewPasswordJobRepository(),
	}
}

func (s *PasswordManagerService) CreateBatchChangeJob(req PasswordBatchChangeRequest) (*model.PasswordChangeJob, error) {
	if len(req.DeviceIDs) == 0 {
		return nil, errors.New("deviceIds 不能为空")
	}
	if len(req.NewPassword) < 5 || len(req.NewPassword) > 128 || strings.IndexFunc(req.NewPassword, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
		return nil, errors.New("新密码需为5–128个可打印ASCII字符，实际长度与字符组合以设备passwd提示为准；常见固件要求5–8位并包含大小写字母和数字")
	}
	if err := ValidateAuthPassword(req.AuthPassword); err != nil {
		return nil, err
	}

	enabledIDs := make([]uint, 0, len(req.DeviceIDs))
	for _, deviceID := range req.DeviceIDs {
		device, err := s.deviceRepo.GetByID(deviceID)
		if err != nil {
			return nil, err
		}
		if device.Status != 1 {
			continue
		}
		enabledIDs = append(enabledIDs, deviceID)
	}
	if len(enabledIDs) == 0 {
		return nil, errors.New("所选设备均为停用状态")
	}

	targetIDs, err := json.Marshal(enabledIDs)
	if err != nil {
		return nil, fmt.Errorf("序列化 deviceIds 失败: %w", err)
	}

	now := time.Now()
	job := &model.PasswordChangeJob{
		JobName:         fmt.Sprintf("batch-change-%s", now.Format("20060102-150405")),
		Operator:        req.Operator,
		Remark:          req.Remark,
		Status:          jobStatusQueued,
		Reboot:          req.Reboot,
		TargetDeviceIDs: string(targetIDs),
		TotalCount:      len(enabledIDs),
		StartedAt:       nil,
		FinishedAt:      nil,
	}

	if err := s.jobRepo.Create(job); err != nil {
		return nil, err
	}

	req.DeviceIDs = enabledIDs
	if os.Getenv("PASSWORD_MANAGER_SYNC_BATCH_JOB") == "1" {
		s.runBatchChange(job.ID, req)
		return job, nil
	}
	go s.runBatchChange(job.ID, req)

	return job, nil
}

func (s *PasswordManagerService) runBatchChange(jobID uint, req PasswordBatchChangeRequest) {
	now := time.Now()
	job, err := s.jobRepo.GetByID(jobID)
	if err != nil {
		return
	}
	job.Status = jobStatusRunning
	job.StartedAt = &now
	_ = s.jobRepo.Update(job)

	var successCount int
	var failedCount int
	var jobError string

	for index, deviceID := range req.DeviceIDs {
		if err := s.changeSingleDevice(job.ID, deviceID, req); err != nil {
			failedCount++
			if jobError == "" {
				jobError = err.Error()
			}
			var policy *ftp.PasswordRuleError
			if errors.As(err, &policy) {
				jobError = fmt.Sprintf("%s 已暂停后续%d台设备，请重新输入；已成功设备不要重复选择。", policy.Error(), len(req.DeviceIDs)-index-1)
				break
			}
			continue
		}
		successCount++
	}

	finishedAt := time.Now()
	job.SuccessCount = successCount
	job.FailedCount = failedCount
	job.FinishedAt = &finishedAt
	job.ErrorMessage = jobError
	switch {
	case failedCount == 0:
		job.Status = jobStatusSuccess
	case successCount == 0:
		job.Status = jobStatusFailed
	default:
		job.Status = jobStatusPartial
	}
	_ = s.jobRepo.Update(job)
}

func (s *PasswordManagerService) changeSingleDevice(jobID uint, deviceID uint, req PasswordBatchChangeRequest) error {
	device, err := s.deviceRepo.GetByID(deviceID)
	if err != nil {
		history := &model.PasswordHistory{
			JobID:    jobID,
			DeviceID: deviceID,
			Action:   actionBatchChange,
			Operator: req.Operator,
			ActionIP: req.ActionIP,
			Remark:   req.Remark,
			Status:   historyStatusFail,
			Reboot:   req.Reboot,
			SourceID: 0,
		}
		history.ErrorMessage = err.Error()
		_ = s.historyRepo.Create(history)
		return err
	}
	if device.Status != 1 {
		return fmt.Errorf("设备 %d 已停用，跳过批量改密", deviceID)
	}
	history := &model.PasswordHistory{
		JobID:    jobID,
		DeviceID: deviceID,
		Action:   actionBatchChange,
		Operator: req.Operator,
		ActionIP: req.ActionIP,
		Remark:   req.Remark,
		Status:   historyStatusRun,
		Reboot:   req.Reboot,
		SourceID: 0,
	}
	history.IP = device.IP
	history.Username = device.Username
	currentPassword := device.PasswordEnc
	if currentPassword == "" {
		currentPassword = "root"
	}
	decryptedCurrentPassword, err := decryptPasswordValue(currentPassword)
	if err != nil {
		return s.finishHistoryWithError(history, err)
	}
	history.BeforePassword = currentPassword
	history.AfterPassword, err = encryptPasswordValue(req.NewPassword)
	if err != nil {
		return err
	}
	history.BeforeShadowHash = device.ShadowHash
	if history.BeforePassword, err = encryptPasswordValue(history.BeforePassword); err != nil {
		return s.finishHistoryWithError(history, err)
	}
	if err := s.historyRepo.Create(history); err != nil {
		return err
	}

	device.PasswordEnc = currentPassword

	host, port := ResolveDeviceTarget(device.IP, device.Port)
	client, err := ftp.NewTelnetClient(host, port)
	if err != nil {
		return s.finishHistoryWithError(history, err)
	}
	defer client.Close()

	if err := client.Login(device.Username, decryptedCurrentPassword); err != nil {
		return s.finishHistoryWithError(history, err)
	}

	if history.BeforeShadowHash == "" {
		history.BeforeShadowHash, err = client.GetShadowHash("root")
		if err != nil {
			return s.finishHistoryWithError(history, err)
		}
	}

	newShadowHash, err := client.ChangePasswd(req.NewPassword)
	if err != nil {
		return s.finishHistoryWithError(history, err)
	}

	if err := client.PersistRootShadow(newShadowHash); err != nil {
		_, rollbackErr := client.ChangePasswd(decryptedCurrentPassword)
		if rollbackErr == nil {
			_ = client.PersistRootShadow(history.BeforeShadowHash)
		}
		return s.finishHistoryWithError(history, fmt.Errorf("持久化新 shadow 失败: %w", err))
	}

	if req.Reboot {
		if err := client.Reboot(); err != nil {
			return s.finishHistoryWithError(history, fmt.Errorf("重启设备失败: %w", err))
		}
	}

	now := time.Now()
	encryptedNewPassword, err := encryptPasswordValue(req.NewPassword)
	if err != nil {
		return s.finishHistoryWithError(history, err)
	}
	device.PasswordEnc = encryptedNewPassword
	device.ShadowHash = newShadowHash
	device.PasswordVersion++
	device.LastPwdChangeAt = &now
	if err := s.deviceRepo.Update(device); err != nil {
		return s.finishHistoryWithError(history, err)
	}

	history.AfterPassword = encryptedNewPassword
	history.AfterShadowHash = newShadowHash
	history.Status = historyStatusOK
	history.FinishedAt = &now
	return s.updateHistory(history)
}

func (s *PasswordManagerService) finishHistoryWithError(history *model.PasswordHistory, err error) error {
	now := time.Now()
	history.Status = historyStatusFail
	history.ErrorMessage = err.Error()
	history.FinishedAt = &now
	if updateErr := s.updateHistory(history); updateErr != nil {
		return updateErr
	}
	return err
}

func (s *PasswordManagerService) updateHistory(history *model.PasswordHistory) error {
	return s.historyRepo.Update(history)
}

func (s *PasswordManagerService) GetJob(id uint) (*model.PasswordChangeJob, error) {
	return s.jobRepo.GetByID(id)
}

func (s *PasswordManagerService) ListJobs(page, pageSize int) ([]model.PasswordChangeJob, int64, error) {
	return s.jobRepo.List(page, pageSize)
}

func (s *PasswordManagerService) ListHistory(deviceID uint, page, pageSize int) ([]model.PasswordHistory, int64, error) {
	items, total, err := s.historyRepo.ListByDeviceID(deviceID, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	if err := decryptHistoryItems(items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *PasswordManagerService) GetHistory(id uint) (*model.PasswordHistory, error) {
	history, err := s.historyRepo.GetByID(id)
	if err != nil {
		return nil, err
	}
	if err := decryptHistoryItem(history); err != nil {
		return nil, err
	}
	return history, nil
}

func (s *PasswordManagerService) RollbackHistory(historyID uint, req PasswordRollbackRequest) (*model.PasswordHistory, error) {
	target, err := s.historyRepo.GetByID(historyID)
	if err != nil {
		return nil, err
	}
	if target.Status != historyStatusOK {
		return nil, fmt.Errorf("历史记录状态不是成功，无法回滚")
	}
	if target.BeforePassword == "" || target.BeforeShadowHash == "" {
		return nil, fmt.Errorf("历史记录缺少可回滚的 password 或 shadow hash")
	}
	if err := ValidateAuthPassword(req.AuthPassword); err != nil {
		return nil, err
	}
	if err := decryptHistoryItem(target); err != nil {
		return nil, err
	}

	device, err := s.deviceRepo.GetByID(target.DeviceID)
	if err != nil {
		return nil, err
	}
	if device.PasswordEnc == "" {
		device.PasswordEnc = "root"
	}
	currentPassword, err := decryptPasswordValue(device.PasswordEnc)
	if err != nil {
		return nil, err
	}

	rollbackHistory := &model.PasswordHistory{
		JobID:            target.JobID,
		DeviceID:         device.ID,
		IP:               device.IP,
		Username:         device.Username,
		Operator:         req.Operator,
		ActionIP:         req.ActionIP,
		Remark:           req.Remark,
		Action:           actionRollback,
		Status:           historyStatusRun,
		Reboot:           false,
		SourceID:         target.ID,
		BeforePassword:   device.PasswordEnc,
		BeforeShadowHash: device.ShadowHash,
		AfterPassword:    target.BeforePassword,
		AfterShadowHash:  target.BeforeShadowHash,
	}
	rollbackHistory.BeforePassword, err = encryptPasswordValue(rollbackHistory.BeforePassword)
	if err != nil {
		return nil, err
	}
	rollbackHistory.AfterPassword, err = encryptPasswordValue(rollbackHistory.AfterPassword)
	if err != nil {
		return nil, err
	}
	if err := s.historyRepo.Create(rollbackHistory); err != nil {
		return nil, err
	}

	host, port := ResolveDeviceTarget(device.IP, device.Port)
	client, err := ftp.NewTelnetClient(host, port)
	if err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	defer client.Close()

	if err := client.Login(device.Username, currentPassword); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}

	targetBeforePassword, err := decryptPasswordValue(target.BeforePassword)
	if err != nil {
		return nil, err
	}
	if _, err := client.ChangePasswd(targetBeforePassword); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}

	if err := client.PersistRootShadow(target.BeforeShadowHash); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}

	now := time.Now()
	device.ShadowHash = target.BeforeShadowHash
	device.PasswordVersion++
	device.LastPwdChangeAt = &now
	encryptedRollbackPassword, err := encryptPasswordValue(target.BeforePassword)
	if err != nil {
		return nil, err
	}
	device.PasswordEnc = encryptedRollbackPassword
	if err := s.deviceRepo.Update(device); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}

	rollbackHistory.Status = historyStatusOK
	rollbackHistory.FinishedAt = &now
	if err := s.historyRepo.Update(rollbackHistory); err != nil {
		return nil, err
	}
	if err := decryptHistoryItem(rollbackHistory); err != nil {
		return nil, err
	}
	return rollbackHistory, nil
}

func (s *PasswordManagerService) finishRollbackHistoryWithError(history *model.PasswordHistory, err error) error {
	now := time.Now()
	history.Status = historyStatusFail
	history.ErrorMessage = err.Error()
	history.FinishedAt = &now
	if updateErr := s.historyRepo.Update(history); updateErr != nil {
		return updateErr
	}
	return err
}

func ResolveDeviceTarget(target string, port string) (string, string) {
	target = strings.TrimSpace(target)
	if target == "" {
		return "", ftp.DefaultTelnetPort()
	}

	if host, port, err := net.SplitHostPort(target); err == nil {
		if port == "" {
			port = ftp.DefaultTelnetPort()
		}
		return host, port
	}

	if strings.TrimSpace(port) == "" {
		port = ftp.DefaultTelnetPort()
	}
	return target, port
}

func decryptHistoryItems(items []model.PasswordHistory) error {
	for i := range items {
		if err := decryptHistoryItem(&items[i]); err != nil {
			return err
		}
	}
	return nil
}

func decryptHistoryItem(item *model.PasswordHistory) error {
	if item == nil {
		return nil
	}
	if item.BeforePassword != "" {
		value, err := decryptPasswordValue(item.BeforePassword)
		if err != nil {
			return err
		}
		item.BeforePassword = value
	}
	if item.AfterPassword != "" {
		value, err := decryptPasswordValue(item.AfterPassword)
		if err != nil {
			return err
		}
		item.AfterPassword = value
	}
	return nil
}
