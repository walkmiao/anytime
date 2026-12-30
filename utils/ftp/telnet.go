package ftp

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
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
	conn          net.Conn
	reader        *bufioReader
	writer        *bufioWriter
	loginUsername string
	shellChecked  bool
	waitDuration  time.Duration // test override; production defaults to timeout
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

// ErrLoginAuthentication identifies explicit credential rejection, not network failures.
var ErrLoginAuthentication = errors.New("登录认证失败：请核对设备当前账号密码")

// Login prompts are case-insensitive; credentials are sent unchanged.
var loginNamePrompt = regexp.MustCompile(`(?i)(?:login|username)\s*[:：]`)
var loginPasswordPrompt = regexp.MustCompile(`(?i)password\s*[:：]`)
var loginDenied = regexp.MustCompile(`(?i)(?:login incorrect|authentication fail(?:ed|ure)|access denied|invalid (?:password|credentials)|login failed)`)
var terminalEscape = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

func loginText(text string) string {
	return terminalEscape.ReplaceAllString(normalizeLines(text), "")
}

func shellPromptReady(text string) bool {
	text = strings.TrimSpace(loginText(text))
	if i := strings.LastIndex(text, "\n"); i >= 0 {
		text = strings.TrimSpace(text[i+1:])
	}
	// Require the terminal symbol at the end of the last nonempty line.
	return text != "" && strings.ContainsRune("#$>%", rune(text[len(text)-1]))
}

func (t *TelnetClient) Login(username, password string) error {
	t.loginUsername = username
	_, err := t.readExpected(timeout, "用户名提示", func(text string) bool { return loginNamePrompt.MatchString(loginText(text)) })
	if err != nil {
		return fmt.Errorf("未收到用户名提示: %w", err)
	}
	if err := t.WriteLine(username); err != nil {
		return fmt.Errorf("写入用户名失败: %w", err)
	}
	response, err := t.readExpected(timeout, "登录密码提示", func(text string) bool {
		text = loginText(text)
		return loginPasswordPrompt.MatchString(text) || loginDenied.MatchString(text) || loginNamePrompt.MatchString(text)
	})
	if err != nil {
		return fmt.Errorf("未收到登录密码提示: %w", err)
	}
	if loginDenied.MatchString(loginText(response)) || loginNamePrompt.MatchString(loginText(response)) {
		return fmt.Errorf("设备拒绝登录账号，未提交密码: %w", ErrLoginAuthentication)
	}
	if err := t.WriteLine(password); err != nil {
		return fmt.Errorf("写入登录密码失败: %w", err)
	}
	response, err = t.readExpected(timeout, "登录后的命令提示符（末行以#等符号结尾）", func(text string) bool {
		text = loginText(text)
		return loginDenied.MatchString(text) || loginNamePrompt.MatchString(text) || loginPasswordPrompt.MatchString(text) || shellPromptReady(text)
	})
	if err != nil {
		return fmt.Errorf("未确认登录完成: %w", err)
	}
	text := loginText(response)
	if loginDenied.MatchString(text) || loginNamePrompt.MatchString(text) || loginPasswordPrompt.MatchString(text) {
		return ErrLoginAuthentication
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
	if err := t.sendCommand("passwd"); err != nil {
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
	if !passwordConfirmPrompt.MatchString(loginText(confirm)) {
		return "", &PasswordRuleError{Rule: ParsePasswordRule(prompt + confirm)}
	}
	if err := t.WriteLine(password); err != nil {
		return "", fmt.Errorf("再次写入密码失败，状态未确认")
	}

	// Wait for the device's explicit result, never replay the mutation.
	result, err := t.readExpected(timeout, "passwd执行结果或返回shell提示符", func(text string) bool {
		text = loginText(text)
		return passwordChangeSuccess.MatchString(text) || passwordChangeFailure.MatchString(text) || shellPromptReady(text)
	})
	if err != nil {
		// The old session may still be inside passwd. Never send a query there.
		hash, checkErr := t.readShadowOnNewConnection(password)
		if checkErr == nil && hash != old {
			return hash, nil
		}
		return "", fmt.Errorf("已提交两次密码，改密结果未知，未自动重试；独立连接状态核对未确认变化: %w", err)
	}
	if passwordChangeFailure.MatchString(result) {
		return "", fmt.Errorf("设备返回passwd失败，密码状态未确认，请核对设备")
	}
	confirmed := passwordChangeSuccess.MatchString(loginText(result))
	hash, err := t.GetShadowHash("root")
	if err != nil {
		if confirmed {
			return "", &PasswordChangedStateError{Err: err}
		}
		return "", fmt.Errorf("读取改密后状态失败，结果未知: %w", err)
	}
	if hash == old && !confirmed {
		return "", fmt.Errorf("新密码状态未确认，请核对设备；不要直接重试")
	}

	return hash, nil
}

// PasswordChangedStateError preserves confirmed mutation when persistence data is unavailable.
type PasswordChangedStateError struct{ Err error }

func (e *PasswordChangedStateError) Error() string {
	return "设备已报告改密成功，但读取持久化状态失败，未重启: " + e.Err.Error()
}
func (e *PasswordChangedStateError) Unwrap() error { return e.Err }

func (t *TelnetClient) readShadowOnNewConnection(password string) (string, error) {
	if t.loginUsername == "" {
		return "", fmt.Errorf("没有已登录账号，无法独立核对")
	}
	host, port, err := net.SplitHostPort(t.conn.RemoteAddr().String())
	if err != nil {
		return "", err
	}
	c, err := NewTelnetClient(host, port)
	if err != nil {
		return "", err
	}
	defer c.Close()
	if err := c.Login(t.loginUsername, password); err != nil {
		return "", err
	}
	return c.GetShadowHash("root")
}

// ===================== 获取shadow字符串 =====================
func (t *TelnetClient) GetShadowHash(username string) (string, error) {
	if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`).MatchString(username) {
		return "", fmt.Errorf("无效账号名称")
	}
	duration := t.waitDuration
	if duration <= 0 {
		duration = timeout
	}
	var resp string
	var err error
	fallbackRead := false
	// A fresh marker per probe/query prevents a late response satisfying a retry.
	for attempt := 0; attempt < 2; attempt++ {
		if !t.shellChecked {
			probe := freshMarker()
			// Split the literal so terminal command echo cannot satisfy the probe.
			if err = t.WriteLine("echo '" + probe[:12] + "'" + "'" + probe[12:] + "'"); err != nil {
				return "", err
			}
			_, err = t.readExpected(duration, "shell探测独立标记行", func(text string) bool { return hasMarkerLine(text, probe) })
			if err != nil {
				slog.Warn("telnet readonly probe failed", "attempt", attempt+1, "error", err)
				if attempt == 0 && isReadTimeout(err) {
					t.setCRLF()
					continue
				}
				return "", fmt.Errorf("登录后shell探测失败（可能非shell、命令未提交或响应格式不兼容）；未自动重放改密: %w", err)
			}
			t.shellChecked = true
		}
		end := freshMarker()
		command := fmt.Sprintf("grep '^%s:' /etc/shadow; echo '%s'", username, end)
		if attempt == 1 {
			command = fmt.Sprintf("grep '^%s:' /etc/shadow\necho '%s'", username, end)
		}
		if fallbackRead {
			// Read-only fallback avoids grep/quoting differences on embedded shells.
			command = fmt.Sprintf("cat /etc/shadow\necho '%s'", end)
		}
		if err = t.WriteLine(command); err != nil {
			return "", err
		}
		resp, err = t.readExpected(duration, "密码状态读取完成标记", func(text string) bool { return hasMarkerLine(text, end) })
		if err == nil {
			if hash, ok := parseShadowState(resp, username); ok {
				return hash, nil
			}
			category := shadowReadCategory(resp)
			slog.Warn("telnet readonly state missing", "attempt", attempt+1,
				"response_bytes", len(resp), "line_count", len(strings.Split(normalizeLines(resp), "\n")),
				"has_terminal_escape", terminalEscape.MatchString(resp), "category", category)
			if attempt == 0 && category != "permission_denied" && category != "file_missing" {
				fallbackRead = true
				continue
			}
			break
		}
		slog.Warn("telnet readonly query failed", "attempt", attempt+1, "response_bytes", len(resp), "has_cr", strings.Contains(resp, "\r"), "has_lf", strings.Contains(resp, "\n"), "error", err)
		if attempt == 0 && isReadTimeout(err) {
			t.setCRLF()
			t.shellChecked = false
			continue
		}
		return "", fmt.Errorf("密码状态只读查询失败（已尝试兼容模式；未重放改密）: %w", err)
	}

	lower := strings.ToLower(resp)
	if strings.Contains(lower, "permission denied") {
		return "", fmt.Errorf("密码状态读取被设备拒绝：当前账号无读取权限")
	}
	if strings.Contains(lower, "no such file") {
		return "", fmt.Errorf("设备不存在密码状态文件 /etc/shadow")
	}
	if strings.Contains(lower, "not found") || strings.Contains(lower, "unknown command") {
		return "", fmt.Errorf("设备不支持密码状态读取命令，未取得账号状态")
	}
	return "", fmt.Errorf("设备已返回完成标记，但未找到目标账号的密码状态（只读兼容查询仍未取得有效账号行）")
}

// parseShadowState accepts presentation differences, never command echoes or partial records.
func parseShadowState(response, username string) (string, bool) {
	for _, line := range strings.Split(loginText(response), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, username+":") {
			// Some consoles attach command output to the prompt without a newline.
			i := strings.Index(line, username+":")
			if i < 0 {
				continue
			}
			prefix := strings.TrimSpace(line[:i])
			if prefix == "" || !strings.ContainsRune("#$>%", rune(prefix[len(prefix)-1])) {
				continue
			}
			line = line[i:]
		}
		fields := strings.Split(line, ":")
		if len(fields) >= 3 && fields[0] == username {
			return fields[1], true
		}
	}
	return "", false
}

func shadowReadCategory(response string) string {
	lower := strings.ToLower(loginText(response))
	switch {
	case strings.Contains(lower, "permission denied"):
		return "permission_denied"
	case strings.Contains(lower, "no such file"):
		return "file_missing"
	case strings.Contains(lower, "not found"), strings.Contains(lower, "unknown command"):
		return "command_unsupported"
	default:
		return "account_line_missing_or_incompatible"
	}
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
	ending string
}

func newBufioWriter(conn net.Conn) *bufioWriter {
	return &bufioWriter{writer: &conn}
}

func (w *bufioWriter) WriteLine(data string) error {
	gbkData, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(strings.ReplaceAll(data, "\n", w.lineEnd()) + w.lineEnd()))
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

func (w *bufioWriter) lineEnd() string {
	if w.ending != "" {
		return w.ending
	}
	return "\n"
}
func (t *TelnetClient) setCRLF() { t.writer.ending = "\r\n" }
func freshMarker() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return "__ANYTIME_" + hex.EncodeToString(b[:]) + "__"
}
func normalizeLines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(s, "\x00", ""), "\r\n", "\n"), "\r", "\n")
}
func hasMarkerLine(s, marker string) bool {
	lines := strings.Split(normalizeLines(s), "\n")
	for _, line := range lines[:len(lines)-1] {
		if strings.TrimSpace(line) == marker {
			return true
		}
	}
	return false
}
func isReadTimeout(err error) bool { var ne net.Error; return errors.As(err, &ne) && ne.Timeout() }
