// SPDX-License-Identifier: MIT

package fetch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// isolateGit keeps the machine's git configuration and any surrounding
// repository away from the test.
func isolateGit(t *testing.T) {
	t.Helper()
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	args = append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeSpec(t *testing.T, repo, version string) {
	t.Helper()
	path := filepath.Join(repo, MetaModelPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	spec := `{"metaData": {"version": "` + version + `"}}`
	if err := os.WriteFile(path, []byte(spec), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The header must name what was read: the asked-for ref, or else the working
// tree and the commit it is on, without a ref.
func TestFetchFromGitRepo(t *testing.T) {
	isolateGit(t)
	repo := t.TempDir()
	git(t, repo, "init", "-q", "-b", "main")
	commit := func(version string) string {
		writeSpec(t, repo, version)
		git(t, repo, "add", MetaModelPath)
		git(t, repo, "commit", "-q", "-m", version)
		return git(t, repo, "rev-parse", "HEAD")
	}
	old := commit("1.0.0")
	git(t, repo, "tag", "-a", "-m", "v1", "v1")
	head := commit("2.0.0")
	git(t, repo, "pack-refs", "--all")

	worktree := filepath.Join(t.TempDir(), "worktree")
	git(t, repo, "worktree", "add", "-q", "--detach", worktree, head)

	for _, tt := range []struct {
		name, dir, ref, version, commit string
	}{
		{"working tree, packed refs", repo, "", "2.0.0", head},
		{"linked worktree", worktree, "", "2.0.0", head},
		{"tag", repo, "v1", "1.0.0", old},
		{"commit", repo, old, "1.0.0", old},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := fetchFromRepo(t.Context(), tt.dir, tt.ref)
			if err != nil {
				t.Fatal(err)
			}
			if got.Model.Version.Version != tt.version || got.CommitHash != tt.commit || got.Ref != tt.ref {
				t.Errorf("version %q, commit %q, ref %q", got.Model.Version.Version, got.CommitHash, got.Ref)
			}
		})
	}

	for _, ref := range []string{"v9", "--output=x", "-h"} {
		if _, err := fetchFromRepo(t.Context(), repo, ref); err == nil {
			t.Errorf("ref %q: no error", ref)
		}
	}

	// A directory inside a repository is not that repository.
	nested := filepath.Join(repo, "nested")
	writeSpec(t, nested, "3.0.0")
	got, err := fetchFromRepo(t.Context(), nested, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.CommitHash != "" {
		t.Errorf("nested directory: commit %q", got.CommitHash)
	}
}
