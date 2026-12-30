package ftp

import (
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestExpectedWaitFragmented(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	c := &TelnetClient{conn: a, reader: newBufioReader(a)}
	go func() { b.Write([]byte("rea")); time.Sleep(20 * time.Millisecond); b.Write([]byte("dy>")) }()
	if _, err := c.readNamedUntil(time.Second, "测试提示", "ready>"); err != nil {
		t.Fatal(err)
	}
}

func TestExpectedWaitTimeoutContext(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	c := &TelnetClient{conn: a, reader: newBufioReader(a)}
	start := time.Now()
	_, err := c.readNamedUntil(40*time.Millisecond, "测试提示", "ready>")
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() || !strings.Contains(err.Error(), "等待测试提示超时") {
		t.Fatalf("%v", err)
	}
	if time.Since(start) < 30*time.Millisecond {
		t.Fatal("returned prematurely")
	}
}

type finalDataConn struct{ net.Conn }

func (finalDataConn) Read(p []byte) (int, error) { return copy(p, []byte("done>")), io.EOF }
func TestExpectedWaitFinalDataBeforeEOF(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	conn := finalDataConn{a}
	c := &TelnetClient{conn: conn, reader: newBufioReader(conn)}
	if _, err := c.readNamedUntil(time.Second, "结束提示", "done>"); err != nil {
		t.Fatal(err)
	}
}

func TestNegotiationRefreshesExpiredWriteDeadline(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	a.SetWriteDeadline(time.Now().Add(-time.Second))
	c := &TelnetClient{conn: a, reader: newBufioReader(a)}
	go func() {
		b.Write([]byte{IAC, DO, 1})
		reply := make([]byte, 3)
		io.ReadFull(b, reply)
		b.Write([]byte("ready>"))
	}()
	if _, err := c.readNamedUntil(time.Second, "协商后提示", "ready>"); err != nil {
		t.Fatal(err)
	}
}
