package ftp

import (
	"bufio"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
	"io"
	"log"
	"net"
	"strings"
	"time"
)

const (
	timeout = 10 * time.Second
)

type TelnetClient struct {
	conn   net.Conn
	reader *transform.Reader
	writer *transform.Writer
}

func (t *TelnetClient) Close() {
	t.conn.Close()
}

func NewTelnetClient(host, port string) (*TelnetClient, error) {
	address := net.JoinHostPort(host, port)
	conn, err := net.DialTimeout("tcp", address, timeout)
	if err != nil {
		return nil, fmt.Errorf("connection error: %w", err)
	}

	return &TelnetClient{
		conn:   conn,
		reader: transform.NewReader(bufio.NewReader(conn), simplifiedchinese.GBK.NewDecoder()),
		writer: transform.NewWriter(bufio.NewWriter(conn), simplifiedchinese.GBK.NewEncoder()),
	}, nil
}
func (t *TelnetClient) LoginAndReboot() error {
	// 登录
	if err := t.Login("root", "root"); err != nil {
		return fmt.Errorf("Login failed:%v\n", err)
	}

	log.Println("Login successful,  will sending reboot command...")

	// 发送 reboot 命令
	if err := t.sendCommand("reboot"); err != nil {
		fmt.Printf("send reboot command failed:%v\n", err)
		return err
	}

	log.Println("Reboot command sent successfully")
	return nil
}

func (t *TelnetClient) WriteLine(data string) error {
	if Cfg.Reboot.LineEnd == "" {
		Cfg.Reboot.LineEnd = "\n"
		fmt.Printf("自动设置当前换行符:%v\n", "\n")
	}
	if _, err := t.writer.Write([]byte(data + Cfg.Reboot.LineEnd)); err != nil {
		return fmt.Errorf("conn write data err:%v", err)
	}
	return nil
}

func (t *TelnetClient) Login(username, password string) error {

	// 读取直到出现登录提示
	_, err := t.ReadUntil("login:", "Login:", "Username:", "username:")
	if err != nil {
		return fmt.Errorf("did not get username prompt: %v", err)
	}

	// 发送用户名

	if err = t.WriteLine(username); err != nil {
		return fmt.Errorf("写入用户名错误:%v", err)
	}

	// 读取直到出现密码提示
	_, err = t.ReadUntil("Password:", "password:")
	if err != nil {
		return fmt.Errorf("did not get password prompt: %v", err)
	}

	// 发送密码
	if err = t.WriteLine(password); err != nil {
		return fmt.Errorf("写入用户名错误:%v", err)
	}

	// 检查登录是否成功（等待命令提示符）
	_, err = t.ReadUntil("$ ", "# ", "> ", "% ")
	if err != nil {
		return fmt.Errorf("did not get command prompt: %v", err)
	}

	return nil
}
func (t *TelnetClient) sendCommand(cmd string) error {
	// 发送命令
	if err := t.WriteLine(cmd); err != nil {
		return err
	}

	// 等待命令响应
	time.Sleep(1 * time.Second) // 给设备一些时间响应

	//// 检查连接是否关闭（reboot 通常会断开连接）
	//_, err := t.reader.Peek(1)
	//if err != nil {
	//	// 预期中的错误，因为设备正在重启
	//	return nil
	//}

	return nil
}

// ReadUntil 读取数据直到遇到任意一个匹配的字符串
func (t *TelnetClient) ReadUntil(matches ...string) (string, error) {
	endTime := time.Now().Add(timeout)
	t.conn.SetDeadline(endTime)
	defer t.conn.SetReadDeadline(time.Time{})
	buf := make([]byte, 1024)
	for {
		i, err := t.reader.Read(buf)
		if err != nil {
			if err == io.EOF {
				log.Printf("数据已经读完!\n")
				return "", nil
			}
			return "", err
		}
		response := buf[:i]
		//line, err := t.reader.ReadBytes(Cfg.Reboot.LineEnd)
		//if err != nil {
		//	return "", err
		//}
		log.Printf("读取到的line:%s\n", string(response))

		// 检查是否匹配任意目标字符串
		for _, match := range matches {
			if strings.Contains(string(response), match) {
				log.Printf("匹配到当前字符串:%s\n", match) // 打印接收到的内容
				return string(response), nil
			}
		}
	}
}
