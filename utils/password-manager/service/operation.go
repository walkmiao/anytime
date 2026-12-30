package service

import (
	"errors"
	"fmt"
	"gorm.io/gorm"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"anytime/utils/ftp"
	"password-manager/database"
	"password-manager/model"
)

// Shared by all service instances and rollback requests in this process.
var deviceOperations = struct {
	sync.Mutex
	busy map[uint]bool
}{busy: make(map[uint]bool)}

func reserveDevices(ids []uint) (func(), error) {
	deviceOperations.Lock()
	defer deviceOperations.Unlock()
	for _, id := range ids {
		if deviceOperations.busy[id] {
			return nil, fmt.Errorf("设备 %d 正在改密或回退，请等待现有操作结束", id)
		}
	}
	for _, id := range ids {
		deviceOperations.busy[id] = true
	}
	return func() {
		deviceOperations.Lock()
		defer deviceOperations.Unlock()
		for _, id := range ids {
			delete(deviceOperations.busy, id)
		}
	}, nil
}

func InitOperationLog() (func(), error) {
	path := os.Getenv("PASSWORD_MANAGER_LOG_FILE")
	if path == "" {
		path = "./data/password-manager.log"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(io.MultiWriter(os.Stderr, f), nil)))
	return func() { slog.SetDefault(previous); _ = f.Close() }, nil
}

func traceStage(h *model.PasswordHistory, stage string) error {
	h.Stage = stage
	if err := database.DB.Model(h).Updates(map[string]interface{}{"stage": stage, "before_shadow_hash": h.BeforeShadowHash, "after_shadow_hash": h.AfterShadowHash, "status": h.Status}).Error; err != nil {
		return fmt.Errorf("保存阶段 %s 失败: %w", stage, err)
	}
	slog.Info("password operation", "job_id", h.JobID, "device_id", h.DeviceID, "history_id", h.ID, "stage", stage, "action", h.Action)
	return nil
}

func operationError(h *model.PasswordHistory, err error) error {
	if h.Status != "unknown" && h.Status != "changed_incomplete" {
		h.Status = historyStatusFail
	}
	now := time.Now()
	h.FinishedAt = &now
	h.ErrorMessage = fmt.Sprintf("阶段=%s: %v", h.Stage, err)
	slog.Error("password operation failed", "job_id", h.JobID, "device_id", h.DeviceID, "history_id", h.ID, "stage", h.Stage, "status", h.Status, "elapsed_ms", time.Since(h.CreatedAt).Milliseconds(), "error", h.ErrorMessage)
	if e := database.DB.Save(h).Error; e != nil {
		slog.Error("save operation failure failed", "history_id", h.ID, "error", e)
		return errors.Join(err, fmt.Errorf("保存失败历史失败: %w", e))
	}
	return err
}

// Interrupted network mutations are never automatically retried on startup.
func RecoverInterruptedOperations() error {
	now := time.Now()
	return database.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.PasswordHistory{}).Where("status IN ? AND finished_at IS NULL", []string{"running", "unknown", "changed_incomplete"}).Updates(map[string]interface{}{"status": "unknown", "finished_at": now, "error_message": "服务中断，设备状态未知；请人工核对，不要直接重试"}).Error; err != nil {
			return err
		}
		return tx.Model(&model.PasswordChangeJob{}).Where("status IN ?", []string{"queued", "running"}).Updates(map[string]interface{}{"status": "interrupted", "finished_at": now, "error_message": "服务重启中断任务，未自动重试；请核对逐设备历史"}).Error
	})
}

func verifyPassword(host, port, username, password string, reboot bool) error {
	attempts := 1
	if reboot {
		attempts = 12
		time.Sleep(3 * time.Second)
	}
	var last error
	for i := 0; i < attempts; i++ {
		c, err := ftp.NewTelnetClient(host, port)
		if err == nil {
			err = c.Login(username, password)
			c.Close()
		}
		if err == nil {
			return nil
		}
		last = err
		if reboot && i+1 < attempts {
			time.Sleep(5 * time.Second)
		}
	}
	return fmt.Errorf("新密码登录验证失败: %w", last)
}
