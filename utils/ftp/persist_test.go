package ftp

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPersistRootShadowAcknowledgement(t *testing.T) {
	for _, code := range []string{"0", "1", "23"} {
		t.Run(code, func(t *testing.T) {
			a, b := net.Pipe()
			defer b.Close()
			_ = b.SetDeadline(time.Now().Add(5 * time.Second))
			client := &TelnetClient{conn: a, reader: newBufioReader(a), writer: newBufioWriter(a)}
			defer client.Close()
			go func() {
				r := bufio.NewReader(b)
				for {
					line, e := r.ReadString('\n')
					if e != nil {
						return
					}
					if strings.Contains(line, "__ANYTIME_PERSIST_RC__") {
						fmt.Fprintf(b, "\r\n__ANYTIME_PERSIST_RC__%s\r\n# ", code)
						return
					}
				}
			}()
			err := client.PersistRootShadow("fixture-state")
			if (err == nil) != (code == "0") {
				t.Fatalf("exit code %s: %v", code, err)
			}
		})
	}
}

// Execute the exact generated shell script against a temporary file, never a device.
func TestPersistRootShadowIdempotentScript(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	client := &TelnetClient{conn: a, reader: newBufioReader(a), writer: newBufioWriter(a)}
	defer client.Close()
	script := make(chan string, 1)
	go func() {
		r := bufio.NewReader(b)
		var text strings.Builder
		for {
			line, e := r.ReadString('\n')
			if e != nil {
				return
			}
			text.WriteString(line)
			if strings.Contains(line, "__ANYTIME_PERSIST_RC__") {
				script <- text.String()
				fmt.Fprint(b, "\n__ANYTIME_PERSIST_RC__0\n")
				return
			}
		}
	}()
	if err := client.PersistRootShadow("fixture-state"); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "startup")
	original := "#!/bin/sh\necho keep\nsed -i 's#^root:[^:]*:#root:legacy:#' /etc/shadow\n"
	if e := os.WriteFile(file, []byte(original), 0700); e != nil {
		t.Fatal(e)
	}
	cmdText := strings.ReplaceAll(<-script, "/work/kbd8000_data/rc.kbd8000", file)
	for i := 0; i < 2; i++ {
		out, e := exec.Command("sh", "-c", cmdText).CombinedOutput()
		if e != nil || !strings.Contains(string(out), "__ANYTIME_PERSIST_RC__0") {
			t.Fatalf("script failed: %v %s", e, out)
		}
	}
	result, _ := os.ReadFile(file)
	if strings.Count(string(result), "sed -i") != 1 || !strings.Contains(string(result), "echo keep") {
		t.Fatalf("not idempotent or removed unrelated content")
	}
	missing := strings.ReplaceAll(cmdText, file, file+"-missing")
	out, _ := exec.Command("sh", "-c", missing).CombinedOutput()
	if strings.Contains(string(out), "__ANYTIME_PERSIST_RC__0") {
		t.Fatal("missing startup reported success")
	}
}
