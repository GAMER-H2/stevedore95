package agents

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Git reads settings and scripts from the folder it works in, so in a folder that a sandboxed agent can write to, it only
// runs inside that sandbox. Such an agent gets a clone of the project. Its commits come back as a bundle, which is only
// data. Agents with access to the server get an ordinary worktree.

func hasGit(folder string) bool {
	_, err := os.Lstat(filepath.Join(folder, ".git"))
	return err == nil
}

func output(cmd *exec.Cmd) (string, error) {
	var out bytes.Buffer
	var problems tail
	cmd.Stdout, cmd.Stderr = &out, &problems
	if err := cmd.Run(); err != nil {
		if s := problems.String(); s != "" {
			return "", errors.New(s)
		}
		return "", err
	}
	return out.String(), nil
}

// git runs in a folder of the user's own, as the terminal account.
func (s *Service) git(ctx context.Context, folder string, args ...string) (string, error) {
	acc, err := s.Account()
	if err != nil {
		return "", err
	}
	cmd := acc.Command(ctx, "git", args...)
	cmd.Dir = folder
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_LFS_SKIP_SMUDGE=1")
	out, err := output(cmd)
	return strings.TrimSpace(out), err
}

// script runs where the agent of the thread does.
func (s *Service) script(ctx context.Context, t Thread, line string, args ...string) (string, error) {
	argv := append([]string{"sh", "-c", line, "sh"}, args...)
	if t.Access == Sandbox && s.Pretend == nil {
		if err := s.check(t); err != nil {
			return "", err
		}
		cmd, end, err := s.box(ctx, t.User, t.Work, false, false, nil, argv...)
		if err != nil {
			return "", err
		}
		defer end()
		return output(cmd)
	}
	acc, err := s.Account()
	if err != nil {
		return "", err
	}
	cmd := acc.Command(ctx, argv[0], argv[1:]...)
	cmd.Dir = t.Work
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0")
	return output(cmd)
}

var notInBranch = regexp.MustCompile(`[^a-z0-9]+`)

func branchName(title string) string {
	slug := strings.Trim(notInBranch.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if len(slug) > 32 {
		slug = strings.Trim(slug[:32], "-")
	}
	if slug == "" {
		slug = "work"
	}
	return "agent/" + slug + "-" + strings.ToLower(rand.Text()[:4])
}

// fork makes the copy of the project that the agent works in.
func (s *Service) fork(ctx context.Context, t *Thread) error {
	base, err := s.git(ctx, t.Folder, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		if strings.Contains(err.Error(), "dubious ownership") {
			return err
		}
		return errors.New("this project has no commits yet, so it can't be copied; make one first")
	}
	acc, err := s.Account()
	if err != nil {
		return err
	}
	if err := ownFolder(acc, filepath.Dir(t.Work)); err != nil {
		return err
	}
	branch := branchName(t.Title)
	if t.Access != Sandbox {
		_, err = s.git(ctx, t.Folder, "worktree", "add", "--quiet", "-b", branch, t.Work, base)
	} else {
		// --no-local: Git takes nothing but the commits, whatever is in the folder.
		if _, err = s.git(ctx, "/", "clone", "--quiet", "--no-local", "--", t.Folder, t.Work); err == nil {
			_, err = s.git(ctx, t.Work, "switch", "--quiet", "-C", branch, base)
		}
		if err == nil {
			_, err = s.git(ctx, t.Work, "remote", "remove", "origin") // the sandbox can't reach it
		}
		for k, other := range map[string]string{"user.name": "Agent", "user.email": "agent@localhost"} {
			if v, e := s.git(ctx, t.Folder, "config", k); e == nil && v != "" {
				other = v
			}
			if err == nil {
				_, err = s.git(ctx, t.Work, "config", k, other)
			}
		}
	}
	if err != nil {
		os.RemoveAll(filepath.Dir(t.Work))
		return fmt.Errorf("the project can't be copied: %w", err)
	}
	t.Branch, t.Base = branch, base
	return nil
}

// Changes is what an agent did to its project.
type Changes struct {
	Git     bool   `json:"git"`
	Branch  string `json:"branch"`
	Into    string `json:"into"`    // the branch of the project itself, if the agent works in a copy
	Open    int    `json:"open"`    // files that aren't in a commit
	Commits int    `json:"commits"` // since the copy was made
	Diff    string `json:"diff"`
	Cut     bool   `json:"cut"`     // the diff is longer
	Remote  bool   `json:"remote"`  // there is somewhere to push to
	Request string `json:"request"` // address of the page for a pull request
}

const maxDiff = 1 << 20

const changesScript = `set -e
git rev-parse --is-inside-work-tree >/dev/null
base=${1:-HEAD}
git rev-parse --quiet --verify "$base^{commit}" >/dev/null || base=$(git hash-object -t tree /dev/null)
index=$(mktemp); own=$(git rev-parse --git-path index)
if [ -f "$own" ]; then cp "$own" "$index"; else rm -f "$index"; fi
printf '%s\0' "$(git symbolic-ref --short -q HEAD || true)" "$(git rev-list --count "$base..HEAD" 2>/dev/null || echo 0)" "$(git status --porcelain --ignore-submodules=all | wc -l)"
export GIT_INDEX_FILE="$index"
git add --all
git -c core.quotePath=false diff --cached --no-color --no-ext-diff --no-textconv "$base" | head -c "$2"
rm -f "$index"`

// Changes compares the folder of a thread with how it was: when the copy was made, or at the last commit.
func (s *Service) Changes(ctx context.Context, user, id string) (Changes, error) {
	l, err := s.get(user, id)
	if err != nil {
		return Changes{}, err
	}
	t := l.now()
	if t.Work == "" || !hasGit(t.Work) {
		return Changes{}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	out, err := s.script(ctx, t, changesScript, t.Base, strconv.Itoa(maxDiff+1))
	if err != nil {
		return Changes{}, err
	}
	part := strings.SplitN(out, "\x00", 4)
	if len(part) != 4 {
		return Changes{}, errors.New("git gave no answer")
	}
	c := Changes{Git: true, Branch: part[0], Diff: strings.ToValidUTF8(part[3], "?")}
	c.Commits, _ = strconv.Atoi(strings.TrimSpace(part[1]))
	c.Open, _ = strconv.Atoi(strings.TrimSpace(part[2]))
	if len(part[3]) > maxDiff {
		c.Diff, c.Cut = strings.ToValidUTF8(part[3][:maxDiff], ""), true
	}
	if t.Branch != "" {
		c.Branch = t.Branch
		c.Into, _ = s.git(ctx, t.Folder, "symbolic-ref", "--short", "-q", "HEAD")
	}
	if t.Branch != "" || t.Access != Sandbox {
		if remote, err := s.git(ctx, t.Folder, "remote", "get-url", "origin"); err == nil {
			c.Remote, c.Request = true, requestPage(remote, c.Branch)
		}
	}
	return c, nil
}

var scp = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):(.+)$`)

// requestPage is where the website of a repository makes a pull request of a branch.
func requestPage(remote, branch string) string {
	host, path := "", ""
	if u, err := url.Parse(remote); err == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "ssh" || u.Scheme == "http") {
		host, path = u.Hostname(), u.Path
	} else if m := scp.FindStringSubmatch(remote); m != nil && !strings.Contains(remote, "://") {
		host, path = m[1], m[2]
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if host == "" || path == "" || branch == "" {
		return ""
	}
	at := "https://" + host + "/" + path
	switch {
	case strings.Contains(host, "gitlab"):
		return at + "/-/merge_requests/new?merge_request%5Bsource_branch%5D=" + url.QueryEscape(branch)
	case strings.Contains(host, "bitbucket"):
		return at + "/pull-requests/new?source=" + url.QueryEscape(branch)
	}
	return at + "/compare/" + strings.ReplaceAll(url.PathEscape(branch), "%2F", "/") + "?expand=1" // GitHub, Gitea and Forgejo
}

// Commit puts everything the agent changed into a commit.
func (s *Service) Commit(ctx context.Context, user, id, message string) error {
	l, err := s.quiet(user, id)
	if err != nil {
		return err
	}
	if message = strings.TrimSpace(message); message == "" {
		return errors.New("a commit needs a message")
	}
	_, err = s.script(ctx, l.now(), `git add --all && git commit --quiet --message "$1"`, message)
	return err
}

// Save brings the commits of a sandboxed agent into the project, as a branch.
func (s *Service) Save(ctx context.Context, user, id string) error {
	l, err := s.quiet(user, id)
	if err != nil {
		return err
	}
	return s.save(ctx, l.now())
}

func (s *Service) save(ctx context.Context, t Thread) error {
	if t.Branch == "" {
		return errors.New("this agent works in the project itself")
	}
	if err := s.check(t); err != nil {
		return err
	}
	n, err := s.script(ctx, t, `git rev-list --count "$1..HEAD"`, t.Base)
	if err != nil {
		return err
	}
	if strings.TrimSpace(n) == "0" {
		return errors.New("there are no commits yet")
	}
	if t.Access != Sandbox {
		return nil // a worktree shares its branches with the project
	}
	bundle, err := s.script(ctx, t, `git bundle create --quiet - HEAD "^$1"`, t.Base)
	if err != nil {
		return err
	}
	acc, err := s.Account()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "stevedore95-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "commits.bundle")
	if err := errors.Join(os.WriteFile(file, []byte(bundle), 0o600), acc.Own(dir)); err != nil {
		return err
	}
	_, err = s.git(ctx, t.Folder, "fetch", "--quiet", "--no-tags", "--no-recurse-submodules", file, "HEAD:refs/heads/"+t.Branch)
	return err
}

// Merge brings the work of an agent into the branch that the project is on.
func (s *Service) Merge(ctx context.Context, user, id string) error {
	l, err := s.quiet(user, id)
	if err != nil {
		return err
	}
	t := l.now()
	if err := s.save(ctx, t); err != nil {
		return err
	}
	// Without hooks, as the agent could have written them.
	if _, err = s.git(ctx, t.Folder, "-c", "core.hooksPath=/dev/null", "merge", "--quiet", "--no-edit", t.Branch); err != nil {
		if _, e := s.git(ctx, t.Folder, "merge", "--abort"); e == nil {
			return errors.New("both sides changed the same lines, so nothing was merged; ask the agent to bring its branch up to date, or merge the branch " + t.Branch + " by hand")
		}
	}
	return err
}

// Push sends the branch to where the project came from.
func (s *Service) Push(ctx context.Context, user, id string) error {
	l, err := s.quiet(user, id)
	if err != nil {
		return err
	}
	t := l.now()
	if t.Branch == "" {
		if t.Access == Sandbox {
			return errors.New("this folder isn't a copy of a project")
		}
		_, err = s.git(ctx, t.Work, "push", "--quiet", "--set-upstream", "origin", "HEAD")
		return err
	}
	if err := s.save(ctx, t); err != nil {
		return err
	}
	_, err = s.git(ctx, t.Folder, "-c", "core.hooksPath=/dev/null", "push", "--quiet", "--set-upstream", "origin", t.Branch)
	return err
}
