package passwordmanager

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os/exec"
	"runtime"
	"syscall"
)

// Keep the chosen socket open: probing and closing a free port would race.
func listenWeb(addr string) (net.Listener, error) {
	listener, err := net.Listen("tcp", addr)
	if err == nil {
		return listener, nil
	}
	host, port, splitErr := net.SplitHostPort(addr)
	if splitErr != nil || port != "8080" || !errors.Is(err, syscall.EADDRINUSE) {
		return nil, err
	}
	listener, fallbackErr := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if fallbackErr != nil {
		return nil, fmt.Errorf("8080被占用，分配空闲端口失败: %w", fallbackErr)
	}
	log.Printf("8080端口被占用，已改用 %s", listener.Addr())
	return listener, nil
}

func browserURL(addr net.Addr) string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "http://localhost:8080"
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func browserCommand(goos, url string) (string, []string, error) {
	switch goos {
	case "darwin":
		return "open", []string{url}, nil
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", url}, nil
	case "linux":
		return "xdg-open", []string{url}, nil
	default:
		return "", nil, fmt.Errorf("当前系统 %s 不支持自动打开浏览器", goos)
	}
}

func openBrowser(url string) error {
	name, args, err := browserCommand(runtime.GOOS, url)
	if err != nil {
		return err
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			log.Printf("浏览器启动失败，请手动访问 %s：%v", url, err)
		}
	}()
	return nil
}
