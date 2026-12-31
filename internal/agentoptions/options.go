// Package agentoptions defines the server and CLI allowlist for agent-managed settings.
package agentoptions

import (
	"math"
	"strconv"
)

func Allowed(key string) bool {
	switch key {
	case "RetryTimes", "ChannelDisableThreshold",
		"AutomaticDisableChannelEnabled", "AutomaticEnableChannelEnabled",
		"ApproximateTokenEnabled", "LogConsumeEnabled",
		"DisplayInCurrencyEnabled", "DisplayTokenStatEnabled":
		return true
	}
	return false
}

func Valid(key, value string) bool {
	switch key {
	case "RetryTimes":
		n, err := strconv.Atoi(value)
		return err == nil && n >= 0 && n <= 10
	case "ChannelDisableThreshold":
		n, err := strconv.ParseFloat(value, 64)
		return err == nil && n > 0 && !math.IsInf(n, 1)
	default:
		return Allowed(key) && (value == "true" || value == "false")
	}
}
