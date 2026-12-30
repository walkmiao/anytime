package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"password-manager/model"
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
	groupHistory.POST("/:id/password", RevealHistoryPassword)
	groupHistory.POST("/:id/rollback", RollbackPasswordHistory)
}

func BatchChangePasswords(c *gin.Context) {
	var req service.PasswordBatchChangeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}
	if !customPasswordEnabled(c) {
		if req.NewPassword != "" || (req.PasswordMode != "" && req.PasswordMode != "builtin") {
			c.JSON(http.StatusBadRequest, gin.H{"msg": "自定义改密未启用，请使用 kc521b web --password 启动"})
			return
		}
		req.PasswordMode = "builtin"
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

	for i := range items {
		hideHistorySecrets(c, &items[i])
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
	hideHistorySecrets(c, history)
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

	hideHistorySecrets(c, history)
	c.JSON(http.StatusOK, gin.H{
		"msg":     "rollback success",
		"history": history,
	})
}

// Options are request-scoped, so independently configured servers cannot interfere.
func PasswordOptions(allow bool) gin.HandlerFunc {
	return func(c *gin.Context) { c.Set("allowCustomPassword", allow); c.Next() }
}
func customPasswordEnabled(c *gin.Context) bool { return c.GetBool("allowCustomPassword") }

// Secrets are returned only after server-side validation, never in list payloads.
func RevealHistoryPassword(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req struct {
		AuthPassword string `json:"authPassword"`
		Field        string `json:"field"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": "请求格式错误"})
		return
	}
	if !customPasswordEnabled(c) {
		c.JSON(http.StatusForbidden, gin.H{"msg": "密码查看未启用，请使用 --password 启动"})
		return
	}
	if err := service.ValidateAuthPassword(req.AuthPassword); err != nil {
		c.JSON(http.StatusForbidden, gin.H{"msg": "鉴定密码错误"})
		return
	}
	if req.Field != "before" && req.Field != "after" {
		c.JSON(http.StatusBadRequest, gin.H{"msg": "无效密码字段"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": "无效历史编号"})
		return
	}
	h, err := passwordManagerService.GetHistory(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"msg": "历史不存在或无法读取"})
		return
	}
	password := h.BeforePassword
	if req.Field == "after" {
		password = h.AfterPassword
	}
	if password == service.BuiltinPassword {
		c.JSON(http.StatusForbidden, gin.H{"msg": "内置密码不回显"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"password": password})
}

func hideHistorySecrets(c *gin.Context, h *model.PasswordHistory) {
	h.BeforePassword = ""
	h.AfterPassword = ""
	h.BeforeShadowHash = ""
	h.AfterShadowHash = ""
}
