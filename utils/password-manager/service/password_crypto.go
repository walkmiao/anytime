package service

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const encryptedPasswordPrefix = "enc:v1:"

func isEncryptedPassword(value string) bool {
	return strings.HasPrefix(value, encryptedPasswordPrefix)
}

func passwordKeyFilePath() string {
	if v := strings.TrimSpace(os.Getenv("PASSWORD_MANAGER_KEY_FILE")); v != "" {
		return v
	}
	return filepath.Join("./data", "password.key")
}

func loadPasswordKey() ([]byte, error) {
	keyPath := passwordKeyFilePath()
	data, err := os.ReadFile(keyPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		return nil, fmt.Errorf("读取密码密钥失败: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("密码密钥长度不正确: %d", len(key))
	}
	return key, nil
}

func loadOrCreatePasswordKey() ([]byte, error) {
	keyPath := passwordKeyFilePath()
	key, err := loadPasswordKey()
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	newKey := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, newKey); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(keyPath), 0755); err != nil {
		return nil, err
	}
	encoded := base64.StdEncoding.EncodeToString(newKey)
	if err := os.WriteFile(keyPath, []byte(encoded), 0600); err != nil {
		return nil, err
	}
	return newKey, nil
}

func encryptPasswordValue(value string) (string, error) {
	if value == "" || isEncryptedPassword(value) {
		return value, nil
	}

	key, err := loadOrCreatePasswordKey()
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	ciphertext := gcm.Seal(nil, nonce, []byte(value), nil)
	blob := append(nonce, ciphertext...)
	return encryptedPasswordPrefix + base64.StdEncoding.EncodeToString(blob), nil
}

func decryptPasswordValue(value string) (string, error) {
	if value == "" || !isEncryptedPassword(value) {
		return value, nil
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, encryptedPasswordPrefix))
	if err != nil {
		return "", fmt.Errorf("解析密码密文失败: %w", err)
	}

	key, err := loadPasswordKey()
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("密码密文长度不正确")
	}

	nonce := raw[:gcm.NonceSize()]
	ciphertext := raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("解密密码失败: %w", err)
	}
	return string(plain), nil
}
