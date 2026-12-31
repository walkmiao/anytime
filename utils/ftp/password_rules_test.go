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

func TestChangePasswdSubmitsDespitePolicyBanner(t *testing.T) {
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
		fmt.Fprint(b, "BAD PASSWORD: device rejected password\r\n")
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
	if !<-sent {
		t.Fatal("policy banner prevented password submission")
	}
}

func TestChangePasswdActualDevicePrompts(t *testing.T) {
	for _, result := range []string{"\r\nPassword changed\r\n# ", "Password changed!", "prefixPassword changedSuffix", "\x1b[32mPASSWORD CHANGED\x1b[0m", "\r\nroot@KC521B:~#"} {
		t.Run(fmt.Sprintf("result-%x", result), func(t *testing.T) { testChangePasswdActualResult(t, result, "fixture-new", false) })
	}
}

func TestChangePasswdExplicitSuccessUnchangedShadow(t *testing.T) {
	for _, result := range []string{"Password changed", "Password  changed", "PASSWORD\tCHANGED"} {
		t.Run(fmt.Sprintf("result-%x", result), func(t *testing.T) { testChangePasswdActualResult(t, result, "fixture-old", false) })
	}
}

func TestChangePasswdPromptAloneRequiresChangedShadow(t *testing.T) {
	testChangePasswdActualResult(t, "\r\nroot@KC521B:~#", "fixture-old", true)
}

func TestChangePasswdConfirmedWithoutReadableState(t *testing.T) {
	testChangePasswdActualResult(t, "Password changed", "unreadable", true)
}

func testChangePasswdActualResult(t *testing.T, result, afterHash string, wantError bool) {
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
		fmt.Fprint(b, "Enter the new password (minimum of 5, maximum of 8 characters), please use a combination of upper and lower case letters and numbers.")
		first, _ := r.ReadString('\n')
		fmt.Fprint(b, "Re-enter new password:")
		second, _ := r.ReadString('\n')
		if first != second {
			done <- fmt.Errorf("confirmation mismatch")
			return
		}
		fmt.Fprint(b, result)
		query, _ = r.ReadString('\n')
		end = strings.Trim(strings.TrimSpace(strings.Split(query, "; echo ")[1]), "'")
		if afterHash == "unreadable" {
			fmt.Fprintf(b, "Permission denied\r\n%s\r\n# ", end)
		} else {
			fmt.Fprintf(b, "root:%s:1:2:3:\r\n%s\r\n# ", afterHash, end)
		}
		done <- nil
	}()
	hash, err := c.ChangePasswd("Fixture123")
	if wantError {
		if afterHash == "unreadable" {
			var stateErr *PasswordChangedStateError
			if !errors.As(err, &stateErr) {
				t.Fatalf("missing confirmed change classification: %v", err)
			}
		}
		if err == nil {
			t.Fatal("unchanged state without success must not pass")
		}
		if e := <-done; e != nil {
			t.Fatal(e)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if hash != afterHash {
		t.Fatal("missing changed state")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestPasswordPromptContainsCompatibility(t *testing.T) {
	for _, text := range []string{"prefix New password: suffix", "prefix Re-enter new password: suffix", "\x1b[32mNew  password： suffix\x1b[0m", "BAD PASSWORD"} {
		if passwordPromptEnd(text) == 0 {
			t.Fatal("embedded prompt not recognized")
		}
	}
	for _, text := range []string{"prefix Re-enter  new password: suffix", "\x1b[32mRetype new password： suffix\x1b[0m"} {
		if !passwordConfirmPrompt.MatchString(loginText(text)) {
			t.Fatal("embedded confirmation not recognized")
		}
	}
}
