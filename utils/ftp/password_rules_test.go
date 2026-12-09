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
		r.ReadString('\n')
		fmt.Fprint(b, "root:fixture-old-state:1:2:3:\r\n__END__\r\n# ")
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
