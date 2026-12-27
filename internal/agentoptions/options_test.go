package agentoptions

import "testing"

func TestValid(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		want       bool
	}{
		{"RetryTimes", "0", true}, {"RetryTimes", "10", true}, {"RetryTimes", "-1", false}, {"RetryTimes", "11", false},
		{"ChannelDisableThreshold", "0.01", true}, {"ChannelDisableThreshold", "NaN", false},
		{"ChannelDisableThreshold", "+Inf", false}, {"ChannelDisableThreshold", "0", false},
		{"AutomaticEnableChannelEnabled", "true", true}, {"AutomaticEnableChannelEnabled", "1", false},
		{"LogConsumeEnabled", "false", true}, {"PasswordLoginEnabled", "true", false},
		{"VirtualModels", "false", false}, {"retrytimes", "1", false}, {"", "true", false},
	} {
		if got := Valid(tc.key, tc.value); got != tc.want {
			t.Errorf("Valid(%q, %q) = %v, want %v", tc.key, tc.value, got, tc.want)
		}
	}
}
