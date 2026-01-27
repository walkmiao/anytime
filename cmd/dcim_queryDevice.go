/*
Copyright © 2024 chunhui.li
*/
package cmd

import (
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
	queryDeviceURI = "/dcim/dataInitialize/getMetrics"
)

var (
	queryPageSize int
	queryPageNum  int
	queryOrder    string
	querySensorID string
	queryAddrURL  string
	queryCookie   string
)

// queryDeviceCmd represents the queryDevice command
var queryDeviceCmd = &cobra.Command{
	Use:   "queryDevice",
	Short: "查询 DCIM 设备并生成设备测点信息表",
	Long:  `查询 DCIM 设备信息，支持分页查询并返回设备测点信息。`,
	RunE:  runQueryDevice,
}

type QueryResponse struct {
	Status string    `json:"status"`
	Data   QueryData `json:"data"`
	Msg    string    `json:"msg"`
}

type QueryData struct {
	PageNum     int          `json:"pageNum"`
	PageSize    int          `json:"pageSize"`
	HasNextPage bool         `json:"hasNextPage"`
	NextPage    int          `json:"nextPage"`
	Total       int          `json:"total"`
	List        []MetricItem `json:"list"`
}

type MetricItem struct {
	MetricName    string  `json:"metricName"`
	SensorName    string  `json:"sensorName"`
	ChannelCode   string  `json:"channelCode"`
	SensorID      int     `json:"sensorId"`
	MetricID      int     `json:"metricId"`
	MetricMatched int     `json:"metricMatched"`
	MetricCof     float64 `json:"metricCof"`
	ChannelTypeID int     `json:"channelTypeId"`
}

func init() {
	dcimCmd.AddCommand(queryDeviceCmd)

	queryDeviceCmd.Flags().IntVarP(&queryPageSize, "pageSize", "s", 100, "分页大小 (默认: 100)")
	queryDeviceCmd.Flags().IntVarP(&queryPageNum, "pageNum", "n", 1, "页码 (默认: 1)")
	queryDeviceCmd.Flags().StringVarP(&queryOrder, "order", "o", "asc", "排序方式 (默认: asc)")
	queryDeviceCmd.Flags().StringVarP(&querySensorID, "sensorId", "i", "", "传感器ID (必需)")
	queryDeviceCmd.Flags().StringVarP(&queryAddrURL, "addr", "a", "", "服务器地址 (必需)")
	queryDeviceCmd.Flags().StringVarP(&queryCookie, "cookie", "c", "", "Cookie 字符串 (必需)")

	queryDeviceCmd.MarkFlagRequired("sensorId")
	queryDeviceCmd.MarkFlagRequired("addr")
	queryDeviceCmd.MarkFlagRequired("cookie")
}

func runQueryDevice(cmd *cobra.Command, args []string) error {
	var allMetrics []MetricItem
	var sensorName string
	currentPageNum := queryPageNum

	for {
		// 构建查询参数
		params := url.Values{}
		params.Set("pageSize", strconv.Itoa(queryPageSize))
		params.Set("pageNum", strconv.Itoa(currentPageNum))
		params.Set("order", queryOrder)
		params.Set("sensorId", querySensorID)

		// 构建完整的 URL
		fullURL := queryAddrURL + queryDeviceURI + "?" + params.Encode()

		// 打印请求信息
		fmt.Fprintf(os.Stdout, "查询第 %d 页，参数: %s\n", currentPageNum, params.Encode())

		// 创建 HTTP GET 请求
		req, err := http.NewRequest("GET", fullURL, nil)
		if err != nil {
			return fmt.Errorf("创建请求失败: %v", err)
		}

		// 设置请求头
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Cookie", "JSESSIONID="+queryCookie)

		// 发送请求
		client := &http.Client{}
		resp, err := client.Do(req)
		if err != nil {
			return fmt.Errorf("请求发送失败: %v", err)
		}

		// 读取响应
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return fmt.Errorf("读取响应失败: %v", err)
		}

		// 检查响应状态
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("HTTP 状态码 %d, 响应: %s", resp.StatusCode, string(body))
		}

		// 解析 JSON 响应
		var queryResp QueryResponse
		if err := json.Unmarshal(body, &queryResp); err != nil {
			return fmt.Errorf("解析响应 JSON 失败: %v, 响应内容: %s", err, string(body))
		}

		// 检查业务状态
		if queryResp.Status != "1" {
			return fmt.Errorf("查询失败 - status: %s, msg: %s", queryResp.Status, queryResp.Msg)
		}

		// 打印分页信息
		fmt.Fprintf(os.Stdout, "第 %d 页查询成功，获取到 %d 条数据\n", currentPageNum, len(queryResp.Data.List))

		// 收集数据
		allMetrics = append(allMetrics, queryResp.Data.List...)

		// 获取传感器名称（从第一条数据中获取）
		if sensorName == "" && len(queryResp.Data.List) > 0 {
			sensorName = queryResp.Data.List[0].SensorName
		}

		// 检查是否有下一页
		if !queryResp.Data.HasNextPage {
			break
		}

		// 等待 100ms 后继续请求下一页
		time.Sleep(100 * time.Millisecond)
		currentPageNum = queryResp.Data.NextPage
	}

	// 生成 Excel 文件
	if err := generateExcel(allMetrics, sensorName); err != nil {
		return fmt.Errorf("生成 Excel 文件失败: %v", err)
	}

	fmt.Fprintf(os.Stdout, "查询完成，共获取 %d 条测点数据，已生成 Excel 文件\n", len(allMetrics))
	return nil
}

func generateExcel(metrics []MetricItem, sensorName string) error {
	// 创建新的工作簿
	wb := xlsx.NewFile()
	sheet, err := wb.AddSheet("测点数据")
	if err != nil {
		return fmt.Errorf("创建工作表失败: %v", err)
	}

	// 添加表头
	headerRow := sheet.AddRow()
	headers := []string{
		"测点名称", "传感器名称", "通道号", "传感器ID",
		"测点ID", "metricMatched", "系数", "测点类型",
	}
	for _, header := range headers {
		cell := headerRow.AddCell()
		cell.Value = header
	}

	// 添加数据行
	for _, metric := range metrics {
		dataRow := sheet.AddRow()

		// 测点名称
		cell := dataRow.AddCell()
		cell.Value = metric.MetricName

		// 传感器名称
		cell = dataRow.AddCell()
		cell.Value = metric.SensorName

		// 通道号
		cell = dataRow.AddCell()
		cell.Value = metric.ChannelCode

		// 传感器ID
		cell = dataRow.AddCell()
		cell.SetInt(metric.SensorID)

		// 测点ID
		cell = dataRow.AddCell()
		cell.SetInt(metric.MetricID)

		// metricMatched
		cell = dataRow.AddCell()
		cell.SetInt(metric.MetricMatched)

		// 系数
		cell = dataRow.AddCell()
		cell.SetFloat(metric.MetricCof)

		// 测点类型
		cell = dataRow.AddCell()
		cell.SetInt(metric.ChannelTypeID)
	}

	// 生成文件名
	filename := fmt.Sprintf("%s测点.xlsx", sensorName)
	if sensorName == "" {
		filename = "测点数据.xlsx"
	}

	// 保存文件
	if err := wb.Save(filename); err != nil {
		return fmt.Errorf("保存 Excel 文件失败: %v", err)
	}

	fmt.Fprintf(os.Stdout, "Excel 文件已保存: %s\n", filename)
	return nil
}
