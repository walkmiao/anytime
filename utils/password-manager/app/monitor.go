package passwordmanager

import (
	"log"
	"net"
	"time"

	"password-manager/model"
	"password-manager/service"
)

func startDeviceOnlineMonitor() {
	go func() {
		checkDeviceOnlineOnce()

		ticker := time.NewTicker(60 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			checkDeviceOnlineOnce()
		}
	}()
}

func checkDeviceOnlineOnce() {
	devices, err := service.NewDeviceService().ListEnabledAll()
	if err != nil {
		log.Printf("check device online list failed: %v", err)
		return
	}

	now := time.Now()
	svc := service.NewDeviceService()
	for _, device := range devices {
		online := probeTelnet(device)
		if err := svc.UpdateOnlineState(device.ID, online, now); err != nil {
			log.Printf("update online state failed: device_id=%d err=%v", device.ID, err)
		}
	}
}

func probeTelnet(device model.Device) bool {
	host, port := service.ResolveDeviceTarget(device.IP, device.Port)
	addr := net.JoinHostPort(host, port)
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
