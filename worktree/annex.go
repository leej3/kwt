package worktree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// PrepareAnnexCheckout initializes a materialized linked annex checkout and
// restores the installed annex filter in Kit-isolated worktrees. Call after
// verifying workspace identity, under the repository's mutation scope.
func (s *Scope) PrepareAnnexCheckout(ctx context.Context, path string) error {
	if err := s.check(ctx); err != nil {
		return err
	}
	r := s.repo
	existing, err := os.Stat(filepath.Join(r.commonDir, "annex"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if existing == nil || !existing.IsDir() {
		// A fresh clone may only have a remote-tracking annex metadata branch.
		refs, err := r.run(ctx, r.commonDir, "for-each-ref", "--count=1", "--format=%(refname)", "refs/heads/git-annex", "refs/remotes/*/git-annex")
		if err != nil || len(bytes.TrimSpace(refs)) == 0 {
			return err
		}
	}
	admin, err := r.registration(ctx, path)
	if err != nil || pathKey(admin) == pathKey(r.commonDir) {
		return err
	}
	conf := filepath.Join(admin, "config.worktree")
	isolated := false
	if cfg, err := os.Lstat(conf); err == nil {
		if !cfg.Mode().IsRegular() {
			return fmt.Errorf("expected regular worktree configuration: %s", conf)
		}
		hooks, err := r.run(ctx, path, "config", "--file", conf, "--default", "", "--get", "core.hooksPath")
		if err != nil {
			return err
		}
		isolated = pathKey(strings.TrimSpace(string(hooks))) == pathKey(filepath.Join(r.commonDir, "kit-managed", "empty-hooks"))
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	info, err := os.Lstat(filepath.Join(path, ".git"))
	if err != nil {
		return err
	}
	uuid, err := r.run(ctx, path, "config", "--local", "--default", "", "--get", "annex.uuid")
	if err != nil {
		return err
	}
	newAnnex := len(bytes.TrimSpace(uuid)) == 0
	needsInit := newAnnex || info.Mode()&os.ModeSymlink == 0
	repoRoot := r.commonDir
	if filepath.Base(repoRoot) == ".git" {
		repoRoot = filepath.Dir(repoRoot)
	}
	annex, err := trustedAnnexPath(path, repoRoot, r.path)
	if err != nil {
		return err
	}
	runAnnex := func(args ...string) error {
		// Resolve the external subcommand from the installation, never from the
		// checkout. Keep hook execution disabled for the whole subprocess.
		prefix := []string{"--exec-path=" + filepath.Dir(annex), "-c", "core.hooksPath=" + os.DevNull, "annex"}
		_, err := r.run(ctx, path, append(prefix, args...)...)
		return err
	}
	if needsInit {
		if newAnnex {
			if _, err := r.run(ctx, path, "config", "--local", "annex.private", "true"); err != nil {
				return err
			}
		}
		if err := runAnnex("init", "--no-autoenable"); err != nil {
			return err
		}
	}
	// Git interprets filter commands through its shell on all platforms.
	process := "'" + strings.ReplaceAll(filepath.ToSlash(annex), "'", "'\\''") + "' filter-process"
	if !isolated {
		// Even a trusted checkout may have skipped its post-checkout hook.
		// Use the installed filter for this operation, leaving the user's
		// shared configuration intact.
		_, err := r.run(ctx, path, "--exec-path="+filepath.Dir(annex), "-c", "core.hooksPath="+os.DevNull,
			"-c", "filter.annex.process="+process, "-c", "filter.annex.required=true",
			"annex", "fix", "--unlocked", "--in=here")
		return err
	}
	current, err := r.run(ctx, path, "config", "--file", conf, "--default", "", "--get", "filter.annex.process")
	if err != nil {
		return err
	}
	required, err := r.run(ctx, path, "config", "--file", conf, "--type=bool", "--default", "false", "--get", "filter.annex.required")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(current)) != process || strings.TrimSpace(string(required)) != "true" {
		for _, pair := range [][2]string{{"filter.annex.required", "true"}, {"filter.annex.clean", ""}, {"filter.annex.smudge", ""}, {"filter.annex.process", process}} {
			if _, err := r.run(ctx, path, "config", "--file", conf, pair[0], pair[1]); err != nil {
				return err
			}
		}
	}
	// Another linked checkout may have fetched a previously missing key since
	// this workspace was last opened. Fix local pointers without any transfer.
	return runAnnex("fix", "--unlocked", "--in=here")
}

func trustedAnnexPath(roots ...string) (string, error) {
	binary, err := exec.LookPath("git-annex")
	if err != nil {
		return "", fmt.Errorf("find installed git-annex: %w", err)
	}
	if !filepath.IsAbs(binary) {
		return "", errors.New("git-annex must be installed outside the checkout on an absolute PATH entry")
	}
	target, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return "", err
	}
	for _, root := range roots {
		root, err = filepath.EvalSymlinks(root)
		if err != nil {
			return "", err
		}
		for _, candidate := range []string{binary, target} {
			rel, err := filepath.Rel(root, candidate)
			if err == nil && filepath.IsLocal(rel) {
				return "", fmt.Errorf("git-annex executable is inside the repository: %s", candidate)
			}
		}
	}
	return binary, nil
}
