package passwordmanager

import (
	"net"
	"reflect"
	"testing"
)

func TestListenWebRandomPort(t *testing.T) {
	l, err := listenWeb("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if l.Addr().(*net.TCPAddr).Port == 0 {
		t.Fatal("port not allocated")
	}
}

func TestListenWeb8080Occupied(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:8080")
	// If another process already owns 8080, it also supplies the occupied fixture.
	if err == nil {
		defer occupied.Close()
	}
	l, err := listenWeb("127.0.0.1:8080")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if l.Addr().(*net.TCPAddr).Port == 8080 {
		t.Fatal("did not fall back")
	}
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}

func TestListenWebExplicitPortDoesNotFallback(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	if occupied.Addr().(*net.TCPAddr).Port == 8080 {
		t.Skip("OS allocated default port")
	}
	if l, err := listenWeb(occupied.Addr().String()); err == nil {
		l.Close()
		t.Fatal("explicit occupied port silently changed")
	}
}

func TestBrowserURL(t *testing.T) {
	for _, tc := range []struct{ addr, want string }{{"0.0.0.0:9812", "http://localhost:9812"}, {"[::]:9812", "http://localhost:9812"}, {"127.0.0.1:9812", "http://127.0.0.1:9812"}, {"[::1]:9812", "http://[::1]:9812"}} {
		addr, err := net.ResolveTCPAddr("tcp", tc.addr)
		if err != nil {
			t.Fatal(err)
		}
		if got := browserURL(addr); got != tc.want {
			t.Fatalf("%s != %s", got, tc.want)
		}
	}
}

func TestBrowserCommand(t *testing.T) {
	url := "http://localhost:9812"
	for _, tc := range []struct {
		os, name string
		args     []string
	}{{"darwin", "open", []string{url}}, {"windows", "rundll32", []string{"url.dll,FileProtocolHandler", url}}, {"linux", "xdg-open", []string{url}}} {
		name, args, err := browserCommand(tc.os, url)
		if err != nil || name != tc.name || !reflect.DeepEqual(args, tc.args) {
			t.Fatalf("unexpected browser command for %s", tc.os)
		}
	}
	if _, _, err := browserCommand("unsupported", url); err == nil {
		t.Fatal("unsupported platform accepted")
	}
}
