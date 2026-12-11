package worktree

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTrustedAnnexPathRejectsCheckoutExecutables(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	require.NoError(t, os.Mkdir(bin, 0o700))
	name := "git-annex"
	if filepath.Separator == '\\' {
		name += ".exe"
	}
	local := filepath.Join(bin, name)
	require.NoError(t, os.WriteFile(local, nil, 0o700))
	t.Setenv("PATH", bin)
	_, err := trustedAnnexPath(root)
	require.ErrorContains(t, err, "inside the repository")

	external := t.TempDir()
	if err := os.Symlink(local, filepath.Join(external, name)); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	t.Setenv("PATH", external)
	_, err = trustedAnnexPath(root)
	require.ErrorContains(t, err, "inside the repository")
}
