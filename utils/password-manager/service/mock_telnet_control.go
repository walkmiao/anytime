package service

import (
	"fmt"
	"net"
	"strings"
	"sync"

	"anytime/utils/ftp"
)

type MockTelnetStatus struct {
	Running    bool   `json:"running"`
	Addr       string `json:"addr"`
	TelnetPort string `json:"telnetPort"`
}

type MockTelnetControlService struct {
	mu     sync.Mutex
	server *ftp.MockTelnetServer
	addr   string
	port   string
}

func NewMockTelnetControlService() *MockTelnetControlService {
	return &MockTelnetControlService{}
}

func (s *MockTelnetControlService) Start(addr string) (*MockTelnetStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.server != nil {
		return s.statusLocked(), nil
	}
	if addr == "" {
		addr = "127.0.0.1:0"
	}

	server, err := ftp.StartMockTelnetServer(addr)
	if err != nil {
		return nil, err
	}

	_, port, err := net.SplitHostPort(server.Addr())
	if err != nil {
		_ = server.Close()
		return nil, fmt.Errorf("解析 mock telnet 地址失败: %w", err)
	}

	s.server = server
	s.addr = server.Addr()
	s.port = port
	ftp.SetDefaultTelnetPort(port)

	return s.statusLocked(), nil
}

func (s *MockTelnetControlService) Stop() (*MockTelnetStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.server == nil {
		return s.statusLocked(), nil
	}

	server := s.server
	s.server = nil
	s.addr = ""
	s.port = ""
	ftp.ClearDefaultTelnetPort()

	if err := server.Close(); err != nil {
		return nil, err
	}
	return s.statusLocked(), nil
}

func (s *MockTelnetControlService) Status() *MockTelnetStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.statusLocked()
}

func (s *MockTelnetControlService) statusLocked() *MockTelnetStatus {
	return &MockTelnetStatus{
		Running:    s.server != nil,
		Addr:       s.addr,
		TelnetPort: s.port,
	}
}

func (s *MockTelnetControlService) NormalizeTargetIP() string {
	return "127.0.0.1"
}

func IsLocalMockDeviceIP(ip string) bool {
	return strings.TrimSpace(ip) == "127.0.0.1"
}
