package api

import "testing"

func TestDetectImportColumnMap(t *testing.T) {
	rows := [][]string{{
		"名称",
		"IP",
		"端口",
		"所属分行",
		"用户名",
		"密码",
	}}

	columnMap := detectImportColumnMap(rows)
	if columnMap == nil {
		t.Fatalf("expected column map")
	}
	if got := columnMap["name"]; got != 0 {
		t.Fatalf("unexpected name index: %d", got)
	}
	if got := columnMap["ip"]; got != 1 {
		t.Fatalf("unexpected ip index: %d", got)
	}
	if got := columnMap["port"]; got != 2 {
		t.Fatalf("unexpected port index: %d", got)
	}
	if got := columnMap["branch"]; got != 3 {
		t.Fatalf("unexpected branch index: %d", got)
	}
	if got := columnMap["username"]; got != 4 {
		t.Fatalf("unexpected username index: %d", got)
	}
	if got := columnMap["password"]; got != 5 {
		t.Fatalf("unexpected password index: %d", got)
	}
}

func TestDetectImportColumnMapWithAliases(t *testing.T) {
	rows := [][]string{{
		"设备名称",
		"设备IP",
		"Telnet端口",
		"机构",
		"账号",
		"登录密码",
	}}

	columnMap := detectImportColumnMap(rows)
	if columnMap == nil {
		t.Fatalf("expected column map")
	}
	if got := columnMap["name"]; got != 0 {
		t.Fatalf("unexpected name index: %d", got)
	}
	if got := columnMap["ip"]; got != 1 {
		t.Fatalf("unexpected ip index: %d", got)
	}
	if got := columnMap["port"]; got != 2 {
		t.Fatalf("unexpected port index: %d", got)
	}
	if got := columnMap["branch"]; got != 3 {
		t.Fatalf("unexpected branch index: %d", got)
	}
	if got := columnMap["username"]; got != 4 {
		t.Fatalf("unexpected username index: %d", got)
	}
	if got := columnMap["password"]; got != 5 {
		t.Fatalf("unexpected password index: %d", got)
	}
}

func TestDetectImportColumnMapWithoutHeader(t *testing.T) {
	rows := [][]string{{
		"设备A",
		"192.168.1.10",
		"23",
	}}

	if columnMap := detectImportColumnMap(rows); columnMap != nil {
		t.Fatalf("expected nil column map, got %#v", columnMap)
	}
}
