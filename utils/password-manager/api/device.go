package api

import (
	"bytes"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"

	"password-manager/model"
	"password-manager/service"
)

var deviceService = service.NewDeviceService()

func RegisterDeviceRouter(r *gin.Engine) {

	group := r.Group("/api/devices")

	group.POST("", CreateDevice)

	group.GET("", ListDevice)

	group.GET("/:id/password", GetDevicePassword)
	group.POST("/:id/password", GetDevicePassword)
	group.GET("/:id", GetDevice)

	group.PUT("/:id", UpdateDevice)

	group.DELETE("/:id", DeleteDevice)
	group.POST("/import", ImportDevicesExcel)
	group.GET("/import-template", DownloadImportTemplate)
	group.GET("/export", ExportDevicesExcel)
}

func RegisterWebRouter(r *gin.Engine) {
	r.GET("/", func(c *gin.Context) {
		c.HTML(http.StatusOK, "index.html", gin.H{"AllowCustomPassword": customPasswordEnabled(c)})
	})
}

func CreateDevice(c *gin.Context) {

	var req model.Device

	if err := c.ShouldBindJSON(&req); err != nil {

		c.JSON(
			http.StatusBadRequest,
			gin.H{
				"msg": err.Error(),
			},
		)
		return
	}

	err := deviceService.Create(&req)

	if err != nil {

		c.JSON(
			http.StatusInternalServerError,
			gin.H{
				"msg": err.Error(),
			},
		)
		return
	}

	c.JSON(
		http.StatusOK,
		gin.H{
			"msg": "success",
		},
	)
}

func ListDevice(c *gin.Context) {

	page, _ := strconv.Atoi(
		c.DefaultQuery("page", "1"),
	)

	pageSize, _ := strconv.Atoi(
		c.DefaultQuery("pageSize", "20"),
	)

	filter := service.DeviceListFilter{
		Keyword:  c.DefaultQuery("keyword", ""),
		Branch:   c.DefaultQuery("branch", ""),
		IP:       c.DefaultQuery("ip", ""),
		Username: c.DefaultQuery("username", ""),
	}

	list, total, err :=
		deviceService.List(
			page,
			pageSize,
			filter,
		)

	if err != nil {

		c.JSON(
			http.StatusInternalServerError,
			gin.H{
				"msg": err.Error(),
			},
		)
		return
	}

	for i := range list {
		list[i].PasswordEnc = ""
	}

	globalTotal, err := deviceService.CountAll()
	if err != nil {
		c.JSON(
			http.StatusInternalServerError,
			gin.H{
				"msg": err.Error(),
			},
		)
		return
	}

	onlineTotal, err := deviceService.CountOnline()
	if err != nil {
		c.JSON(
			http.StatusInternalServerError,
			gin.H{
				"msg": err.Error(),
			},
		)
		return
	}

	c.JSON(
		http.StatusOK,
		gin.H{
			"total":             total,
			"globalTotal":       globalTotal,
			"onlineTotal":       onlineTotal,
			"globalOnlineTotal": onlineTotal,
			"list":              list,
		},
	)
}

func GetDevice(c *gin.Context) {

	id64, _ := strconv.ParseUint(
		c.Param("id"),
		10,
		64,
	)

	device, err :=
		deviceService.Get(
			uint(id64),
		)

	if err != nil {

		c.JSON(
			http.StatusNotFound,
			gin.H{
				"msg": err.Error(),
			},
		)
		return
	}

	device.PasswordEnc = ""

	c.JSON(
		http.StatusOK,
		device,
	)
}

func GetDevicePassword(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	id64, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	authPassword := c.DefaultQuery("authPassword", "")
	if c.Request.Method == http.MethodPost {
		var req struct {
			AuthPassword string `json:"authPassword"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"msg": "请求格式错误"})
			return
		}
		authPassword = req.AuthPassword
	}
	if err := service.ValidateAuthPassword(authPassword); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}

	device, err := deviceService.Get(uint(id64))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"msg": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"password": device.PasswordEnc,
	})
}

func UpdateDevice(c *gin.Context) {

	id64, _ := strconv.ParseUint(
		c.Param("id"),
		10,
		64,
	)

	var req model.Device

	if err := c.ShouldBindJSON(&req); err != nil {

		c.JSON(
			http.StatusBadRequest,
			gin.H{
				"msg": err.Error(),
			},
		)
		return
	}

	err :=
		deviceService.Update(
			uint(id64),
			&req,
		)

	if err != nil {

		c.JSON(
			http.StatusInternalServerError,
			gin.H{
				"msg": err.Error(),
			},
		)
		return
	}

	c.JSON(
		http.StatusOK,
		gin.H{
			"msg": "success",
		},
	)
}

func DeleteDevice(c *gin.Context) {

	id64, _ := strconv.ParseUint(
		c.Param("id"),
		10,
		64,
	)

	err :=
		deviceService.Delete(
			uint(id64),
		)

	if err != nil {

		c.JSON(
			http.StatusInternalServerError,
			gin.H{
				"msg": err.Error(),
			},
		)
		return
	}

	c.JSON(
		http.StatusOK,
		gin.H{
			"msg": "success",
		},
	)
}

func ExportDevicesExcel(c *gin.Context) {
	if err := service.ValidateAuthPassword(c.DefaultQuery("authPassword", "")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": err.Error()})
		return
	}

	allDevices := make([]model.Device, 0)

	list, err := deviceService.ListEnabledAll()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": err.Error()})
		return
	}
	allDevices = append(allDevices, list...)

	file := excelize.NewFile()
	sheetName := file.GetSheetName(0)
	headers := []string{"名称", "IP", "端口", "所属分行", "设备位置", "用户名", "密码"}
	for idx, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 1)
		_ = file.SetCellValue(sheetName, cell, header)
	}

	for i, device := range allDevices {
		row := i + 2
		port := device.Port
		if strings.TrimSpace(port) == "" {
			port = "23"
		}
		_ = file.SetCellValue(sheetName, fmt.Sprintf("A%d", row), device.Name)
		_ = file.SetCellValue(sheetName, fmt.Sprintf("B%d", row), device.IP)
		_ = file.SetCellValue(sheetName, fmt.Sprintf("C%d", row), port)
		_ = file.SetCellValue(sheetName, fmt.Sprintf("D%d", row), device.Branch)
		_ = file.SetCellValue(sheetName, fmt.Sprintf("E%d", row), device.Location)
		_ = file.SetCellValue(sheetName, fmt.Sprintf("F%d", row), device.Username)
		value := device.PasswordEnc
		if value == service.BuiltinPassword || !customPasswordEnabled(c) {
			value = ""
		}
		_ = file.SetCellValue(sheetName, fmt.Sprintf("G%d", row), value)
	}

	var buf bytes.Buffer
	if err := file.Write(&buf); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "生成 Excel 失败: " + err.Error()})
		return
	}

	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", `attachment; filename="devices.xlsx"`)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

func DownloadImportTemplate(c *gin.Context) {
	file := excelize.NewFile()
	sheetName := file.GetSheetName(0)
	headers := []string{"名称", "IP", "端口", "所属分行", "设备位置", "用户名", "密码"}
	for idx, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 1)
		_ = file.SetCellValue(sheetName, cell, header)
	}

	sample := []string{"示例设备", "192.168.1.10", "23", "上海分行", "A座 3 楼", "root", ""}
	for idx, value := range sample {
		cell, _ := excelize.CoordinatesToCellName(idx+1, 2)
		_ = file.SetCellValue(sheetName, cell, value)
	}

	var buf bytes.Buffer
	if err := file.Write(&buf); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "生成模板失败: " + err.Error()})
		return
	}

	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", `attachment; filename="device_import_template.xlsx"`)
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}
func ImportDevicesExcel(c *gin.Context) {

	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"msg": "文件上传失败: " + err.Error()})
		return
	}

	src, err := file.Open()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "打开文件失败: " + err.Error()})
		return
	}
	defer src.Close()

	xlFile, err := excelize.OpenReader(src)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "读取 Excel 失败: " + err.Error()})
		return
	}

	sheetName := xlFile.GetSheetName(0)
	rows, err := xlFile.GetRows(sheetName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"msg": "获取行失败: " + err.Error()})
		return
	}

	var imported, created, updated, skipped int
	errors := make([]gin.H, 0)

	startRow := 0
	columnMap := detectImportColumnMap(rows)
	if columnMap != nil {
		startRow = 1
	}

	for i := startRow; i < len(rows); i++ {
		row := rows[i]
		rowNum := i + 1

		name := strings.TrimSpace(importCellValue(row, columnMap, "name", 0))
		ip := strings.TrimSpace(importCellValue(row, columnMap, "ip", 1))
		port := strings.TrimSpace(importCellValue(row, columnMap, "port", 2))
		branch := strings.TrimSpace(importCellValue(row, columnMap, "branch", 3))
		location := strings.TrimSpace(importCellValue(row, columnMap, "location", 4))
		username := strings.TrimSpace(importCellValue(row, columnMap, "username", 5))
		password := strings.TrimSpace(importCellValue(row, columnMap, "password", 6))

		if columnMap == nil {
			switch {
			case len(row) >= 7:
				location = strings.TrimSpace(row[4])
				username = strings.TrimSpace(row[5])
				password = strings.TrimSpace(row[6])
			case len(row) >= 6:
				location = ""
				username = strings.TrimSpace(row[4])
				password = strings.TrimSpace(row[5])
			}
		}

		if ip == "" {
			skipped++
			errors = append(errors, gin.H{
				"row":     rowNum,
				"name":    name,
				"ip":      ip,
				"message": "IP 为空，无法导入",
			})
			continue
		}

		existing, found, err := deviceService.GetByIP(ip)
		if err != nil {
			skipped++
			errors = append(errors, gin.H{
				"row":     rowNum,
				"name":    name,
				"ip":      ip,
				"message": "查询设备失败: " + err.Error(),
			})
			continue
		}

		if found && existing != nil {
			if name == "" {
				name = existing.Name
			}
			if port == "" {
				port = existing.Port
			}
			if branch == "" {
				branch = existing.Branch
			}
			if location == "" {
				location = existing.Location
			}
			if username == "" {
				username = existing.Username
			}
			if password == "" {
				password = existing.PasswordEnc
			}

			req := &model.Device{
				Name:        name,
				IP:          ip,
				Port:        port,
				Branch:      branch,
				Location:    location,
				Username:    username,
				PasswordEnc: password,
				Remark:      "Excel导入",
			}
			req.Status = existing.Status
			if err := deviceService.Update(existing.ID, req); err != nil {
				skipped++
				errors = append(errors, gin.H{
					"row":     rowNum,
					"name":    name,
					"ip":      ip,
					"message": "更新设备失败: " + err.Error(),
				})
				continue
			}

			imported++
			updated++
			continue
		}

		if port == "" {
			port = "23"
		}
		if branch == "" {
			branch = "未填写"
		}
		if username == "" {
			username = "root"
		}
		if password == "" {
			password = "root"
		}

		device := &model.Device{
			Name:        name,
			IP:          ip,
			Port:        port,
			Branch:      branch,
			Location:    location,
			Username:    username,
			PasswordEnc: password,
			Status:      1,
			Remark:      "Excel导入",
		}

		if err := deviceService.Create(device); err != nil {
			skipped++
			errors = append(errors, gin.H{
				"row":     rowNum,
				"name":    name,
				"ip":      ip,
				"message": "创建设备失败: " + err.Error(),
			})
			continue
		}

		imported++
		created++
	}

	c.JSON(http.StatusOK, gin.H{
		"msg":      "导入完成",
		"imported": imported,
		"created":  created,
		"updated":  updated,
		"skipped":  skipped,
		"errors":   errors,
	})
}

func detectImportColumnMap(rows [][]string) map[string]int {
	if len(rows) == 0 {
		return nil
	}

	header := rows[0]
	columnMap := make(map[string]int)

	for idx, cell := range header {
		key := normalizeImportHeader(cell)
		switch key {
		case "name", "名称", "设备名称":
			columnMap["name"] = idx
		case "ip", "ip地址", "设备ip", "设备地址":
			columnMap["ip"] = idx
		case "port", "端口", "telnet端口":
			columnMap["port"] = idx
		case "branch", "所属分行", "分行", "机构":
			columnMap["branch"] = idx
		case "location", "设备位置", "位置", "机房", "设备所在地":
			columnMap["location"] = idx
		case "username", "用户名", "账号", "登录名", "用户":
			columnMap["username"] = idx
		case "password", "密码", "登录密码", "密码明文":
			columnMap["password"] = idx
		}
	}

	if len(columnMap) == 0 {
		return nil
	}

	if _, ok := columnMap["ip"]; !ok {
		return nil
	}

	return columnMap
}

func normalizeImportHeader(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, " ", "")
	value = strings.ReplaceAll(value, "_", "")
	value = strings.ReplaceAll(value, "-", "")
	return value
}

func importCellValue(row []string, columnMap map[string]int, field string, fallbackIndex int) string {
	if columnMap != nil {
		if idx, ok := columnMap[field]; ok && idx < len(row) {
			return strings.TrimSpace(row[idx])
		}
	}
	if fallbackIndex < len(row) {
		return strings.TrimSpace(row[fallbackIndex])
	}
	return ""
}
