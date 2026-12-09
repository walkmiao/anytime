package passwordmanager

import (
	"bytes"
	"html/template"
	"os"
	"testing"
)

func TestEmbeddedWebIncludesPasswordPolicyFeedback(t *testing.T) {
	html, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(html, []byte(`id="batchSubmit"`)) || !bytes.Contains(html, []byte("let batchRunning = false")) || !bytes.Contains(html, []byte("请重新输入新密码")) {
		t.Fatal("CLI embedded page is missing policy feedback")
	}
	mirror, err := os.ReadFile("../web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(html, mirror) {
		t.Fatal("embedded and standalone pages diverged")
	}
	if _, err := template.ParseFS(webFS, "web/index.html"); err != nil {
		t.Fatal(err)
	}
}
