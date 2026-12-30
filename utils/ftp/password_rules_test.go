package ftp

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestChangePasswdReportsDevicePolicy(t *testing.T) {
	a, b := net.Pipe()
	defer b.Close()
	client := &TelnetClient{conn: a, reader: newBufioReader(a), writer: newBufioWriter(a)}
	defer client.Close()
	_ = b.SetDeadline(time.Now().Add(5 * time.Second))
	sent := make(chan bool, 1)
	go func() {
		defer b.Close()
		r := bufio.NewReader(b)
		probe, _ := r.ReadString('\n')
		fmt.Fprint(b, "\r\n"+strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(probe, "echo ")), "'", "")+"\r\n# ")
		query, _ := r.ReadString('\n')
		end := strings.Trim(strings.TrimSpace(strings.Split(query, "; echo ")[1]), "'")
		fmt.Fprintf(b, "root:fixture-old-state:1:2:3:\r\n%s\r\n# ", end)
		r.ReadString('\n')
		fmt.Fprint(b, "Enter the new password (minimum of 5, maximum of 8 characters), please use a combination of upper and lower case letters and numbers.")
		_, err := r.ReadString('\n')
		sent <- err == nil
	}()
	_, err := client.ChangePasswd("fixture-too-long")
	client.Close()
	var policy *PasswordRuleError
	if !errors.As(err, &policy) || policy.Rule.Min != 5 || policy.Rule.Max != 8 || !policy.Rule.Mixed {
		t.Fatal("missing explicit password policy")
	}
	if strings.Contains(err.Error(), "fixture-too-long") {
		t.Fatal("error exposed password")
	}
	if <-sent {
		t.Fatal("invalid password was sent to device")
	}
}

func TestChangePasswdActualDevicePrompts(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	c := &TelnetClient{conn: a, reader: newBufioReader(a), writer: newBufioWriter(a)}
	b.SetDeadline(time.Now().Add(3 * time.Second))
	done := make(chan error, 1)
	go func() {
		r := bufio.NewReader(b)
		probe, _ := r.ReadString('\n')
		fmt.Fprint(b, "\r\n"+strings.ReplaceAll(strings.TrimSpace(strings.TrimPrefix(probe, "echo ")), "'", "")+"\r\n# ")
		query, _ := r.ReadString('\n')
		end := strings.Trim(strings.TrimSpace(strings.Split(query, "; echo ")[1]), "'")
		fmt.Fprintf(b, "root:fixture-old:1:2:3:\r\n%s\r\n# ", end)
		command, _ := r.ReadString('\n')
		if strings.TrimSpace(command) != "passwd" {
			done <- fmt.Errorf("unexpected command %q", command)
			return
		}
		fmt.Fprint(b, "New password:")
		first, _ := r.ReadString('\n')
		fmt.Fprint(b, "Re-enter new password:")
		second, _ := r.ReadString('\n')
		if first != second {
			done <- fmt.Errorf("confirmation mismatch")
			return
		}
		fmt.Fprint(b, "\r\nPassword changed\r\n# ")
		query, _ = r.ReadString('\n')
		end = strings.Trim(strings.TrimSpace(strings.Split(query, "; echo ")[1]), "'")
		fmt.Fprintf(b, "root:fixture-new:1:2:3:\r\n%s\r\n# ", end)
		done <- nil
	}()
	hash, err := c.ChangePasswd("Fixture123")
	if err != nil {
		t.Fatal(err)
	}
	if hash != "fixture-new" {
		t.Fatal("missing changed state")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
