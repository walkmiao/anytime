/*
Copyright © 2024 chunhui.li
*/
package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/tealeg/xlsx/v3"
)

const (
	addPointURI = "/dcim/common/insertMetric"
)

var (
	excelFile string
	addrURL   string
	cookieStr string
)

// addPointCmd represents the addPoint command
var addPointCmd = &cobra.Command{
	Use:   "addPoint",
	Short: "添加 DCIM 设备测点",
	Long:  `从 Excel 文件读取测点信息并通过 HTTP POST 请求添加到 DCIM 系统。`,
	RunE:  runAddPoint,
}

type PointData struct {
	SensorID      string `json:"sensorId"`
	ChannelCode   string `json:"channelCode"`
	ChannelTypeID string `json:"channelTypeId"`
	MetricName    string `json:"metricName"`
	MetricType    string `json:"metricType"`
	MetricCof     string `json:"metricCof"`
}

type APIResponse struct {
	Status string      `json:"status"`
	Data   interface{} `json:"data"`
	Msg    string      `json:"msg"`
}

func init() {
	dcimCmd.AddCommand(addPointCmd)

	addPointCmd.Flags().StringVarP(&excelFile, "file", "f", "", "Excel 文件路径 (必需)")
	addPointCmd.Flags().StringVarP(&addrURL, "addr", "a", "", "服务器地址 (必需)")
	addPointCmd.Flags().StringVarP(&cookieStr, "cookie", "c", "", "Cookie 字符串 (必需)")

	addPointCmd.MarkFlagRequired("file")
	addPointCmd.MarkFlagRequired("addr")
	addPointCmd.MarkFlagRequired("cookie")
}

func runAddPoint(cmd *cobra.Command, args []string) error {
	// 打开 Excel 文件
	wb, err := xlsx.OpenFile(excelFile)
	if err != nil {
		return fmt.Errorf("无法打开 Excel 文件: %v", err)
	}

	if len(wb.Sheets) == 0 {
		return fmt.Errorf("Excel 文件中没有工作表")
	}

	sheet := wb.Sheets[0]

	// 读取表头
	var headers []string
	row, err := sheet.Row(0)
	if err != nil {
		return fmt.Errorf("无法读取表头: %v", err)
	}

	err = row.ForEachCell(func(c *xlsx.Cell) error {
		headers = append(headers, c.String())
		return nil
	})
	if err != nil {
		return fmt.Errorf("读取表头失败: %v", err)
	}

	// 验证表头
	requiredHeaders := []string{"sensorId", "channelCode", "channelTypeId", "metricName", "metricType", "metricCof"}
	headerMap := make(map[string]int)
	for i, h := range headers {
		headerMap[h] = i
	}

	for _, required := range requiredHeaders {
		if _, exists := headerMap[required]; !exists {
			return fmt.Errorf("缺少必需的列: %s", required)
		}
	}

	// 处理数据行
	maxRow := sheet.MaxRow
	for rowIndex := 1; rowIndex < maxRow; rowIndex++ {
		row, err := sheet.Row(rowIndex)
		if err != nil {
			fmt.Fprintf(os.Stdout, "警告: 无法读取第 %d 行: %v\n", rowIndex+1, err)
			continue
		}

		var cells []string
		err = row.ForEachCell(func(c *xlsx.Cell) error {
			cells = append(cells, c.String())
			return nil
		})
		if err != nil {
			return fmt.Errorf("读取第 %d 行数据失败: %v", rowIndex+1, err)
		}

		// 跳过空行
		if len(cells) == 0 || (len(cells) > 0 && cells[0] == "") {
			continue
		}

		// 构建测点数据
		pointData := PointData{
			SensorID:      getCellValue(cells, headerMap["sensorId"]),
			ChannelCode:   getCellValue(cells, headerMap["channelCode"]),
			ChannelTypeID: getCellValue(cells, headerMap["channelTypeId"]),
			MetricName:    getCellValue(cells, headerMap["metricName"]),
			MetricType:    getCellValue(cells, headerMap["metricType"]),
			MetricCof:     getCellValue(cells, headerMap["metricCof"]),
		}

		// 发送 HTTP 请求
		if err := sendPointData(pointData, rowIndex+1); err != nil {
			fmt.Fprintf(os.Stdout, "错误: 第 %d 行数据处理失败: %v\n", rowIndex+1, err)
		}

		fmt.Fprintf(os.Stdout, "成功: 第 %d 行数据已添加\n", rowIndex+1)
		time.Sleep(time.Millisecond * 100)
	}

	fmt.Fprintf(os.Stdout, "所有测点添加完成\n")
	return nil
}

func getCellValue(cells []string, index int) string {
	if index < len(cells) {
		return cells[index]
	}
	return ""
}

func sendPointData(data PointData, _ int) error {
	// 构建 form-urlencoded 数据
	formData := url.Values{}
	formData.Set("sensorId", data.SensorID)
	formData.Set("channelCode", data.ChannelCode)
	formData.Set("channelTypeId", data.ChannelTypeID)
	formData.Set("metricName", data.MetricName)
	formData.Set("metricType", data.MetricType)
	formData.Set("metricCof", data.MetricCof)

	// 构建完整的 API URL
	fullURL := addrURL + addPointURI

	// 打印即将发送的数据
	fmt.Fprintf(os.Stdout, "准备发送数据: %s\n", formData.Encode())
	fmt.Fprintf(os.Stdout, "请求URL: %s\n", fullURL)

	// 创建 HTTP 请求
	req, err := http.NewRequest("POST", fullURL, bytes.NewBufferString(formData.Encode()))
	if err != nil {
		return fmt.Errorf("创建请求失败: %v", err)
	}

	// 设置请求头
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	req.Header.Set("Cookie", "JSESSIONID="+cookieStr)

	// 发送请求
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("请求发送失败: %v", err)
	}
	defer resp.Body.Close()

	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取响应失败: %v", err)
	}

	// 检查响应状态
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP 状态码 %d, 响应: %s", resp.StatusCode, string(body))
	}

	// 解析 JSON 响应
	var apiResp APIResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return fmt.Errorf("解析响应 JSON 失败: %v, 响应内容: %s", err, string(body))
	}

	// 检查业务状态
	if apiResp.Status != "1" || apiResp.Msg != "添加成功" {
		return fmt.Errorf("添加失败 - status: %s, msg: %s", apiResp.Status, apiResp.Msg)
	}

	return nil
}
