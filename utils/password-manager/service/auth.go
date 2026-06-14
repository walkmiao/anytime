package service

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const mockBootstrapPassword = "jianxinOnline@123"

func ExpectedAuthPassword(now time.Time) string {
	local := now.In(time.Local)
	sum := local.Hour() + local.Minute()
	return fmt.Sprintf("mock%d@123", sum)
}

func ValidateAuthPassword(provided string) error {
	if strings.TrimSpace(provided) == "" {
		return errors.New("鉴定密码不能为空")
	}
	if strings.TrimSpace(provided) != ExpectedAuthPassword(time.Now()) {
		return errors.New("鉴定密码错误")
	}
	return nil
}

func ValidateMockBootstrapPassword(provided string) error {
	if strings.TrimSpace(provided) == "" {
		return errors.New("一级密码不能为空")
	}
	if strings.TrimSpace(provided) != mockBootstrapPassword {
		return errors.New("一级密码错误")
	}
	return nil
}
