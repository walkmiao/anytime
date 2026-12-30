package passwordmanager

import (
	"bytes"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPasswordOptionRendering(t *testing.T) {
	tpl, err := template.ParseFS(webFS, "web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		var out bytes.Buffer
		if err := tpl.ExecuteTemplate(&out, "index.html", map[string]interface{}{"AllowCustomPassword": enabled}); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		if strings.Contains(text, "Sbbdlyx123") {
			t.Fatal("builtin password in HTML")
		}
		if strings.Contains(text, `id="batchPassword"`) != enabled {
			t.Fatal("custom input visibility does not match option")
		}
		if strings.Contains(text, `id="batchModeGroup"`) != enabled {
			t.Fatal("mode group does not match option")
		}
		if strings.Contains(text, `id="batchReboot" type="checkbox" checked`) || !strings.Contains(text, "document.getElementById('batchReboot').checked = false;") {
			t.Fatal("reboot must be unchecked by default and on reopen")
		}
		if !strings.Contains(text, `<details class="section-bar debug-panel" id="debugPanel">`) {
			t.Fatal("debug panel must be collapsed by default")
		}
		for _, fragment := range []string{"当前记录密码", "不会修改设备端密码", "togglePassword(${id}, this)", "toggleSecretField(${id},this,'before')", "toggleSecretField(${id},this,'after')"} {
			if !strings.Contains(text, fragment) {
				t.Fatal("missing credential UI")
			}
		}
		// Optional export for isolated browser fixture tests, never a business server.
		if dir := os.Getenv("KC_RENDER_FIXTURE_DIR"); dir != "" {
			name := "default.html"
			if enabled {
				name = "custom.html"
			}
			if err := os.WriteFile(filepath.Join(dir, name), out.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
