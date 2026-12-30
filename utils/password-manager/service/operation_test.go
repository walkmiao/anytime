package service

import (
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"anytime/utils/ftp"
	"gorm.io/gorm"
	"password-manager/database"
	"password-manager/model"
)

func TestDeviceReservation(t *testing.T) {
	release, err := reserveDevices([]uint{9091, 9092})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, err := reserveDevices([]uint{9092, 9093}); err == nil {
		t.Fatal("overlapping reservation accepted")
	}
	free, err := reserveDevices([]uint{9093})
	if err != nil {
		t.Fatal("failed reservation leaked unrelated lock")
	}
	free()
}

func TestOperationFaults(t *testing.T) {
	for _, fault := range []string{"builtin", "persist", "disconnect", "database"} {
		t.Run(fault, func(t *testing.T) {
			srv, err := ftp.StartMockTelnetServer("127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer srv.Close()
			if fault == "persist" {
				srv.SetFaults(23, false)
			}
			if fault == "disconnect" {
				srv.SetFaults(0, true)
			}
			_, port, _ := net.SplitHostPort(srv.Addr())
			t.Setenv("TELNET_PORT", port)
			t.Setenv("PASSWORD_MANAGER_SYNC_BATCH_JOB", "1")
			t.Setenv("PASSWORD_MANAGER_KEY_FILE", filepath.Join(t.TempDir(), "key"))
			db := mustInitTestDB(t)
			old := database.DB
			database.DB = db
			defer func() { database.DB = old }()
			device := model.Device{Name: "fault fixture", IP: "127.0.0.1", Port: port, Username: "root", PasswordEnc: "root", Status: 1}
			if err := db.Create(&device).Error; err != nil {
				t.Fatal(err)
			}
			if fault == "database" {
				name := "test_device_update_failure"
				if err := db.Callback().Update().Before("gorm:update").Register(name, func(tx *gorm.DB) {
					if tx.Statement.Table == "devices" {
						tx.AddError(errors.New("injected device write failure"))
					}
				}); err != nil {
					t.Fatal(err)
				}
				defer db.Callback().Update().Remove(name)
			}
			svc := NewPasswordManagerService()
			job, err := svc.CreateBatchChangeJob(PasswordBatchChangeRequest{DeviceIDs: []uint{device.ID, device.ID}, PasswordMode: "builtin", Operator: "fixture", AuthPassword: ExpectedAuthPassword(time.Now())})
			if err != nil {
				t.Fatal(err)
			}
			stored, err := svc.GetJob(job.ID)
			if err != nil {
				t.Fatal(err)
			}
			var h model.PasswordHistory
			if err := db.Where("job_id = ?", job.ID).First(&h).Error; err != nil {
				t.Fatal(err)
			}
			if len(stored.DeviceProgress) != 1 || stored.GroupSize != 5 || stored.DeviceProgress[0].DeviceID != device.ID {
				t.Fatal("missing projected device progress")
			}
			candidate, err := decryptPasswordValue(h.AfterPassword)
			if err != nil || candidate != BuiltinPassword {
				t.Fatal("builtin candidate not preserved")
			}
			var d model.Device
			db.First(&d, device.ID)
			actual, _ := decryptPasswordValue(d.PasswordEnc)
			if fault == "builtin" {
				if stored.Status != "success" || actual != BuiltinPassword || stored.TotalCount != 1 {
					t.Fatalf("unexpected success: %s", stored.Status)
				}
				return
			}
			if stored.Status != "needs_attention" || stored.UnknownCount != 1 {
				t.Fatalf("uncertain mutation not marked: %s", stored.Status)
			}
			if fault == "persist" && (actual != BuiltinPassword || h.Stage != "persist" || !strings.Contains(h.ErrorMessage, "23")) {
				t.Fatal("persistence failure lost changed password or detail")
			}
			if fault == "disconnect" && (h.Status != "changed_incomplete" || actual != BuiltinPassword) {
				t.Fatal("independent shadow confirmation lost changed state")
			}
			if fault == "database" && (actual != "root" || !strings.Contains(h.ErrorMessage, "injected device write failure")) {
				t.Fatal("database failure not preserved")
			}
		})
	}
}

func TestRecoverInterruptedOperations(t *testing.T) {
	db := mustInitTestDB(t)
	old := database.DB
	database.DB = db
	defer func() { database.DB = old }()
	for _, status := range []string{"running", "unknown", "changed_incomplete"} {
		if err := db.Create(&model.PasswordHistory{Status: status}).Error; err != nil {
			t.Fatal(err)
		}
	}
	job := model.PasswordChangeJob{Status: "running"}
	db.Create(&job)
	if err := RecoverInterruptedOperations(); err != nil {
		t.Fatal(err)
	}
	var count int64
	db.Model(&model.PasswordHistory{}).Where("status = ? AND finished_at IS NOT NULL", "unknown").Count(&count)
	if count != 3 {
		t.Fatalf("recovered %d of 3", count)
	}
	db.First(&job, job.ID)
	if job.Status != "interrupted" {
		t.Fatal("job not interrupted")
	}
}

func TestOperationLogFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "operation.jsonl")
	t.Setenv("PASSWORD_MANAGER_LOG_FILE", path)
	closeLog, err := InitOperationLog()
	if err != nil {
		t.Fatal(err)
	}
	slog.Info("stage fixture", "job_id", 91, "device_id", 92, "history_id", 93, "stage", "persist")
	closeLog()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), `"stage":"persist"`) {
		t.Fatal("structured stage missing")
	}
}

func TestHistoryWriteFailurePreservesOriginalError(t *testing.T) {
	db := mustInitTestDB(t)
	old := database.DB
	database.DB = db
	defer func() { database.DB = old }()
	h := model.PasswordHistory{Status: "running", Stage: "connect"}
	if err := db.Create(&h).Error; err != nil {
		t.Fatal(err)
	}
	name := "test_history_write_failure"
	db.Callback().Update().Before("gorm:update").Register(name, func(tx *gorm.DB) { tx.AddError(errors.New("injected history failure")) })
	defer db.Callback().Update().Remove(name)
	original := errors.New("original connection failure")
	err := operationError(&h, original)
	if !errors.Is(err, original) || !strings.Contains(err.Error(), "injected history failure") {
		t.Fatal("original cause or history write failure lost")
	}
}
