package ftp

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestLoginPromptCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name, prompt string
		denied       bool
	}{
		{"bare-hash", "#", false}, {"no-trailing-space", "root@KC521B:~#", false},
		{"ansi", "\x1b[32mroot@KC521B:~#\x1b[0m", false},
		{"denied", "AUTHENTICATION FAILED\r\nLOGIN:", true},
		{"password-again", "PASSWORD:", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := net.Pipe()
			defer a.Close()
			defer b.Close()
			b.SetDeadline(time.Now().Add(2 * time.Second))
			c := &TelnetClient{conn: a, reader: newBufioReader(a), writer: newBufioWriter(a)}
			done := make(chan error, 1)
			go func() {
				r := bufio.NewReader(b)
				fmt.Fprint(b, "KC521B LoGiN: [enter username]")
				user, e := r.ReadString('\n')
				if e != nil {
					done <- e
					return
				}
				if user != "RootUser\n" {
					done <- fmt.Errorf("username changed")
					return
				}
				fmt.Fprint(b, "\x1b[32mPaSsWoRd: [enter password]\x1b[0m")
				pass, e := r.ReadString('\n')
				if e != nil {
					done <- e
					return
				}
				if pass != "FixtureAb123\n" {
					done <- fmt.Errorf("password changed")
					return
				}
				_, e = fmt.Fprint(b, "\r\n"+tc.prompt)
				done <- e
			}()
			err := c.Login("RootUser", "FixtureAb123")
			if tc.denied {
				if err == nil || !strings.Contains(err.Error(), "登录认证失败") {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if e := <-done; e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestShellPromptMustEndLastLine(t *testing.T) {
	for _, s := range []string{"banner # text", "root#\nPlease wait", "Welcome # device"} {
		if shellPromptReady(s) {
			t.Fatalf("false prompt: %q", s)
		}
	}
}
