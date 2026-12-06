package root_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nnutter/mim/internal/cmd/mim/root"
)

func TestRootCommandRejectsInvalidFlags(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name:    "invalid mode",
			args:    []string{"--mode", "invalid"},
			wantErr: "invalid mode",
		},
		{
			name:    "wrong agent count",
			args:    []string{"--agents", "codex"},
			wantErr: "exactly 2 agent IDs",
		},
		{
			name:    "unknown agent",
			args:    []string{"--agents", "codex,unknown"},
			wantErr: "unknown researcher",
		},
		{
			name:    "unknown theme",
			args:    []string{"--theme", "nonexistent-theme"},
			wantErr: "resolve theme",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := root.NewCommand()
			var buf bytes.Buffer
			cmd.SetOut(&buf)
			cmd.SetErr(&buf)
			cmd.SetArgs(tc.args)

			err := cmd.ExecuteContext(t.Context())
			require.Error(t, err)
			require.ErrorContains(t, err, tc.wantErr)
		})
	}
}
