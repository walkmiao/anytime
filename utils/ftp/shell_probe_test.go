package ftp

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestShellProbeReadOnlyFallback(t *testing.T) {
	for _, mode := range []string{"normal", "cr-only", "crlf-required", "split-command"} {
		t.Run(mode, func(t *testing.T) {
			a, b := net.Pipe()
			defer a.Close()
			defer b.Close()
			b.SetDeadline(time.Now().Add(3 * time.Second))
			c := &TelnetClient{conn: a, reader: newBufioReader(a), writer: newBufioWriter(a), waitDuration: 60 * time.Millisecond}
			go func() {
				r := bufio.NewReader(b)
				for {
					raw, e := r.ReadString('\n')
					if e != nil {
						return
					}
					line := strings.TrimSpace(raw)
					if mode == "crlf-required" && !strings.HasSuffix(raw, "\r\n") {
						continue
					}
					nl := "\r\n"
					if mode == "cr-only" {
						nl = "\r"
					}
					if strings.HasPrefix(line, "echo ") {
						value := strings.ReplaceAll(strings.TrimPrefix(line, "echo "), "'", "")
						fmt.Fprint(b, nl+value+nl+"# ")
					} else if strings.HasPrefix(line, "grep ") {
						if mode == "split-command" && strings.Contains(line, ";") {
							continue
						}
						fmt.Fprint(b, nl+"root:fixture-state:1:2:3:"+nl)
						if i := strings.Index(line, "; echo '"); i >= 0 {
							fmt.Fprint(b, strings.TrimSuffix(line[i+8:], "'")+nl+"# ")
						}
					}
				}
			}()
			hash, err := c.GetShadowHash("root")
			if err != nil || hash != "fixture-state" {
				t.Fatalf("query failed: %v", err)
			}
		})
	}
}

func TestShellProbeRejectsEchoAndLateMarkers(t *testing.T) {
	m := freshMarker()
	for _, text := range []string{"echo '" + m + "'\r\n# ", freshMarker() + "\n", m} {
		if hasMarkerLine(text, m) {
			t.Fatal("accepted non-result")
		}
	}
	if !hasMarkerLine("\r"+m+"\r# ", m) {
		t.Fatal("CR line not accepted")
	}
}

func TestShellProbeUnsupportedDoesNotSendMutation(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	b.SetDeadline(time.Now().Add(time.Second))
	c := &TelnetClient{conn: a, reader: newBufioReader(a), writer: newBufioWriter(a), waitDuration: 20 * time.Millisecond}
	done := make(chan []string, 1)
	go func() {
		var lines []string
		r := bufio.NewReader(b)
		for i := 0; i < 2; i++ {
			s, e := r.ReadString('\n')
			if e != nil {
				break
			}
			lines = append(lines, s)
			fmt.Fprint(b, "Unknown command\r\n> ")
		}
		done <- lines
	}()
	_, err := c.GetShadowHash("root")
	if err == nil {
		t.Fatal("unsupported console accepted")
	}
	for _, line := range <-done {
		if !strings.HasPrefix(line, "echo ") {
			t.Fatal("non-probe command sent")
		}
	}
}

func TestShellProbeShadowPresentation(t *testing.T) {
	for _, response := range []string{
		"root:fixture-state:1:2:3:\r\n",
		"  root:fixture-state:1:2:3:\r\n",
		"\x1b[32mroot:fixture-state:1:2:3:\x1b[0m\r\n",
		"root@KC521B:~# root:fixture-state:1:2:3:\r\n",
	} {
		if hash, ok := parseShadowState(response, "root"); !ok || hash != "fixture-state" {
			t.Fatal("presentation rejected")
		}
	}
	for _, response := range []string{"echo 'root:fixture-state:1:2:3:'", "otherroot:fixture-state:1:2:3:", "root:partial"} {
		if _, ok := parseShadowState(response, "root"); ok {
			t.Fatal("non-record accepted")
		}
	}
}

func TestShellProbeMissingAccountReadOnlyFallback(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	b.SetDeadline(time.Now().Add(2 * time.Second))
	c := &TelnetClient{conn: a, reader: newBufioReader(a), writer: newBufioWriter(a), shellChecked: true, waitDuration: time.Second}
	done := make(chan error, 1)
	go func() {
		r := bufio.NewReader(b)
		query, e := r.ReadString('\n')
		if e != nil {
			done <- e
			return
		}
		parts := strings.Split(strings.TrimSpace(query), "; echo ")
		if len(parts) != 2 || !strings.HasPrefix(query, "grep ") {
			done <- fmt.Errorf("expected readonly grep")
			return
		}
		// grep returned a completion marker but no account row.
		fmt.Fprint(b, "\r\n"+strings.Trim(parts[1], "'")+"\r\n# ")
		query, e = r.ReadString('\n')
		if e != nil {
			done <- e
			return
		}
		if strings.TrimSpace(query) != "cat /etc/shadow" {
			done <- fmt.Errorf("expected readonly fallback")
			return
		}
		marker, e := r.ReadString('\n')
		if e != nil {
			done <- e
			return
		}
		marker = strings.Trim(strings.TrimSpace(strings.TrimPrefix(marker, "echo ")), "'")
		fmt.Fprint(b, "\r\nother:fixture-other:1:2:3:\r\n\x1b[32mroot:fixture-state:1:2:3:\x1b[0m\r\n"+marker+"\r\n# ")
		done <- nil
	}()
	hash, err := c.GetShadowHash("root")
	if err != nil || hash != "fixture-state" {
		t.Fatalf("readonly fallback failed: %v", err)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
