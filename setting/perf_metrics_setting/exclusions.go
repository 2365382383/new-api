package perf_metrics_setting

import (
	"fmt"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
)

const ExclusionRulesOption = "PerfMetricsExclusionRules"
const DefaultExclusionRules = `[{"status_code":400,"message":"","enabled":true}]`

type ExclusionRule struct {
	StatusCode   int    `json:"status_code"`
	Message      string `json:"message"`
	Enabled      bool   `json:"enabled"`
	messageLower string
}

var exclusionRules atomic.Pointer[[]ExclusionRule]

func init() {
	if err := UpdateExclusionRules(DefaultExclusionRules); err != nil {
		panic(err)
	}
}

// NormalizeExclusionRules validates the entire setting before it is stored.
func NormalizeExclusionRules(value string) (string, error) {
	var rules []ExclusionRule
	if err := common.UnmarshalJsonStr(value, &rules); err != nil || rules == nil {
		return "", fmt.Errorf("invalid success rate exclusion rules")
	}
	if len(rules) > 100 {
		return "", fmt.Errorf("at most 100 success rate exclusion rules are allowed")
	}
	for i := range rules {
		if rules[i].StatusCode < 400 || rules[i].StatusCode > 599 {
			return "", fmt.Errorf("exclusion rule status code must be between 400 and 599")
		}
		rules[i].Message = strings.TrimSpace(rules[i].Message)
		if utf8.RuneCountInString(rules[i].Message) > 512 {
			return "", fmt.Errorf("exclusion rule message must be at most 512 characters")
		}
	}
	encoded, err := common.Marshal(rules)
	return string(encoded), err
}

// UpdateExclusionRules publishes an immutable snapshot for concurrent requests.
func UpdateExclusionRules(value string) error {
	normalized, err := NormalizeExclusionRules(value)
	if err != nil {
		return err
	}
	var rules []ExclusionRule
	if err := common.UnmarshalJsonStr(normalized, &rules); err != nil {
		return err
	}
	for i := range rules {
		rules[i].messageLower = strings.ToLower(rules[i].Message)
	}
	exclusionRules.Store(&rules)
	return nil
}

func IsExcludedHTTPError(status int, message string) bool {
	rules := exclusionRules.Load()
	if rules == nil {
		return false
	}
	messageLower := ""
	lowered := false
	for _, rule := range *rules {
		if !rule.Enabled || rule.StatusCode != status {
			continue
		}
		if rule.Message == "" {
			return true
		}
		if !lowered {
			messageLower = strings.ToLower(message)
			lowered = true
		}
		if strings.Contains(messageLower, rule.messageLower) {
			return true
		}
	}
	return false
}
