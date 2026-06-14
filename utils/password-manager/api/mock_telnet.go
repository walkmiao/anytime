package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"password-manager/model"
	"password-manager/service"
)

var mockTelnetService = service.NewMockTelnetControlService()

type mockTelnetStartRequest struct {
	Addr         string `json:"addr"`
	AuthPassword string `json:"authPassword"`
}

func RegisterMockTelnetRouter(r *gin.Engine) {
	group := r.Group("/api/mock-telnet")
	group.GET("/status", GetMockTelnetStatus)
	group.POST("/start", StartMockTelnet)
	group.POST("/stop", StopMockTelnet)
	group.POST("/bootstrap", BootstrapMockTelnet)
}

func GetMockTelnetStatus(c *gin.Context) {
	c.JSON(http.StatusOK, mockTelnetService.Status())
}

func StartMockTelnet(c *gin.Context) {
	var req mockTelnetStartRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}
	if err := service.ValidateMockBootstrapPassword(req.AuthPassword); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}

	status, err := mockTelnetService.Start(req.Addr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"msg":    "mock telnet started",
		"status": status,
	})
}

func StopMockTelnet(c *gin.Context) {
	status, err := mockTelnetService.Stop()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"msg":    "mock telnet stopped",
		"status": status,
	})
}

func BootstrapMockTelnet(c *gin.Context) {
	var req mockTelnetStartRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}
	if err := service.ValidateMockBootstrapPassword(req.AuthPassword); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}

	status, err := mockTelnetService.Start(req.Addr)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": err.Error()})
		return
	}

	createdOrUpdated, err := bootstrapMockDevice(status.TelnetPort)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"msg":    "mock telnet bootstrapped",
		"status": status,
		"device": createdOrUpdated,
	})
}

func bootstrapMockDevice(port string) (*model.Device, error) {
	device := &model.Device{
		Name:        "mock-kc521b",
		IP:          "127.0.0.1",
		Port:        port,
		Branch:      "测试分行",
		Username:    "root",
		PasswordEnc: "root",
		Remark:      "联调测试设备",
	}

	existing, found, err := deviceService.GetByIP(device.IP)
	if err != nil {
		if !found {
			return nil, err
		}
	}
	if found {
		existing.Name = device.Name
		existing.Port = device.Port
		existing.Branch = device.Branch
		existing.Username = device.Username
		existing.PasswordEnc = device.PasswordEnc
		existing.Remark = device.Remark
		existing.Status = device.Status
		if err := deviceService.Update(existing.ID, existing); err != nil {
			return nil, err
		}
		existing.PasswordEnc = ""
		return existing, nil
	}
	if err := deviceService.Create(device); err != nil {
		return nil, err
	}
	device.PasswordEnc = ""
	return device, nil
}
