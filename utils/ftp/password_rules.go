package ftp

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// PasswordRule contains only parsed policy facts, never raw device output.
type PasswordRule struct {
	Min   int  `json:"min,omitempty"`
	Max   int  `json:"max,omitempty"`
	Mixed bool `json:"mixed,omitempty"`
}
type PasswordRuleError struct{ Rule PasswordRule }

func (e *PasswordRuleError) Error() string {
	return "设备密码规则：" + e.Rule.Description() + "；请重新输入新密码后再执行。"
}
func (r PasswordRule) Description() string {
	text := "请按设备要求设置密码"
	if r.Min > 0 && r.Max > 0 {
		text = fmt.Sprintf("长度须为 %d–%d 个字符", r.Min, r.Max)
	} else if r.Min > 0 {
		text = fmt.Sprintf("至少 %d 个字符", r.Min)
	} else if r.Max > 0 {
		text = fmt.Sprintf("最多 %d 个字符", r.Max)
	}
	if r.Mixed {
		text += "，须同时包含大写字母、小写字母和数字"
	}
	return text
}

var minimumPattern = regexp.MustCompile(`(?i)minimum\s*(?:of\s*)?(\d+)`)
var maximumPattern = regexp.MustCompile(`(?i)maximum\s*(?:of\s*)?(\d+)`)

func ParsePasswordRule(output string) PasswordRule {
	var rule PasswordRule
	if m := minimumPattern.FindStringSubmatch(output); len(m) > 1 {
		rule.Min, _ = strconv.Atoi(m[1])
	}
	if m := maximumPattern.FindStringSubmatch(output); len(m) > 1 {
		rule.Max, _ = strconv.Atoi(m[1])
	}
	text := strings.ToLower(output)
	rule.Mixed = strings.Contains(text, "upper") && strings.Contains(text, "lower") && (strings.Contains(text, "number") || strings.Contains(text, "digit"))
	return rule
}
func (r PasswordRule) Check(password string) error {
	upper, lower, digit := false, false, false
	for _, v := range password {
		upper = upper || v >= 'A' && v <= 'Z'
		lower = lower || v >= 'a' && v <= 'z'
		digit = digit || v >= '0' && v <= '9'
	}
	if r.Min > 0 && len(password) < r.Min || r.Max > 0 && len(password) > r.Max || r.Mixed && !(upper && lower && digit) {
		return &PasswordRuleError{Rule: r}
	}
	return nil
}

var passwdPrompt = regexp.MustCompile(`(?i)(?:new\s+(?:unix\s+)?password|enter\s+(?:the\s+)?new\s+password|retype\s+(?:new\s+)?(?:unix\s+)?password|re-enter\s+(?:new\s+)?password)\s*[:：]`)
var policyPrompt = regexp.MustCompile(`(?i)(?:letters and (?:numbers|digits)|maximum\s*(?:of\s*)?\d+\s*characters\s*[)）]\s*[:：])`)
var rejectedPrompt = regexp.MustCompile(`(?i)(?:bad password|password (?:is )?(?:too short|too long|unchanged)|passwords? (?:do not|don't) match)`)

func passwordPromptEnd(text string) int {
	text = loginText(text)
	for _, pattern := range []*regexp.Regexp{passwdPrompt, policyPrompt, rejectedPrompt} {
		if match := pattern.FindStringIndex(text); match != nil {
			return match[1]
		}
	}
	if i := strings.Index(text, "# "); i >= 0 {
		return i + 2
	}
	return 0
}

func (t *TelnetClient) readPasswordPrompt(description string) (string, error) {
	return t.readExpected(timeout, description, func(text string) bool { return passwordPromptEnd(text) > 0 })
}

var passwordConfirmPrompt = regexp.MustCompile(`(?i)(?:retype\s+(?:new\s+)?(?:unix\s+)?password|re-enter\s+(?:new\s+)?password)\s*[:：]`)
var passwordChangeSuccess = regexp.MustCompile(`(?i)(?:password\s+changed|passwd: password updated successfully)`)
var passwordChangeFailure = regexp.MustCompile(`(?i)(?:authentication token manipulation error|password unchanged|passwords? (?:do not|don't) match|permission denied|bad password)`)
