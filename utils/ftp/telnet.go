package ftp

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// Telnet 协商命令
const (
	IAC  = 255
	DONT = 254
	DO   = 253
	WONT = 252
	WILL = 251
)
const (
	marker = "__END__"
)

// 默认超时
const timeout = 10 * time.Second

var (
	defaultTelnetPortMu sync.RWMutex
	defaultTelnetPort   string
)

type TelnetClient struct {
	conn   net.Conn
	reader *bufioReader
	writer *bufioWriter
}

// 关闭连接
func (t *TelnetClient) Close() {
	t.conn.Close()
}

// 创建 TelnetClient
func NewTelnetClient(host, port string) (*TelnetClient, error) {
	if port == "" {
		port = DefaultTelnetPort()
	}
	address := net.JoinHostPort(host, port)
	conn, err := net.DialTimeout("tcp", address, timeout)
	if err != nil {
		return nil, fmt.Errorf("connection error: %w", err)
	}

	return &TelnetClient{
		conn:   conn,
		reader: newBufioReader(conn),
		writer: newBufioWriter(conn),
	}, nil
}

// ===================== 写入封装 =====================
func (t *TelnetClient) WriteLine(data string) error {
	if err := t.writer.WriteLine(data); err != nil {
		return err
	}
	return nil
}

// ===================== 登录封装 =====================
func (t *TelnetClient) Login(username, password string) error {
	// 读取用户名提示
	_, err := t.ReadUntil(10*time.Second, "login:", "Login:", "Username:", "username:")
	if err != nil {
		return fmt.Errorf("did not get username prompt: %v", err)
	}

	// 发送用户名
	if err := t.WriteLine(username); err != nil {
		return fmt.Errorf("写入用户名错误:%v", err)
	}

	// 读取密码提示
	_, err = t.ReadUntil(10*time.Second, "Password:", "password:")
	if err != nil {
		return fmt.Errorf("did not get password prompt: %v", err)
	}

	// 发送密码
	if err := t.WriteLine(password); err != nil {
		return fmt.Errorf("写入密码错误:%v", err)
	}

	// 检查命令提示符
	_, err = t.ReadUntil(10*time.Second, "$ ", "# ", "> ", "% ")
	if err != nil {
		return fmt.Errorf("did not get command prompt: %v", err)
	}

	return nil
}

// ===================== 重启封装 =====================
func (t *TelnetClient) Reboot() error {
	// 根据设备实际命令修改
	err := t.sendCommand("reboot")
	if err != nil {
		return fmt.Errorf("send reboot command failed: %w", err)
	}
	return nil
}

// ===================== 更改密码并获取shadow字符串 =====================
func (t *TelnetClient) ChangePasswd(password string) (string, error) {
	old, err := t.GetShadowHash("root")
	if err != nil {
		return "", fmt.Errorf("读取改密前密码状态失败")
	}
	if err := t.sendCommand(fmt.Sprintf("passwd; echo %s", marker)); err != nil {
		return "", fmt.Errorf("passwd命令执行失败: %v", err)
	}

	prompt, err := t.readPasswordPrompt()
	if err != nil {
		return "", fmt.Errorf("未收到新密码提示；未提交新密码")
	}
	if err := ParsePasswordRule(prompt).Check(password); err != nil {
		return "", err
	}
	if strings.Contains(prompt, "# ") {
		return "", fmt.Errorf("设备未进入 passwd 改密交互")
	}
	if err := t.WriteLine(password); err != nil {
		return "", fmt.Errorf("写入新密码失败，状态未确认")
	}
	confirm, err := t.readPasswordPrompt()
	if err != nil {
		return "", fmt.Errorf("未收到确认密码提示；状态未确认，请人工核对")
	}
	if !strings.Contains(strings.ToLower(confirm), "retype") {
		return "", &PasswordRuleError{Rule: ParsePasswordRule(prompt + confirm)}
	}
	if err := t.WriteLine(password); err != nil {
		return "", fmt.Errorf("再次写入密码失败，状态未确认")
	}

	// 等待 passwd 执行结束
	_, err = t.ReadUntil(10*time.Second, "\n"+marker)
	if err != nil {
		return "", fmt.Errorf("密码修改完成后未返回 marker: %v", err)
	}

	hash, err := t.GetShadowHash("root")
	if err != nil || hash == old {
		return "", fmt.Errorf("新密码状态未确认，请核对设备；不要直接重试")
	}
	return hash, nil
}

// ===================== 获取shadow字符串 =====================
func (t *TelnetClient) GetShadowHash(username string) (string, error) {
	// grep 后追加 marker
	cmd := fmt.Sprintf("grep '^%s:' /etc/shadow; echo %s", username, marker)
	if err := t.sendCommand(cmd); err != nil {
		return "", err
	}

	resp, err := t.ReadUntil(5*time.Second, "\n"+marker)
	if err != nil {
		return "", err
	}

	for _, line := range strings.Split(resp, "\n") {
		line = strings.ReplaceAll(line, "\x00", "")
		line = strings.TrimRight(line, "\r\n") // 只去掉换行，不删除中间字符

		if strings.HasPrefix(line, username+":") {
			fields := strings.Split(line, ":")
			if len(fields) < 2 {
				return "", fmt.Errorf("invalid shadow format")
			}
			return fields[1], nil
		}
	}

	return "", fmt.Errorf("shadow entry not found")
}

// ===================== shadow字符串写入文件 =====================
func (t *TelnetClient) PersistRootShadow(hash string) error {
	cmd := fmt.Sprintf(`
cat << 'EOF' >> /work/kbd8000_data/rc.kbd8000
sed -i 's#^root:[^:]*:#root:%s:#' /etc/shadow
EOF
`, hash)

	return t.sendCommand(cmd)
}

// ===================== 发送命令 =====================
func (t *TelnetClient) sendCommand(cmd string) error {
	if err := t.WriteLine(cmd); err != nil {
		return err
	}

	// 给设备一点时间响应
	time.Sleep(1 * time.Second)
	return nil
}

// ===================== ReadUntil =====================
func (t *TelnetClient) ReadUntil(timeoutDuration time.Duration, matches ...string) (string, error) {
	var result bytes.Buffer
	buf := make([]byte, 1024)
	deadline := time.Now().Add(timeoutDuration)

	for {
		if time.Now().After(deadline) {
			return result.String(), fmt.Errorf("read timeout")
		}

		_ = t.conn.SetReadDeadline(deadline)
		n, err := t.reader.Read(buf)
		if err != nil {
			if err == io.EOF {
				return result.String(), io.ErrUnexpectedEOF
			}
			return result.String(), err
		}

		if n > 0 {
			utf8Data := buf[:n]
			result.Write(utf8Data)
			if result.Len() > 128*1024 {
				return "", fmt.Errorf("设备响应超过限制")
			}
			resp := result.String()

			for _, match := range matches {
				if strings.Contains(resp, match) {
					return resp, nil
				}
			}
		} else {
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func DefaultTelnetPort() string {
	defaultTelnetPortMu.RLock()
	override := defaultTelnetPort
	defaultTelnetPortMu.RUnlock()
	if override != "" {
		return override
	}
	if port := os.Getenv("TELNET_PORT"); port != "" {
		return port
	}
	return "23"
}

func SetDefaultTelnetPort(port string) {
	defaultTelnetPortMu.Lock()
	defaultTelnetPort = port
	defaultTelnetPortMu.Unlock()
}

func ClearDefaultTelnetPort() {
	SetDefaultTelnetPort("")
}

// ===================== 内部封装 =====================

// bufioWriter 封装，自动 GBK 编码 + flush
type bufioWriter struct {
	writer *net.Conn
}

func newBufioWriter(conn net.Conn) *bufioWriter {
	return &bufioWriter{writer: &conn}
}

func (w *bufioWriter) WriteLine(data string) error {
	gbkData, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(data + "\n"))
	if err != nil {
		return err
	}
	_, err = (*w.writer).Write(gbkData)
	return err
}

// bufioReader 封装，自动处理 Telnet 协商 + GBK 解码
type bufioReader struct {
	conn net.Conn
	buf  []byte
}

func newBufioReader(conn net.Conn) *bufioReader {
	return &bufioReader{conn: conn, buf: make([]byte, 1024)}
}

func (r *bufioReader) Read(p []byte) (int, error) {
	n, err := r.conn.Read(r.buf)
	if err != nil {
		return 0, err
	}

	clean := make([]byte, 0, n)
	i := 0
	for i < n {
		b := r.buf[i]
		if b == IAC && i+2 < n {
			cmd := r.buf[i+1]
			opt := r.buf[i+2]

			// 简单回应 Telnet 协商
			switch cmd {
			case DO:
				r.conn.Write([]byte{IAC, WONT, opt})
			case DONT:
				r.conn.Write([]byte{IAC, WONT, opt})
			case WILL:
				r.conn.Write([]byte{IAC, DONT, opt})
			case WONT:
				r.conn.Write([]byte{IAC, DONT, opt})
			}
			i += 3
			continue
		}
		clean = append(clean, b)
		i++
	}

	// GBK -> UTF8
	utf8Data, err := simplifiedchinese.GBK.NewDecoder().Bytes(clean)
	if err != nil {
		copy(p, clean)
		return len(clean), nil
	}

	copy(p, utf8Data)
	return len(utf8Data), nil
}
