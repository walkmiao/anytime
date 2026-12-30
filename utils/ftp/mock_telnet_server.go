package ftp

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
)

type MockTelnetServer struct {
	ln net.Listener

	mu                    sync.Mutex
	username              string
	password              string
	shadowHash            string
	version               int
	persistExitCode       int
	disconnectAfterChange bool

	closed chan struct{}
	wg     sync.WaitGroup
}

func StartMockTelnetServer(addr string) (*MockTelnetServer, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}

	srv := &MockTelnetServer{
		ln:         ln,
		username:   "root",
		password:   "root",
		shadowHash: "mock-shadow-root-v1",
		version:    1,
		closed:     make(chan struct{}),
	}

	srv.wg.Add(1)
	go srv.acceptLoop()

	return srv, nil
}

// SetFaults configures deterministic integration-test faults.
func (s *MockTelnetServer) SetFaults(persistExitCode int, disconnectAfterChange bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.persistExitCode = persistExitCode
	s.disconnectAfterChange = disconnectAfterChange
}

func (s *MockTelnetServer) Addr() string {
	if s == nil || s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

func (s *MockTelnetServer) Close() error {
	select {
	case <-s.closed:
	default:
		close(s.closed)
	}

	var err error
	if s.ln != nil {
		err = s.ln.Close()
	}
	s.wg.Wait()
	return err
}

func (s *MockTelnetServer) acceptLoop() {
	defer s.wg.Done()

	for {
		conn, err := s.ln.Accept()
		if err != nil {
			select {
			case <-s.closed:
				return
			default:
				return
			}
		}

		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			s.handleConn(c)
		}(conn)
	}
}

func (s *MockTelnetServer) handleConn(conn net.Conn) {
	defer conn.Close()

	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)

	write := func(text string) error {
		if _, err := writer.WriteString(text); err != nil {
			return err
		}
		return writer.Flush()
	}
	readLine := func() (string, error) {
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}

	if err := write("login:"); err != nil {
		return
	}

	username, err := readLine()
	if err != nil {
		return
	}

	if err := write("Password:"); err != nil {
		return
	}

	password, err := readLine()
	if err != nil {
		return
	}

	s.mu.Lock()
	loginOK := username == s.username && password == s.password
	s.mu.Unlock()

	if !loginOK {
		_ = write("Login incorrect\r\n")
		return
	}

	if err := write("# "); err != nil {
		return
	}

	for {
		line, err := readLine()
		if err != nil {
			return
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		switch {
		case strings.HasPrefix(line, "echo '__ANYTIME_"):
			value := strings.ReplaceAll(strings.TrimPrefix(line, "echo "), "'", "")
			if err := write("\r\n" + value + "\r\n# "); err != nil {
				return
			}
		case strings.HasPrefix(line, "passwd"):
			if err := s.handlePasswd(reader, write); err != nil {
				return
			}
		case strings.HasPrefix(line, "grep '^root:' /etc/shadow"):
			s.mu.Lock()
			hash := s.shadowHash
			s.mu.Unlock()
			end := "__END__"
			if i := strings.Index(line, "; echo '"); i >= 0 {
				end = strings.TrimSuffix(line[i+8:], "'")
			}
			if err := write(fmt.Sprintf("root:%s:19000:0:99999:7:::\r\n%s\r\n# ", hash, end)); err != nil {
				return
			}
		case line == "(":
			for {
				command, e := readMockLine(reader)
				if e != nil {
					return
				}
				if strings.Contains(command, "__ANYTIME_PERSIST_RC__") {
					break
				}
			}
			s.mu.Lock()
			code := s.persistExitCode
			s.mu.Unlock()
			if err := write(fmt.Sprintf("\r\n__ANYTIME_PERSIST_RC__%d\r\n# ", code)); err != nil {
				return
			}
		case strings.HasPrefix(line, "cat << 'EOF'"):
			if err := s.handleShadowPersist(reader, write); err != nil {
				return
			}
		case line == "reboot":
			_ = write("rebooting\r\n")
			return
		default:
			if err := write("ok\r\n# "); err != nil {
				return
			}
		}
	}
}

func (s *MockTelnetServer) handlePasswd(reader *bufio.Reader, write func(string) error) error {
	if err := write("New password:"); err != nil {
		return err
	}

	newPassword, err := readMockLine(reader)
	if err != nil {
		return err
	}

	if err := write("Re-enter new password:"); err != nil {
		return err
	}

	retypePassword, err := readMockLine(reader)
	if err != nil {
		return err
	}

	if newPassword != retypePassword {
		return write("passwd: Authentication token manipulation error\r\n# ")
	}

	s.mu.Lock()
	s.password = newPassword
	s.version++
	s.shadowHash = fmt.Sprintf("mock-shadow-%s-v%d", sanitizeMockPassword(newPassword), s.version)
	drop := s.disconnectAfterChange
	s.mu.Unlock()
	if drop {
		return fmt.Errorf("mock disconnected after mutation")
	}

	return write("Password changed\r\n# ")
}

func (s *MockTelnetServer) handleShadowPersist(reader *bufio.Reader, write func(string) error) error {
	var nextHash string

	for {
		line, err := readMockLine(reader)
		if err != nil {
			return err
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == "EOF" {
			break
		}

		if hash, ok := parseShadowHashFromSed(trimmed); ok {
			nextHash = hash
		}
	}

	if nextHash != "" {
		s.mu.Lock()
		s.shadowHash = nextHash
		s.mu.Unlock()
	}

	return write("ok\r\n# ")
}

func readMockLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func parseShadowHashFromSed(line string) (string, bool) {
	start := strings.Index(line, "root:")
	if start < 0 {
		return "", false
	}
	start += len("root:")
	end := strings.Index(line[start:], ":#")
	if end < 0 {
		end = strings.Index(line[start:], ":")
	}
	if end < 0 {
		return "", false
	}

	hash := line[start : start+end]
	hash = strings.TrimSpace(hash)
	if hash == "" {
		return "", false
	}
	return hash, true
}

func sanitizeMockPassword(password string) string {
	if password == "" {
		return "empty"
	}

	replacer := strings.NewReplacer(" ", "_", "\t", "_", "\n", "_", "\r", "_", ":", "_", "/", "_")
	return replacer.Replace(password)
}
