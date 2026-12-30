package ftp

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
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
	if err := t.conn.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	if err := t.writer.WriteLine(data); err != nil {
		return err
	}
	return nil
}

// ===================== 登录封装 =====================
func (t *TelnetClient) Login(username, password string) error {
	// 读取用户名提示
	_, err := t.readNamedUntil(timeout, "用户名提示", "login:", "Login:", "Username:", "username:")
	if err != nil {
		return fmt.Errorf("did not get username prompt: %v", err)
	}

	// 发送用户名
	if err := t.WriteLine(username); err != nil {
		return fmt.Errorf("写入用户名错误:%v", err)
	}

	// 读取密码提示
	_, err = t.readNamedUntil(timeout, "登录密码提示", "Password:", "password:")
	if err != nil {
		return fmt.Errorf("did not get password prompt: %v", err)
	}

	// 发送密码
	if err := t.WriteLine(password); err != nil {
		return fmt.Errorf("写入密码错误:%v", err)
	}

	// 检查命令提示符
	_, err = t.readNamedUntil(timeout, "登录后的命令提示符", "$ ", "# ", "> ", "% ")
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
		return "", fmt.Errorf("读取改密前密码状态失败: %w", err)
	}
	if err := t.sendCommand(fmt.Sprintf("passwd; echo %s", marker)); err != nil {
		return "", fmt.Errorf("passwd命令执行失败: %v", err)
	}

	prompt, err := t.readPasswordPrompt("输入新密码提示")
	if err != nil {
		return "", fmt.Errorf("未收到新密码提示；未提交新密码: %w", err)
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
	confirm, err := t.readPasswordPrompt("再次确认密码提示")
	if err != nil {
		return "", fmt.Errorf("未收到确认密码提示；状态未确认，请人工核对: %w", err)
	}
	if !strings.Contains(strings.ToLower(confirm), "retype") {
		return "", &PasswordRuleError{Rule: ParsePasswordRule(prompt + confirm)}
	}
	if err := t.WriteLine(password); err != nil {
		return "", fmt.Errorf("再次写入密码失败，状态未确认")
	}

	// 等待 passwd 执行结束
	_, err = t.readNamedUntil(timeout, "passwd执行完成标记", "\n"+marker)
	if err != nil {
		return "", fmt.Errorf("密码修改完成后未返回 marker: %v", err)
	}

	hash, err := t.GetShadowHash("root")
	if err != nil {
		return "", fmt.Errorf("读取改密后状态失败，结果未知: %w", err)
	}
	if hash == old {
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

	resp, err := t.readNamedUntil(timeout, "密码状态读取完成标记", "\n"+marker)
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
// PersistRootShadow atomically replaces the managed boot-script block. Never log cmd/response.
func (t *TelnetClient) PersistRootShadow(hash string) error {
	if hash == "" || !regexp.MustCompile(`^[A-Za-z0-9$./_=+-]+$`).MatchString(hash) {
		return fmt.Errorf("密码状态格式无效，未发送持久化命令")
	}
	// Keep unrelated startup commands, migrate legacy generated root sed lines,
	// and preserve the original inode/permissions with a same-directory temporary copy.
	cmd := fmt.Sprintf(`(
 f=/work/kbd8000_data/rc.kbd8000
 t="$f.pwd.$$"
 trap 'rm -f "$t"' EXIT
 test -f "$f" && cp -p "$f" "$t" &&
 awk '/^# BEGIN ANYTIME PASSWORD$/ {skip=1; next} /^# END ANYTIME PASSWORD$/ {skip=0; next} !skip && !/^sed -i .s#\^root:\[\^:\]\*:#root:.*:#. \/etc\/shadow$/ {print}' "$f" > "$t" &&
 cat >> "$t" << 'EOF'
# BEGIN ANYTIME PASSWORD
sed -i 's#^root:[^:]*:#root:%s:#' /etc/shadow
# END ANYTIME PASSWORD
EOF
 test $? -eq 0 && test -s "$t" && mv "$t" "$f"
); printf '\n__ANYTIME_PERSIST_RC__%%s\n' "$?"`, hash)
	if err := t.WriteLine(cmd); err != nil {
		return fmt.Errorf("发送持久化命令失败: %w", err)
	}
	response, err := t.readExpected(timeout, "持久化退出码完整行", func(text string) bool {
		return regexp.MustCompile(`\n__ANYTIME_PERSIST_RC__[0-9]+\r?\n`).MatchString(text)
	})
	if err != nil {
		return fmt.Errorf("等待持久化执行结果失败: %w", err)
	}

	m := regexp.MustCompile(`\n__ANYTIME_PERSIST_RC__([0-9]+)\r?\n`).FindStringSubmatch(response)
	if m[1] != "0" {
		return fmt.Errorf("设备持久化执行失败，退出码=%s", m[1])
	}
	return nil
}

// ===================== 发送命令 =====================
func (t *TelnetClient) sendCommand(cmd string) error {
	if err := t.WriteLine(cmd); err != nil {
		return err
	}

	return nil
}

// ===================== ReadUntil =====================
func (t *TelnetClient) ReadUntil(duration time.Duration, matches ...string) (string, error) {
	return t.readNamedUntil(duration, "命令完成标记或预期提示符", matches...)
}

func (t *TelnetClient) readNamedUntil(duration time.Duration, description string, matches ...string) (string, error) {
	return t.readExpected(duration, description, func(text string) bool {
		for _, match := range matches {
			if strings.Contains(text, match) {
				return true
			}
		}
		return false
	})
}

// One absolute deadline per stage; partial output never extends the deadline.
// Descriptions are static: never include raw responses, commands or passwords.
func (t *TelnetClient) readExpected(duration time.Duration, description string, ready func(string) bool) (string, error) {
	var result bytes.Buffer
	buf := make([]byte, 4096)
	deadline := time.Now().Add(duration)
	if err := t.conn.SetReadDeadline(deadline); err != nil {
		return "", fmt.Errorf("设置等待%s期限失败: %w", description, err)
	}
	for {
		n, err := t.reader.Read(buf)
		if n > 0 {
			result.Write(buf[:n])
			if result.Len() > 128*1024 {
				return "", fmt.Errorf("等待%s时设备响应超过限制", description)
			}
			if ready(result.String()) {
				return result.String(), nil
			}
		}
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return result.String(), fmt.Errorf("等待%s超时（最长%s）: %w", description, duration, err)
			}
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return result.String(), fmt.Errorf("等待%s失败: %w", description, err)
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
	if n == 0 {
		return 0, err
	}
	readErr := err

	clean := make([]byte, 0, n)
	i := 0
	for i < n {
		b := r.buf[i]
		if b == IAC && i+2 < n {
			cmd := r.buf[i+1]
			opt := r.buf[i+2]

			// 简单回应 Telnet 协商
			if err := r.conn.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
				return 0, fmt.Errorf("设置Telnet协商写入期限失败: %w", err)
			}
			var reply []byte
			switch cmd {
			case DO:
				reply = []byte{IAC, WONT, opt}
			case DONT:
				reply = []byte{IAC, WONT, opt}
			case WILL:
				reply = []byte{IAC, DONT, opt}
			case WONT:
				reply = []byte{IAC, DONT, opt}
			}
			if len(reply) > 0 {
				if _, err := r.conn.Write(reply); err != nil {
					return 0, fmt.Errorf("发送Telnet协商响应失败: %w", err)
				}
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
		return copy(p, clean), readErr
	}

	return copy(p, utf8Data), readErr
}
