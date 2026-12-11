package kwt_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.kenn.io/kwt"
	"go.kenn.io/kwt/internal/config"
)

func TestWorktreePlacementUsesTrustedAddPolicyWithoutCreatingDirectories(t *testing.T) {
	home := t.TempDir()
	t.Setenv("KWT_HOME", home)
	root := t.TempDir()
	repository := filepath.Join(root, "sample")
	require.NoError(t, exec.CommandContext(t.Context(), "git", "init", "-q", repository).Run())
	base := filepath.Join(root, "checkouts")
	local := filepath.Join(repository, ".kwt.toml")
	require.NoError(t, os.WriteFile(local, []byte("[worktree]\nbasedir = '"+filepath.ToSlash(base)+"'\n[naming]\ntemplate = 'not-shared/{{.Repository}}/{{.Branch}}'\n"), 0600))
	_, err := kwt.WorktreePlacement(t.Context(), repository, "feature/test")
	var trust *config.TrustRequiredError
	require.ErrorAs(t, err, &trust)
	require.NoError(t, config.ApproveWorkingDirectory(config.Approval{Home: home, Path: trust.Path, Digest: trust.Digest}))
	path, err := kwt.WorktreePlacement(t.Context(), repository, "feature/test")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(base, "not-shared", "sample", "feature-test"), path)
	require.NoDirExists(t, base)
}
