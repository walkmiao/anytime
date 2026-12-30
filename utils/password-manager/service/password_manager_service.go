package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strings"
	"time"

	"anytime/utils/ftp"
	"password-manager/database"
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

const BuiltinPassword = "Sbbdlyx123"

type PasswordBatchChangeRequest struct {
	PasswordMode string `json:"passwordMode"`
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
	switch req.PasswordMode {
	case "", "custom":
	case "builtin":
		req.NewPassword = BuiltinPassword
	default:
		return nil, errors.New("passwordMode 只能为 custom 或 builtin")
	}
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
	seen := make(map[uint]bool)
	for _, deviceID := range req.DeviceIDs {
		if seen[deviceID] {
			continue
		}
		seen[deviceID] = true
		device, err := s.deviceRepo.GetByID(deviceID)
		if err != nil {
			return nil, err
		}
		if device.Username != "root" {
			return nil, fmt.Errorf("设备 %d 仅支持 root 账号改密", deviceID)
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

	release, err := reserveDevices(enabledIDs)
	if err != nil {
		return nil, err
	}
	if err := s.jobRepo.Create(job); err != nil {
		release()
		return nil, err
	}

	req.DeviceIDs = enabledIDs
	if os.Getenv("PASSWORD_MANAGER_SYNC_BATCH_JOB") == "1" {
		defer release()
		s.runBatchChange(job.ID, req)
		return job, nil
	}
	go func() { defer release(); s.runBatchChange(job.ID, req) }()

	return job, nil
}

func (s *PasswordManagerService) runBatchChange(jobID uint, req PasswordBatchChangeRequest) {
	now := time.Now()
	job, err := s.jobRepo.GetByID(jobID)
	if err != nil {
		slog.Error("load password job failed", "job_id", jobID, "error", err)
		return
	}
	job.Status = jobStatusRunning
	job.StartedAt = &now
	if err := s.jobRepo.Update(job); err != nil {
		slog.Error("save password job failed", "job_id", jobID, "error", err)
		return
	}

	var successCount int
	var failedCount int
	var jobError string

	runDeviceGroups(req.DeviceIDs, func(deviceID uint) error {
		return s.changeSingleDevice(job.ID, deviceID, req)
	}, func(deviceID uint, err error) bool {
		pause := false
		if err != nil {
			failedCount++
			if jobError == "" {
				jobError = fmt.Sprintf("设备 %d: %v", deviceID, err)
			}
			var policy *ftp.PasswordRuleError
			var unresolved int64
			queryErr := database.DB.Model(&model.PasswordHistory{}).Where("job_id = ? AND device_id = ? AND status IN ?", jobID, deviceID, []string{"unknown", "changed_incomplete"}).Count(&unresolved).Error
			pause = errors.As(err, &policy) || queryErr != nil || unresolved > 0
		} else {
			successCount++
		}
		job.SuccessCount, job.FailedCount = successCount, failedCount
		if e := s.jobRepo.Update(job); e != nil {
			slog.Error("save job progress failed", "job_id", jobID, "error", e)
			jobError += "；保存任务进度失败，请核对历史"
			pause = true
		}
		if pause {
			jobError += "；本组其余设备完成后暂停，后续组未启动，请核对历史并重新输入，勿重复选择已成功设备"
		}
		return pause
	})

	finishedAt := time.Now()
	job.SuccessCount = successCount
	job.FailedCount = failedCount
	job.FinishedAt = &finishedAt
	job.ErrorMessage = jobError
	job.SkippedCount = job.TotalCount - successCount - failedCount
	var unknown int64
	if e := database.DB.Model(&model.PasswordHistory{}).Where("job_id = ? AND status IN ?", job.ID, []string{"unknown", "changed_incomplete"}).Count(&unknown).Error; e != nil {
		slog.Error("count unknown failed", "job_id", jobID, "error", e)
		unknown = 1
		jobError += "；结果统计失败，请核对历史"
	}
	job.UnknownCount = int(unknown)
	switch {
	case job.UnknownCount > 0:
		job.Status = "needs_attention"
	case failedCount == 0 && job.SkippedCount == 0:
		job.Status = jobStatusSuccess
	case successCount == 0:
		job.Status = jobStatusFailed
	default:
		job.Status = jobStatusPartial
	}
	if e := s.jobRepo.Update(job); e != nil {
		slog.Error("finish password job failed", "job_id", jobID, "error", e)
	}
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
		if e := s.historyRepo.Create(history); e != nil {
			return errors.Join(err, fmt.Errorf("保存失败历史失败: %w", e))
		}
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
	history.BeforePassword, err = encryptPasswordValue(currentPassword)
	if err != nil {
		return s.finishHistoryWithError(history, err)
	}
	history.AfterPassword, err = encryptPasswordValue(req.NewPassword)
	if err != nil {
		return s.finishHistoryWithError(history, err)
	}
	history.BeforeShadowHash = device.ShadowHash
	if err := s.historyRepo.Create(history); err != nil {
		return err
	}

	host, port := ResolveDeviceTarget(device.IP, device.Port)
	fail := func(err error) error { return s.finishHistoryWithError(history, err) }
	stage := func(name string) error { return traceStage(history, name) }
	if err := stage("connect"); err != nil {
		return fail(err)
	}
	if err := stage("login"); err != nil {
		return fail(err)
	}
	client, workingPassword, err := loginWithFallback(host, port, device.Username, decryptedCurrentPassword)
	if err != nil {
		return fail(err)
	}
	defer client.Close()
	// Record the credential actually accepted by the device for traceability/rollback.
	history.BeforePassword, err = encryptPasswordValue(workingPassword)
	if err != nil {
		return fail(err)
	}
	if err := s.historyRepo.Update(history); err != nil {
		return fail(err)
	}
	if err := stage("read_before"); err != nil {
		return fail(err)
	}
	history.BeforeShadowHash, err = client.GetShadowHash("root")
	if err != nil {
		return fail(err)
	}
	history.Status = "unknown"
	if err := stage("change_password"); err != nil {
		return fail(err)
	}
	newShadowHash, err := client.ChangePasswd(req.NewPassword)
	var stateErr *ftp.PasswordChangedStateError
	confirmedWithoutState := errors.As(err, &stateErr)
	if err != nil && !confirmedWithoutState {
		var policy *ftp.PasswordRuleError
		if errors.As(err, &policy) {
			history.Status = historyStatusFail
		}
		return fail(err)
	}
	history.Status = "changed_incomplete"
	history.AfterShadowHash = newShadowHash
	// Save the known working candidate before optional persistence/reboot. Failure history
	// still retains the attempted candidate if the device row cannot be saved.
	if err := stage("save_device"); err != nil {
		return fail(err)
	}
	now := time.Now()
	device.PasswordEnc = history.AfterPassword
	device.ShadowHash = newShadowHash
	device.PasswordVersion++
	device.LastPwdChangeAt = &now
	if err := s.deviceRepo.Update(device); err != nil {
		return fail(fmt.Errorf("设备已改密，后台保存失败，请使用历史尝试值核对: %w", err))
	}
	if confirmedWithoutState {
		return fail(stateErr)
	}
	if err := stage("persist"); err != nil {
		return fail(err)
	}
	// Do not attempt a second unverified password mutation as compensation.
	if err := client.PersistRootShadow(newShadowHash); err != nil {
		return fail(fmt.Errorf("设备已改密，持久化未确认；后台已保存新值，未自动回退: %w", err))
	}
	if err := stage("verify_login"); err != nil {
		return fail(err)
	}
	if err := verifyPassword(host, port, device.Username, req.NewPassword, false); err != nil {
		history.Status = "unknown"
		return fail(err)
	}
	if req.Reboot {
		if err := stage("reboot"); err != nil {
			return fail(err)
		}
		slog.Info("即将向设备发送reboot命令，设备可能短暂离线，随后验证新密码登录", "job_id", jobID, "device_id", deviceID, "history_id", history.ID)
		if err := client.Reboot(); err != nil {
			return fail(fmt.Errorf("改密与持久化已完成，重启发送失败: %w", err))
		}
		if err := stage("verify_after_reboot"); err != nil {
			return fail(err)
		}
		if err := verifyPassword(host, port, device.Username, req.NewPassword, true); err != nil {
			history.Status = "unknown"
			return fail(err)
		}
	}
	history.Stage = "complete"
	history.Status = historyStatusOK
	finished := time.Now()
	history.FinishedAt = &finished
	if err := s.updateHistory(history); err != nil {
		history.Status = "changed_incomplete"
		return fail(err)
	}
	slog.Info("password operation complete", "job_id", jobID, "device_id", deviceID, "history_id", history.ID, "elapsed_ms", time.Since(history.CreatedAt).Milliseconds())
	return nil
}

func (s *PasswordManagerService) finishHistoryWithError(history *model.PasswordHistory, err error) error {
	return operationError(history, err)
}

func (s *PasswordManagerService) updateHistory(history *model.PasswordHistory) error {
	return s.historyRepo.Update(history)
}

func (s *PasswordManagerService) GetJob(id uint) (*model.PasswordChangeJob, error) {
	job, err := s.jobRepo.GetByID(id)
	if err != nil {
		return nil, err
	}
	// Explicit projection: never expose credential or shadow columns in progress responses.
	err = database.DB.Model(&model.PasswordHistory{}).Select("device_id, ip, stage, status, error_message").Where("job_id = ?", id).Order("id").Scan(&job.DeviceProgress).Error
	job.GroupSize = batchGroupSize
	return job, err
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

	release, err := reserveDevices([]uint{target.DeviceID})
	if err != nil {
		return nil, err
	}
	defer release()
	device, err := s.deviceRepo.GetByID(target.DeviceID)
	if err != nil {
		return nil, err
	}
	if device.Username != "root" {
		return nil, errors.New("仅支持 root 账号回退")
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
	if err := traceStage(rollbackHistory, "rollback_connect"); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	client, err := ftp.NewTelnetClient(host, port)
	if err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	defer client.Close()

	if err := traceStage(rollbackHistory, "rollback_login"); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	if err := client.Login(device.Username, currentPassword); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}

	rollbackHistory.BeforeShadowHash, err = client.GetShadowHash("root")
	if err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	targetBeforePassword, err := decryptPasswordValue(target.BeforePassword)
	if err != nil {
		return nil, err
	}
	rollbackHistory.Status = "unknown"
	if err := traceStage(rollbackHistory, "rollback_change"); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	rollbackHistory.Status = "unknown"
	newHash, err := client.ChangePasswd(targetBeforePassword)
	if err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}

	rollbackHistory.Status = "changed_incomplete"
	rollbackHistory.AfterShadowHash = newHash
	if err := traceStage(rollbackHistory, "rollback_save_device"); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	now := time.Now()
	device.ShadowHash = newHash
	device.PasswordVersion++
	device.LastPwdChangeAt = &now
	device.PasswordEnc = rollbackHistory.AfterPassword
	if err := s.deviceRepo.Update(device); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	if err := traceStage(rollbackHistory, "rollback_persist"); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	// Persist the hash actually generated for the restored password, not a stale cached hash.
	if err := client.PersistRootShadow(newHash); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	if err := traceStage(rollbackHistory, "rollback_verify_login"); err != nil {
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	if err := verifyPassword(host, port, device.Username, targetBeforePassword, false); err != nil {
		rollbackHistory.Status = "unknown"
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	rollbackHistory.Stage = "complete"

	rollbackHistory.Status = historyStatusOK
	finished := time.Now()
	rollbackHistory.FinishedAt = &finished
	if err := s.historyRepo.Update(rollbackHistory); err != nil {
		rollbackHistory.Status = "changed_incomplete"
		return nil, s.finishRollbackHistoryWithError(rollbackHistory, err)
	}
	slog.Info("password rollback complete", "device_id", device.ID, "history_id", rollbackHistory.ID, "elapsed_ms", time.Since(rollbackHistory.CreatedAt).Milliseconds())
	if err := decryptHistoryItem(rollbackHistory); err != nil {
		return nil, err
	}
	return rollbackHistory, nil
}

func (s *PasswordManagerService) finishRollbackHistoryWithError(history *model.PasswordHistory, err error) error {
	return operationError(history, err)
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
