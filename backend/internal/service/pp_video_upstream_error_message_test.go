package service

import (
	"strings"
	"testing"
)

func TestPPVideoUpstreamErrorMessage(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"openai style", `{"error":{"message":"bad prompt","type":"x"}}`, "bad prompt"},
		{"plain string error (miaowu)", `{"error":"image_urls: invalid url"}`, "image_urls: invalid url"},
		{"error.msg", `{"error":{"code":1,"msg":"duration out of range"}}`, "duration out of range"},
		{"errors array", `{"errors":[{"message":"ratio unsupported"}]}`, "ratio unsupported"},
		{"top level reason", `{"reason":"content policy"}`, "content policy"},
		{"unknown json falls back to raw body", `{"code":400,  "foo":"bar"}`, `{"code":400, "foo":"bar"}`},
		{"html falls back to raw text", "<html>\n  <body>Bad Request</body>\n</html>", "<html> <body>Bad Request</body> </html>"},
		{"empty", "  ", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := PPVideoUpstreamErrorMessage([]byte(tc.body)); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPPVideoUpstreamErrorMessageTruncatesRawBody(t *testing.T) {
	body := `{"unknown":"` + strings.Repeat("字", 1000) + `"}`
	got := PPVideoUpstreamErrorMessage([]byte(body))
	if want := ppVideoUpstreamErrorBodyLimit + len("..."); len([]rune(got)) != want {
		t.Fatalf("expected %d runes, got %d", want, len([]rune(got)))
	}
	if !strings.HasSuffix(got, "...") {
		t.Fatalf("expected truncation marker, got %q", got)
	}
}
