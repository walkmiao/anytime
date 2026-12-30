package service

import (
	"anytime/utils/ftp"
	"bufio"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestLoginFallback(t *testing.T) {
	for _, tc := range []struct {
		name, configured, accepted string
		attempts                   int
	}{
		{"configured", "fixture", "fixture", 1},
		{"first-backup", "fixture", "root", 2},
		{"second-backup", "fixture", BuiltinPassword, 3},
		{"deduplicated", "root", BuiltinPassword, 2},
		{"all-rejected", "fixture", "", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			done := make(chan int, 1)
			go func() {
				count := 0
				for count < tc.attempts {
					conn, e := l.Accept()
					if e != nil {
						break
					}
					count++
					conn.SetDeadline(time.Now().Add(time.Second))
					r := bufio.NewReader(conn)
					fmt.Fprint(conn, "login:")
					r.ReadString('\n')
					fmt.Fprint(conn, "Password:")
					pass, _ := r.ReadString('\n')
					if strings.TrimSpace(pass) == tc.accepted {
						fmt.Fprint(conn, "\r\n# ")
					} else {
						fmt.Fprint(conn, "\r\nLogin incorrect\r\nlogin:")
					}
					conn.Close()
				}
				done <- count
			}()
			host, port, _ := net.SplitHostPort(l.Addr().String())
			c, actual, err := loginWithFallback(host, port, "root", tc.configured)
			if c != nil {
				defer c.Close()
			}
			if tc.accepted == "" {
				if !errors.Is(err, ftp.ErrLoginAuthentication) {
					t.Fatal("missing credential rejection")
				}
			} else if err != nil || actual != tc.accepted {
				t.Fatal("fallback failed")
			}
			if <-done != tc.attempts {
				t.Fatal("unexpected attempts")
			}
		})
	}
}

func TestLoginFallbackNetworkFailureNotPasswordError(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(l.Addr().String())
	l.Close()
	c, _, err := loginWithFallback(host, port, "root", "fixture")
	if c != nil || err == nil || errors.Is(err, ftp.ErrLoginAuthentication) {
		t.Fatal("network failure misclassified")
	}
}
