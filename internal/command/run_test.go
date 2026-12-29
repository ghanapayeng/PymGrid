package command

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	for _, tc := range []struct {
		arg  string
		code int
		want string
	}{
		{"--version", 0, "worker " + Version},
		{"--help", 0, "Usage of worker"},
		{"--unknown", 2, "flag provided but not defined"},
		{"submit", 2, "unexpected argument"},
	} {
		t.Run(tc.arg, func(t *testing.T) {
			var buf bytes.Buffer
			code := Run("worker", []string{tc.arg}, &buf, &buf)
			if code != tc.code || !strings.Contains(buf.String(), tc.want) {
				t.Fatalf("exit %d, output %q", code, buf.String())
			}
		})
	}
}
