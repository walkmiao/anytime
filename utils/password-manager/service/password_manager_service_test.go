package service

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"anytime/utils/ftp"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"password-manager/database"
	"password-manager/model"
)

func TestPasswordManagerService_WithMockTelnetServer(t *testing.T) {
	srv, err := ftp.StartMockTelnetServer("127.0.0.1:0")
	if err != nil {
		t.Fatalf("start mock telnet server: %v", err)
	}
	defer srv.Close()

	_, port, err := netSplitHostPort(srv.Addr())
	if err != nil {
		t.Fatalf("split mock telnet addr: %v", err)
	}
	t.Setenv("TELNET_PORT", port)
	t.Setenv("PASSWORD_MANAGER_KEY_FILE", filepath.Join(t.TempDir(), "password.key"))
	t.Setenv("PASSWORD_MANAGER_SYNC_BATCH_JOB", "1")

	db := mustInitTestDB(t)
	oldDB := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
	})

	svc := NewPasswordManagerService()
	deviceSvc := NewDeviceService()
	device := &model.Device{
		Name:        "mock-device",
		IP:          "127.0.0.1",
		Port:        port,
		Branch:      "测试分行",
		Username:    "root",
		PasswordEnc: "root",
		Remark:      "integration test",
	}
	if err := db.Create(device).Error; err != nil {
		t.Fatalf("create device: %v", err)
	}

	authPassword := ExpectedAuthPassword(time.Now())

	job, err := svc.CreateBatchChangeJob(PasswordBatchChangeRequest{
		DeviceIDs:    []uint{device.ID},
		NewPassword:  "new-pass-123",
		Operator:     "tester",
		Remark:       "batch change for integration",
		AuthPassword: authPassword,
	})
	if err != nil {
		t.Fatalf("create batch job: %v", err)
	}

	waitForJobDone(t, svc, job.ID)

	var updated model.Device
	if err := db.First(&updated, device.ID).Error; err != nil {
		t.Fatalf("load updated device: %v", err)
	}
	if updated.PasswordEnc == "new-pass-123" {
		t.Fatalf("device password was stored in plaintext")
	}
	if !isEncryptedPassword(updated.PasswordEnc) {
		t.Fatalf("device password was not encrypted: %q", updated.PasswordEnc)
	}

	decryptedDevice, err := deviceSvc.repo.GetByID(device.ID)
	if err != nil {
		t.Fatalf("reload device via repo: %v", err)
	}
	if decryptedDevice.PasswordEnc != updated.PasswordEnc {
		t.Fatalf("repo should still expose encrypted password")
	}

	deviceView, found, err := deviceSvc.GetByIP("127.0.0.1")
	if err != nil {
		t.Fatalf("get device via service: %v", err)
	}
	if !found || deviceView == nil {
		t.Fatalf("device not found via service")
	}
	if deviceView.PasswordEnc != "new-pass-123" {
		t.Fatalf("unexpected decrypted device password: %q", deviceView.PasswordEnc)
	}
	if updated.ShadowHash == "" {
		t.Fatalf("shadow hash was not persisted")
	}

	historyItems, _, err := svc.ListHistory(device.ID, 1, 10)
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	var changeHistory *model.PasswordHistory
	for i := range historyItems {
		if historyItems[i].Action == actionBatchChange && historyItems[i].Status == historyStatusOK {
			changeHistory = &historyItems[i]
			break
		}
	}
	if changeHistory == nil {
		t.Fatalf("batch change history not found")
	}

	rollbackHistory, err := svc.RollbackHistory(changeHistory.ID, PasswordRollbackRequest{
		Operator:     "tester",
		Remark:       "rollback for integration",
		AuthPassword: ExpectedAuthPassword(time.Now()),
	})
	if err != nil {
		t.Fatalf("rollback history: %v", err)
	}
	if rollbackHistory.Status != historyStatusOK {
		t.Fatalf("unexpected rollback status: %s", rollbackHistory.Status)
	}

	if err := db.First(&updated, device.ID).Error; err != nil {
		t.Fatalf("reload device after rollback: %v", err)
	}
	if updated.PasswordEnc == "root" {
		t.Fatalf("rollback password was stored in plaintext")
	}
	if !isEncryptedPassword(updated.PasswordEnc) {
		t.Fatalf("rollback password was not encrypted: %q", updated.PasswordEnc)
	}
	if decryptedDevice, err := deviceSvc.Get(device.ID); err != nil {
		t.Fatalf("get device after rollback: %v", err)
	} else if decryptedDevice.PasswordEnc != "root" {
		t.Fatalf("unexpected device password after rollback: %q", decryptedDevice.PasswordEnc)
	}
	if updated.ShadowHash != "mock-shadow-root-v3" {
		t.Fatalf("unexpected shadow hash after rollback: %q", updated.ShadowHash)
	}
}

func TestPasswordManagerService_SkipsDisabledDevicesInBatchChange(t *testing.T) {
	srv, err := ftp.StartMockTelnetServer("127.0.0.1:0")
	if err != nil {
		t.Fatalf("start mock telnet server: %v", err)
	}
	defer srv.Close()

	_, port, err := netSplitHostPort(srv.Addr())
	if err != nil {
		t.Fatalf("split mock telnet addr: %v", err)
	}
	t.Setenv("TELNET_PORT", port)
	t.Setenv("PASSWORD_MANAGER_KEY_FILE", filepath.Join(t.TempDir(), "password.key"))
	t.Setenv("PASSWORD_MANAGER_SYNC_BATCH_JOB", "1")

	db := mustInitTestDB(t)
	oldDB := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
	})

	svc := NewPasswordManagerService()
	deviceSvc := NewDeviceService()
	enabled := &model.Device{
		Name:        "enabled-device",
		IP:          "127.0.0.1",
		Port:        port,
		Branch:      "测试分行",
		Username:    "root",
		PasswordEnc: "root",
		Status:      1,
	}
	disabled := &model.Device{
		Name:        "disabled-device",
		IP:          "127.0.0.2",
		Port:        port,
		Branch:      "测试分行",
		Username:    "root",
		PasswordEnc: "root",
		Status:      0,
	}
	if err := deviceSvc.Create(enabled); err != nil {
		t.Fatalf("create enabled device: %v", err)
	}
	if err := deviceSvc.Create(disabled); err != nil {
		t.Fatalf("create disabled device: %v", err)
	}
	if err := deviceSvc.Update(disabled.ID, &model.Device{
		Name:        disabled.Name,
		IP:          disabled.IP,
		Port:        disabled.Port,
		Branch:      disabled.Branch,
		Username:    disabled.Username,
		PasswordEnc: disabled.PasswordEnc,
		Status:      0,
	}); err != nil {
		t.Fatalf("disable device: %v", err)
	}

	authPassword := ExpectedAuthPassword(time.Now())
	job, err := svc.CreateBatchChangeJob(PasswordBatchChangeRequest{
		DeviceIDs:    []uint{enabled.ID, disabled.ID},
		NewPassword:  "new-pass-456",
		Operator:     "tester",
		Remark:       "batch change with disabled device",
		AuthPassword: authPassword,
	})
	if err != nil {
		t.Fatalf("create batch job: %v", err)
	}
	if job.TotalCount != 1 {
		t.Fatalf("expected only enabled device to be counted, got %d", job.TotalCount)
	}

	waitForJobDone(t, svc, job.ID)

	var enabledUpdated model.Device
	if err := db.First(&enabledUpdated, enabled.ID).Error; err != nil {
		t.Fatalf("load enabled device: %v", err)
	}
	if enabledUpdated.PasswordEnc == "root" {
		t.Fatalf("enabled device password did not change")
	}

	disabledView, err := deviceSvc.Get(disabled.ID)
	if err != nil {
		t.Fatalf("load disabled device via service: %v", err)
	}
	if disabledView.PasswordEnc != "root" {
		t.Fatalf("disabled device password should remain unchanged, got %q", disabledView.PasswordEnc)
	}
}

func TestDeviceService_CreateDefaultsToEnabled(t *testing.T) {
	t.Setenv("PASSWORD_MANAGER_KEY_FILE", filepath.Join(t.TempDir(), "password.key"))

	db := mustInitTestDB(t)
	oldDB := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
	})

	deviceSvc := NewDeviceService()
	device := &model.Device{
		Name:        "default-enabled-device",
		IP:          "127.0.0.3",
		Branch:      "测试分行",
		Username:    "root",
		PasswordEnc: "root",
	}
	if err := deviceSvc.Create(device); err != nil {
		t.Fatalf("create device: %v", err)
	}

	var saved model.Device
	if err := db.First(&saved, device.ID).Error; err != nil {
		t.Fatalf("load device: %v", err)
	}
	if saved.Status != 1 {
		t.Fatalf("expected default status 1, got %d", saved.Status)
	}
}

func mustInitTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "password.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	if err := db.AutoMigrate(&model.Device{}, &model.PasswordChangeJob{}, &model.PasswordHistory{}); err != nil {
		t.Fatalf("auto migrate: %v", err)
	}
	return db
}

func waitForJobDone(t *testing.T, svc *PasswordManagerService, jobID uint) {
	t.Helper()

	deadline := time.Now().Add(8 * time.Second)
	for {
		job, err := svc.GetJob(jobID)
		if err != nil {
			t.Fatalf("get job: %v", err)
		}
		switch job.Status {
		case jobStatusSuccess, jobStatusFailed, jobStatusPartial:
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %d did not finish in time, last status=%s", jobID, job.Status)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func netSplitHostPort(addr string) (string, string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", "", err
	}
	return host, port, nil
}

func TestPasswordManagerService_PolicyFailureStopsBatchAndReturnsError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan struct{}, 2)
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			accepted <- struct{}{}
			go func() {
				defer c.Close()
				c.SetDeadline(time.Now().Add(5 * time.Second))
				r := bufio.NewReader(c)
				fmt.Fprint(c, "login:")
				r.ReadString('\n')
				fmt.Fprint(c, "Password:")
				r.ReadString('\n')
				fmt.Fprint(c, "# ")
				probe, _ := r.ReadString('\n')
				fmt.Fprint(c, "\r\n"+strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(probe, "echo ")), "'", "")+"\r\n# ")
				for i := 0; i < 2; i++ {
					query, _ := r.ReadString('\n')
					parts := strings.Split(query, "; echo ")
					if len(parts) != 2 {
						return
					}
					end := strings.Trim(strings.TrimSpace(parts[1]), "'")
					fmt.Fprintf(c, "root:fixture-known-shadow:1:2:3:\r\n%s\r\n# ", end)
				}
				r.ReadString('\n')
				fmt.Fprint(c, "Enter the new password (minimum of 5, maximum of 8 characters), please use a combination of upper and lower case letters and numbers.")
				r.ReadString('\n')
				fmt.Fprint(c, "BAD PASSWORD: device rejected password\r\n")
			}()
		}
	}()
	t.Setenv("PASSWORD_MANAGER_SYNC_BATCH_JOB", "1")
	t.Setenv("PASSWORD_MANAGER_KEY_FILE", filepath.Join(t.TempDir(), "password.key"))
	db := mustInitTestDB(t)
	old := database.DB
	database.DB = db
	t.Cleanup(func() { database.DB = old })
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	var ids []uint
	for _, name := range []string{"policy-first", "must-not-connect"} {
		d := &model.Device{Name: name, IP: "127.0.0.1", Port: port, Username: "root", PasswordEnc: "root", ShadowHash: "fixture-known-shadow", Status: 1}
		if name == "must-not-connect" {
			d.IP = "localhost"
		}
		if err := db.Create(d).Error; err != nil {
			t.Fatal(err)
		}
		ids = append(ids, d.ID)
	}
	svc := NewPasswordManagerService()
	job, err := svc.CreateBatchChangeJob(PasswordBatchChangeRequest{DeviceIDs: ids, NewPassword: "fixture-too-long", AuthPassword: ExpectedAuthPassword(time.Now())})
	if err != nil {
		t.Fatal(err)
	}
	current, err := svc.GetJob(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Status != jobStatusFailed || current.FailedCount != 2 || !strings.Contains(current.ErrorMessage, "5–8") || !strings.Contains(current.ErrorMessage, "重新输入") {
		t.Fatal("policy failure not reflected in job")
	}
	if len(accepted) != 2 {
		t.Fatal("started group did not finish")
	}
	var h model.PasswordHistory
	if err := db.Where("job_id = ?", job.ID).First(&h).Error; err != nil {
		t.Fatal(err)
	}
	if h.Status != historyStatusFail || !isEncryptedPassword(h.AfterPassword) {
		t.Fatal("attempted password not protected in failed history")
	}
	sentinel := errors.New("fixture failure")
	if err := svc.finishHistoryWithError(&h, sentinel); !errors.Is(err, sentinel) {
		t.Fatal("history success swallowed operation error")
	}
}
