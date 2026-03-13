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
	"strconv"
	"time"

	"github.com/spf13/cobra"
	"github.com/tealeg/xlsx/v3"
)

const (
	updateMetricNameURI = "/dcim/dataInitialize/updateMetricName"
)

var (
	updateNameExcelFile string
	updateNameAddrURL   string
	updateNameCookie    string
)

// updateMetricNameCmd represents the updateMetricName command
var updateMetricNameCmd = &cobra.Command{
	Use:   "updateMetricName",
	Short: "更新 DCIM 设备测点名称",
	Long:  `从 Excel 文件读取测点信息并通过 HTTP POST 请求更新测点名称。`,
	RunE:  runUpdateMetricName,
}

type UpdateNameData struct {
	MetricID   int    `json:"metricId"`
	MetricName string `json:"metricName"`
}

type UpdateNameResponse struct {
	Status string      `json:"status"`
	Data   interface{} `json:"data"`
	Msg    string      `json:"msg"`
}

func init() {
	dcimCmd.AddCommand(updateMetricNameCmd)

	updateMetricNameCmd.Flags().StringVarP(&updateNameExcelFile, "file", "f", "", "Excel 文件路径 (必需)")
	updateMetricNameCmd.Flags().StringVarP(&updateNameAddrURL, "addr", "a", "", "服务器地址 (必需)")
	updateMetricNameCmd.Flags().StringVarP(&updateNameCookie, "cookie", "c", "", "Cookie 字符串 (必需)")

	updateMetricNameCmd.MarkFlagRequired("file")
	updateMetricNameCmd.MarkFlagRequired("addr")
	updateMetricNameCmd.MarkFlagRequired("cookie")
}

func runUpdateMetricName(cmd *cobra.Command, args []string) error {
	// 打开 Excel 文件
	wb, err := xlsx.OpenFile(updateNameExcelFile)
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

	// 验证表头并找到所需列的索引
	requiredHeaders := []string{"测点ID", "测点名称"}
	headerMap := make(map[string]int)
	for i, h := range headers {
		switch h {
		case "测点ID":
			headerMap["metricId"] = i
		case "测点名称":
			headerMap["metricName"] = i
		}
	}

	// 检查必需的列是否存在
	for _, required := range requiredHeaders {
		var key string
		switch required {
		case "测点ID":
			key = "metricId"
		case "测点名称":
			key = "metricName"
		}
		if _, exists := headerMap[key]; !exists {
			return fmt.Errorf("缺少必需的列: %s", required)
		}
	}

	// 处理数据行
	maxRow := sheet.MaxRow
	successCount := 0
	failCount := 0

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
			fmt.Fprintf(os.Stdout, "读取第 %d 行数据失败: %v\n", rowIndex+1, err)
			failCount++
			continue
		}

		// 跳过空行
		if len(cells) == 0 || (len(cells) > 0 && cells[0] == "") {
			continue
		}

		// 解析数据
		metricIdStr := getCellValueForUpdateName(cells, headerMap["metricId"])
		metricName := getCellValueForUpdateName(cells, headerMap["metricName"])

		// 转换数据类型
		metricId, err := strconv.Atoi(metricIdStr)
		if err != nil {
			fmt.Fprintf(os.Stdout, "第 %d 行测点ID格式错误: %v\n", rowIndex+1, err)
			failCount++
			continue
		}

		// 检查测点名称是否为空
		if metricName == "" {
			fmt.Fprintf(os.Stdout, "第 %d 行测点名称为空，跳过\n", rowIndex+1)
			continue
		}

		// 构建更新数据
		updateData := UpdateNameData{
			MetricID:   metricId,
			MetricName: metricName,
		}

		// 发送 HTTP 请求
		if err := sendUpdateNameData(updateData, rowIndex+1); err != nil {
			fmt.Fprintf(os.Stdout, "错误: 第 %d 行数据处理失败: %v\n", rowIndex+1, err)
			failCount++
			continue
		}

		fmt.Fprintf(os.Stdout, "成功: 第 %d 行数据已更新\n", rowIndex+1)
		successCount++

		// 添加延时避免请求过快
		time.Sleep(time.Millisecond * 100)
	}

	fmt.Fprintf(os.Stdout, "更新完成，成功: %d 条，失败: %d 条\n", successCount, failCount)
	return nil
}

func getCellValueForUpdateName(cells []string, index int) string {
	if index < len(cells) {
		return cells[index]
	}
	return ""
}

func sendUpdateNameData(data UpdateNameData, _ int) error {
	// 构建 form-urlencoded 数据
	formData := url.Values{}
	formData.Set("metricId", strconv.Itoa(data.MetricID))
	formData.Set("metricName", data.MetricName)

	// 构建完整的 API URL
	fullURL := updateNameAddrURL + updateMetricNameURI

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
	req.Header.Set("Cookie", "JSESSIONID="+updateNameCookie)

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
	var updateResp UpdateNameResponse
	if err := json.Unmarshal(body, &updateResp); err != nil {
		return fmt.Errorf("解析响应 JSON 失败: %v, 响应内容: %s", err, string(body))
	}

	// 打印消息
	fmt.Fprintf(os.Stdout, "响应消息: %s\n", updateResp.Msg)

	// 检查业务状态
	if updateResp.Status != "1" {
		return fmt.Errorf("更新失败 - status: %s, msg: %s", updateResp.Status, updateResp.Msg)
	}

	return nil
}
