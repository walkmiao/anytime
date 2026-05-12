package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	dcimMetricsURI   = "/dcim/dataInitialize/getMetrics"
	dcimAlarmRuleURI = "/dcim/alertRuleConfig/getRule"
	dcimInsertSyslog = "/dcim/presentation/insertSyslog"
)

type dcimClient struct {
	baseURL    string
	cookie     string
	httpClient *http.Client
}

type DcimResponse struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
	Msg    string          `json:"msg"`
}

type DcimListData struct {
	List []map[string]interface{} `json:"list"`
}

type MetricPageData struct {
	Total       int       `json:"total"`
	List        []*Metric `json:"list"`
	HasNextPage bool      `json:"hasNextPage"`
}

type Metric struct {
	MetricName  string  `json:"metricName"`
	SensorName  string  `json:"sensorName"`
	ChannelCode string  `json:"channelCode"`
	SensorId    int     `json:"sensorId"`
	MetricId    int     `json:"metricId"`
	MetricCof   float32 `json:"metricCof"`
}

type Alarm struct {
	AlertLevel         int     `json:"alertLevel"`
	AnnotationsSummary string  `json:"annotationsSummary"`
	ChannelCode        string  `json:"channelCode"`
	MetricId           int     `json:"metricId"`
	RuleId             int     `json:"ruleId"`
	RecoveryFor        int     `json:"recoveryFor"`
	RuleExpr           int     `json:"ruleExpr"`
	RuleFor            string  `json:"ruleFor"`
	RuleValue          float64 `json:"ruleValue"`
}

type AlarmPageData struct {
	Total int      `json:"total"`
	List  []*Alarm `json:"list"`
}

type InsertSyslog struct {
	RuleId       []int  `json:"ruleId"`
	UpAlarmLevel string `json:"upAlarmLevel"`
}

func newDCIMClient(baseURL, cookie string) *dcimClient {
	return &dcimClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		cookie:  cookie,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (c *dcimClient) get(endpoint string, params url.Values) ([]byte, error) {
	fullURL := c.baseURL + endpoint
	if len(params) > 0 {
		fullURL += "?" + params.Encode()
	}

	req, err := http.NewRequest(http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, fmt.Errorf("创建 GET 请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "JSESSIONID="+c.cookie)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("发送 GET 请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取 GET 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("GET %s 返回 HTTP %d: %s", endpoint, resp.StatusCode, string(body))
	}

	return body, nil
}

func (c *dcimClient) postForm(endpoint string, formData url.Values) ([]byte, error) {
	fullURL := c.baseURL + endpoint

	req, err := http.NewRequest(http.MethodPost, fullURL, bytes.NewBufferString(formData.Encode()))
	if err != nil {
		return nil, fmt.Errorf("创建 POST 请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=UTF-8")
	req.Header.Set("Cookie", "JSESSIONID="+c.cookie)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("发送 POST 请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取 POST 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("POST %s 返回 HTTP %d: %s", endpoint, resp.StatusCode, string(body))
	}

	return body, nil
}

func (c *dcimClient) postJson(endpoint string, body string) error {
	fullURL := c.baseURL + endpoint

	req, err := http.NewRequest(http.MethodPost, fullURL, bytes.NewBufferString(body))
	if err != nil {
		return fmt.Errorf("创建 POST 请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", "JSESSIONID="+c.cookie)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("发送 POST 请求失败: %w", err)
	}
	defer resp.Body.Close()

	return handleResponseBody(resp)
}

func handleResponseBody(resp *http.Response) error {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("读取 http body 响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("POST %s 返回 HTTP %d: %s", resp.Request.URL, resp.StatusCode)
	}
	var dcimResponse DcimResponse
	err = json.Unmarshal(responseBody, &dcimResponse)
	if err != nil {
		return fmt.Errorf("解析URI:%S 响应 JSON 失败: %w, 响应内容: %s", resp.Request.URL, err, string(responseBody))
	}
	if dcimResponse.Status != "1" {
		return fmt.Errorf("业务请求失败 - status: %s, msg: %s", dcimResponse.Status, dcimResponse.Msg)
	}
	return nil
}

func parseDCIMResponse(body []byte) (*DcimResponse, error) {
	var resp DcimResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("解析响应 JSON 失败: %w, 响应内容: %s", err, string(body))
	}
	if resp.Status != "1" {
		return nil, fmt.Errorf("业务请求失败 - status: %s, msg: %s", resp.Status, resp.Msg)
	}
	return &resp, nil
}

func extractListFromData(data json.RawMessage) ([]map[string]interface{}, error) {
	if len(data) == 0 || string(data) == "null" {
		return nil, nil
	}

	var directList []map[string]interface{}
	if err := json.Unmarshal(data, &directList); err == nil {
		return directList, nil
	}

	var listData DcimListData
	if err := json.Unmarshal(data, &listData); err == nil && listData.List != nil {
		return listData.List, nil
	}

	var singleItem map[string]interface{}
	if err := json.Unmarshal(data, &singleItem); err == nil {
		return []map[string]interface{}{singleItem}, nil
	}

	return nil, fmt.Errorf("无法从响应 data 中提取列表")
}

func findItemByField(items []map[string]interface{}, field, value string) (map[string]interface{}, error) {
	for _, item := range items {
		if getMapString(item, field) == value {
			return item, nil
		}
	}
	return nil, fmt.Errorf("未找到 %s=%s 对应的数据", field, value)
}

func filterItemsByField(items []map[string]interface{}, field, value string) []map[string]interface{} {
	if field == "" {
		return items
	}

	var filtered []map[string]interface{}
	for _, item := range items {
		if getMapString(item, field) == value {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

func getMapString(item map[string]interface{}, field string) string {
	value, ok := item[field]
	if !ok || value == nil {
		return ""
	}

	switch v := value.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatInt(int64(v), 10)
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case json.Number:
		return v.String()
	default:
		return fmt.Sprint(v)
	}
}

func FetchSignalListByDeviceID(client *dcimClient, deviceID string, pageSize, pageNum int, order string) ([]*Metric, error) {
	currentPage := pageNum
	if currentPage <= 0 {
		currentPage = 1
	}
	if pageSize <= 0 {
		pageSize = 100
	}
	if order == "" {
		order = "asc"
	}

	var allItems []*Metric
	for {
		params := url.Values{}
		params.Set("pageSize", strconv.Itoa(pageSize))
		params.Set("pageNum", strconv.Itoa(currentPage))
		params.Set("order", order)
		params.Set("sensorId", deviceID)

		body, err := client.get(dcimMetricsURI, params)
		if err != nil {
			return nil, err
		}

		resp, err := parseDCIMResponse(body)
		if err != nil {
			return nil, err
		}

		var page MetricPageData
		if err := json.Unmarshal(resp.Data, &page); err != nil {
			return nil, fmt.Errorf("解析测点分页数据失败: %w", err)
		}

		allItems = append(allItems, page.List...)
		if !page.HasNextPage {
			break
		}

		currentPage++
	}

	return allItems, nil
}

func FindSignalID(metrics []*Metric, matchValue string) ([]*Metric, error) {
	pattern, err := regexp.Compile(matchValue)
	if err != nil {
		return nil, fmt.Errorf("编译 matchValue 正则失败: %w", err)
	}

	var matched []*Metric
	for _, item := range metrics {
		if item == nil {
			continue
		}
		if pattern.MatchString(item.MetricName) {
			matched = append(matched, item)
		}
	}

	if len(matched) == 0 {
		return nil, fmt.Errorf("未找到匹配正则 %s 的 metric", matchValue)
	}

	return matched, nil
}

func FetchAlarmListBySignalID(client *dcimClient, metricId int, pageSize, pageNum int, order string) ([]*Alarm, error) {
	currentPage := pageNum
	if currentPage <= 0 {
		currentPage = 1
	}
	if pageSize <= 0 {
		pageSize = 100
	}
	if order == "" {
		order = "asc"
	}

	params := url.Values{}
	params.Set("pageSize", strconv.Itoa(pageSize))
	params.Set("pageNum", strconv.Itoa(currentPage))
	params.Set("order", order)
	params.Set("metricId", strconv.Itoa(metricId))
	params.Set("virtual", "false")

	body, err := client.get(dcimAlarmRuleURI, params)
	if err != nil {
		return nil, err
	}

	resp, err := parseDCIMResponse(body)
	if err != nil {
		return nil, err
	}

	var page AlarmPageData
	if err := json.Unmarshal(resp.Data, &page); err != nil {
		return nil, fmt.Errorf("解析告警分页数据失败: %w", err)
	}

	return page.List, nil
}

func FilterAlarmList(items []map[string]interface{}, matchField, matchValue string) ([]map[string]interface{}, error) {
	filtered := filterItemsByField(items, matchField, matchValue)
	if len(filtered) == 0 {
		if matchField == "" {
			return nil, fmt.Errorf("告警列表为空")
		}
		return nil, fmt.Errorf("未找到 %s=%s 对应的告警", matchField, matchValue)
	}
	return filtered, nil
}
