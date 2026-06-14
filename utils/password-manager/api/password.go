package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"password-manager/service"
)

var passwordManagerService = service.NewPasswordManagerService()

func RegisterPasswordRouter(r *gin.Engine) {
	group := r.Group("/api/password-jobs")

	group.POST("/batch-change", BatchChangePasswords)
	group.GET("", ListPasswordJobs)
	group.GET("/:id", GetPasswordJob)

	groupHistory := r.Group("/api/password-history")
	groupHistory.GET("", ListPasswordHistory)
	groupHistory.GET("/:id", GetPasswordHistory)
	groupHistory.POST("/:id/rollback", RollbackPasswordHistory)
}

func BatchChangePasswords(c *gin.Context) {
	var req service.PasswordBatchChangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}
	req.ActionIP = RequestSourceIP(c)

	job, err := passwordManagerService.CreateBatchChangeJob(req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}

	c.JSON(http.StatusAccepted, gin.H{
		"msg": "batch job created",
		"job": job,
	})
}

func ListPasswordJobs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))

	items, total, err := passwordManagerService.ListJobs(page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total": total,
		"list":  items,
	})
}

func GetPasswordJob(c *gin.Context) {
	id64, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	job, err := passwordManagerService.GetJob(uint(id64))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, job)
}

func ListPasswordHistory(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("pageSize", "20"))
	deviceID64, _ := strconv.ParseUint(c.DefaultQuery("deviceId", "0"), 10, 64)

	items, total, err := passwordManagerService.ListHistory(uint(deviceID64), page, pageSize)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"total": total,
		"list":  items,
	})
}

func GetPasswordHistory(c *gin.Context) {
	id64, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	history, err := passwordManagerService.GetHistory(uint(id64))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"msg": err.Error()})
		return
	}
	c.JSON(http.StatusOK, history)
}

func RollbackPasswordHistory(c *gin.Context) {
	id64, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var req service.PasswordRollbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}
	req.ActionIP = RequestSourceIP(c)

	history, err := passwordManagerService.RollbackHistory(uint(id64), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"msg":     "rollback success",
		"history": history,
	})
}
