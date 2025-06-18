package ftp

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"strings"
	"time"
)

const (
	timeout  = 10 * time.Second
	enterStr = "\n"
)

type TelnetClient struct {
	Ip       string
	Port     string
	User     string
	Password string
	Command  string
}

func (tel *TelnetClient) Login() error {
	conn, err := net.DialTimeout("tcp", tel.Ip+":"+tel.Port, time.Second*time.Duration(Cfg.Timeout))
	if err != nil {
		return fmt.Errorf("Dial Tcp端口错误:%v", err)
	}
	defer conn.Close()
	log.Printf("dial telnet成功\n")
	// 登录
	if err = telnetLogin(conn, "root", "root"); err != nil {
		return fmt.Errorf("Login failed:%v\n", err)
	}

	log.Println("Login successful,  will sending reboot command...")

	// 发送 reboot 命令
	if err = sendRebootCommand(conn, false); err != nil {
		fmt.Println("Reboot command failed:", err)
		return err
	}

	log.Println("Reboot command sent successfully")
	return nil
}

func telnetLogin(conn net.Conn, username, password string) error {
	conn.SetDeadline(time.Now().Add(timeout))
	defer conn.SetDeadline(time.Time{})

	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)

	// 读取直到出现登录提示
	_, err := readUntil(reader, "login:", "Login:", "Username:", "username:")
	if err != nil {
		return fmt.Errorf("did not get username prompt: %v", err)
	}

	// 发送用户名
	if _, err = writer.WriteString(username + enterStr); err != nil {
		return fmt.Errorf("failed to send username: %v", err)
	}
	writer.Flush()

	// 读取直到出现密码提示
	_, err = readUntil(reader, "Password:", "password:")
	if err != nil {
		return fmt.Errorf("did not get password prompt: %v", err)
	}

	// 发送密码
	if _, err := writer.WriteString(password + enterStr); err != nil {
		return fmt.Errorf("failed to send password: %v", err)
	}
	writer.Flush()

	// 检查登录是否成功（等待命令提示符）
	_, err = readUntil(reader, "$ ", "# ", "> ", "% ")
	if err != nil {
		return fmt.Errorf("did not get command prompt: %v", err)
	}

	return nil
}
func sendRebootCommand(conn net.Conn, waitRebootMsg bool) error {
	conn.SetDeadline(time.Now().Add(timeout))
	defer conn.SetDeadline(time.Time{})

	writer := bufio.NewWriter(conn)
	reader := bufio.NewReader(conn)

	// 发送 reboot 命令
	if _, err := writer.WriteString("reboot" + enterStr); err != nil {
		return fmt.Errorf("failed to send reboot command: %v", err)
	}
	writer.Flush()

	if waitRebootMsg {
		// 等待确认消息（不同设备可能有不同响应）
		_, err := readUntil(reader, "Rebooting", "System going down", "Restarting", "Broadcast message")
		if err != nil {
			return fmt.Errorf("did not get reboot confirmation: %v", err)
		}
		return nil
	}

	return nil
}

// readUntil 读取数据直到遇到任意一个匹配的字符串
func readUntil(reader *bufio.Reader, matches ...string) (string, error) {
	var buffer strings.Builder
	endTime := time.Now().Add(timeout)

	for {
		if time.Now().After(endTime) {
			return buffer.String(), fmt.Errorf("timeout waiting for: %v", matches)
		}

		b, err := reader.ReadByte()
		if err != nil {
			return buffer.String(), err
		}

		buffer.WriteByte(b)

		// 检查是否匹配任意目标字符串
		current := buffer.String()
		for _, match := range matches {
			if strings.HasSuffix(current, match) {
				log.Printf("匹配到当前字符串:%s\n", current) // 打印接收到的内容
				return current, nil
			}
		}
	}
}
