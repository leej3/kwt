package kwt

import (
	"context"

	"go.kenn.io/kwt/internal/config"
	"go.kenn.io/kwt/internal/credentials"
	"go.kenn.io/kwt/internal/git"
	"go.kenn.io/kwt/internal/worktree"
)

// WorktreePlacement returns the path kwt add would choose for a branch in
// the given repository. It does not create directories or approve repository
// configuration. Callers remain responsible for reserving the destination.
func WorktreePlacement(ctx context.Context, repository, branch string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	home, err := config.CanonicalHome()
	if err != nil {
		return "", err
	}
	resolved, err := config.ResolveWorkingDirectory(config.ResolveRequest{
		Home: home, WorkingDirectory: repository, UntrustedPolicy: config.RequireInteraction,
	})
	if err != nil {
		return "", err
	}
	cfg := resolved.Config
	g := git.NewForInventory(ctx, repository, credentials.ProtectedNames(cfg))
	// PreparePath uses this request's private configuration snapshot.
	cfg.Worktree.AutoMkdir = false
	return worktree.New(g, cfg).PreparePath("", branch)
}
