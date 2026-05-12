package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestExtractListFromData(t *testing.T) {
	t.Run("list wrapped in data.list", func(t *testing.T) {
		data := json.RawMessage(`{"list":[{"signalId":101,"signalName":"A"}]}`)
		items, err := extractListFromData(data)
		if err != nil {
			t.Fatalf("extractListFromData returned error: %v", err)
		}
		if len(items) != 1 {
			t.Fatalf("expected 1 item, got %d", len(items))
		}
		if got := getMapString(items[0], "signalId"); got != "101" {
			t.Fatalf("expected signalId 101, got %s", got)
		}
	})

	t.Run("direct list", func(t *testing.T) {
		data := json.RawMessage(`[{"alarmId":"301"},{"alarmId":"302"}]`)
		items, err := extractListFromData(data)
		if err != nil {
			t.Fatalf("extractListFromData returned error: %v", err)
		}
		if len(items) != 2 {
			t.Fatalf("expected 2 items, got %d", len(items))
		}
	})
}

func TestFindSignalID(t *testing.T) {
	items := []*Metric{
		{MetricId: 11, MetricName: "A相温度"},
		{MetricId: 12, MetricName: "B相湿度"},
		{MetricId: 13, MetricName: "A相电流"},
	}

	metrics, err := FindSignalID(items, "A相.*")
	if err != nil {
		t.Fatalf("FindSignalID returned error: %v", err)
	}
	if len(metrics) != 2 {
		t.Fatalf("expected 2 metrics, got %d", len(metrics))
	}
	if metrics[0].MetricId != 11 || metrics[1].MetricId != 13 {
		t.Fatalf("unexpected matched metric ids: %+v", metrics)
	}
}

func TestFilterAlarmList(t *testing.T) {
	items := []map[string]interface{}{
		{"alarmId": 1, "alarmName": "高温"},
		{"alarmId": 2, "alarmName": "低温"},
	}

	filtered, err := FilterAlarmList(items, "alarmName", "高温")
	if err != nil {
		t.Fatalf("FilterAlarmList returned error: %v", err)
	}
	if len(filtered) != 1 {
		t.Fatalf("expected 1 item, got %d", len(filtered))
	}
	if got := getMapString(filtered[0], "alarmId"); got != "1" {
		t.Fatalf("expected alarmId 1, got %s", got)
	}
}

func TestFetchSignalListByDeviceID(t *testing.T) {
	requestCount := 0
	client := newDCIMClient("http://example.com", "cookie")
	client.httpClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		requestCount++
		if r.URL.Path != dcimMetricsURI {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("sensorId"); got != "2001" {
			t.Fatalf("unexpected sensorId: %s", got)
		}

		switch r.URL.Query().Get("pageNum") {
		case "1":
			return jsonResponse(`{"status":"1","data":{"total":2,"list":[{"metricId":101,"metricName":"A"}],"hasNextPage":true},"msg":"ok"}`), nil
		case "2":
			return jsonResponse(`{"status":"1","data":{"total":2,"list":[{"metricId":102,"metricName":"B"}],"hasNextPage":false},"msg":"ok"}`), nil
		default:
			t.Fatalf("unexpected pageNum: %s", r.URL.Query().Get("pageNum"))
			return nil, nil
		}
	})

	items, err := FetchSignalListByDeviceID(client, "2001", 100, 1, "asc")
	if err != nil {
		t.Fatalf("FetchSignalListByDeviceID returned error: %v", err)
	}
	if requestCount != 2 {
		t.Fatalf("expected 2 requests, got %d", requestCount)
	}
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[1].MetricId != 102 {
		t.Fatalf("expected metricId 102, got %d", items[1].MetricId)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func jsonResponse(body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
