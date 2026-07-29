package logic

import "testing"

func TestNormalizeLegacyRobotMode(t *testing.T) {
	tests := map[string]string{
		"ChatGPT":         "ChatGPT",
		" chatgpt ":       "ChatGPT",
		"QingYunKe":       "QingYunKe",
		"qingyunke":       "QingYunKe",
		"":                "",
		"custom-provider": "",
	}
	for input, want := range tests {
		if got := normalizeLegacyRobotMode(input); got != want {
			t.Errorf("normalizeLegacyRobotMode(%q)=%q, want %q", input, got, want)
		}
	}
}
