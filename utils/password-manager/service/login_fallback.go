package service

import (
	"anytime/utils/ftp"
	"errors"
	"fmt"
)

// Only pre-mutation login uses fallback. Verification must use the new password alone.
func loginWithFallback(host, port, username, configured string) (*ftp.TelnetClient, string, error) {
	seen := make(map[string]bool)
	for _, candidate := range []string{configured, "root", BuiltinPassword} {
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		client, err := ftp.NewTelnetClient(host, port)
		if err != nil {
			return nil, "", err
		}
		err = client.Login(username, candidate)
		if err == nil {
			return client, candidate, nil
		}
		client.Close()
		if !errors.Is(err, ftp.ErrLoginAuthentication) {
			return nil, "", err
		}
	}
	return nil, "", fmt.Errorf("配置密码及备用密码均认证失败，密码不对，请核对设备当前账号密码: %w", ftp.ErrLoginAuthentication)
}
