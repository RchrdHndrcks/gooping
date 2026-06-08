package git

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

type Repo struct {
	WorkDir string
}

func NewRepo(workDir string) *Repo {
	return &Repo{WorkDir: workDir}
}

func (r *Repo) run(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.WorkDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, string(out))
	}
	return strings.TrimSpace(string(out)), nil
}

func (r *Repo) runWithStdin(stdin string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.WorkDir
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, string(out))
	}
	return strings.TrimSpace(string(out)), nil
}

func (r *Repo) runBytes(args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.WorkDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, string(out))
	}
	return out, nil
}

func (r *Repo) CurrentBranch() string {
	out, err := r.run("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return ""
	}
	return out
}

func (r *Repo) HasUncommittedChanges() bool {
	out, err := r.run("status", "--porcelain")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if len(line) > 0 && line[0] != '?' && line[0] != '!' {
			return true
		}
	}
	return false
}

func (r *Repo) HasUntrackedFiles() bool {
	out, err := r.run("status", "--porcelain")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "??") {
			return true
		}
	}
	return false
}

func (r *Repo) StashWithUntracked(msg string) (string, error) {
	ref, err := r.run("stash", "create")
	if err != nil || ref == "" {
		return "", err
	}
	_, err = r.run("stash", "store", "-m", fmt.Sprintf("gooping: %s", msg), ref)
	if err != nil {
		return "", err
	}
	_, err = r.run("reset", "--hard", "HEAD")
	if err != nil {
		return "", err
	}
	_, err = r.run("clean", "-fd")
	if err != nil {
		return "", err
	}
	return ref, nil
}

func (r *Repo) StashDrop(ref string) error {
	_, err := r.run("stash", "drop", ref)
	return err
}

func (r *Repo) StashPop(ref string) error {
	out, err := r.run("stash", "list")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, ref) {
			parts := strings.Split(line, ":")
			stashRef := strings.TrimSpace(parts[0])
			_, err := r.run("stash", "pop", stashRef)
			return err
		}
	}
	return fmt.Errorf("stash ref %s not found", ref)
}

func (r *Repo) Checkout(branch string) error {
	_, err := r.run("checkout", branch)
	return err
}

func (r *Repo) CheckoutNewBranch(branch string) error {
	_, err := r.run("checkout", "-b", branch)
	return err
}

func (r *Repo) IsBehind(branch string) bool {
	_, err := r.run("merge-base", "--is-ancestor", "HEAD", "@{u}")
	return err != nil
}

func (r *Repo) Rebase(branch, baseBranch string) error {
	_, err := r.run("rebase", baseBranch)
	return err
}

func (r *Repo) RebaseAndPush(branch, baseBranch string) error {
	if _, err := r.run("rebase", baseBranch); err != nil {
		return fmt.Errorf("rebase: %w", err)
	}
	if _, err := r.run("push", "--force-with-lease", "origin", branch); err != nil {
		return fmt.Errorf("push: %w", err)
	}
	return nil
}

func (r *Repo) ResetHard(ref string) error {
	_, err := r.run("reset", "--hard", ref)
	return err
}

func (r *Repo) CleanFd() error {
	_, err := r.run("clean", "-fd")
	return err
}

func (r *Repo) Commit(msg string) error {
	_, err := r.run("commit", "-m", msg)
	return err
}

func (r *Repo) Add(paths ...string) error {
	args := append([]string{"add"}, paths...)
	_, err := r.run(args...)
	return err
}

func (r *Repo) AddAll() error {
	_, err := r.run("add", "-A")
	return err
}

func (r *Repo) Push(branch string) error {
	_, err := r.run("push", "origin", branch)
	return err
}

func (r *Repo) PushWithUpstream(branch string) error {
	_, err := r.run("push", "-u", "origin", branch)
	return err
}

func (r *Repo) GetConflicts() string {
	out, err := r.run("diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return ""
	}
	return out
}

func (r *Repo) StageResolved() error {
	_, err := r.run("add", "-A")
	return err
}

func (r *Repo) LsFiles() []string {
	out, err := r.run("ls-files")
	if err != nil {
		return nil
	}
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func (r *Repo) Stat(path string) (hash string, size int64, modTime string) {
	out, err := r.run("hash-object", path)
	if err != nil {
		return "", 0, ""
	}
	hash = out

	finfo, err := runLsFile(r.WorkDir, path)
	if err == nil {
		size = finfo.size
		modTime = finfo.modTime
	}
	return
}

type fileInfo struct {
	size    int64
	modTime string
}

func runLsFile(workDir, path string) (*fileInfo, error) {
	cmd := exec.Command("ls", "-l", path)
	cmd.Dir = workDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(string(out))
	if len(fields) < 8 {
		return nil, fmt.Errorf("unexpected ls output")
	}
	return &fileInfo{
		size:    parseInt64(fields[4]),
		modTime: strings.Join(fields[5:8], " "),
	}, nil
}

func parseInt64(s string) int64 {
	var n int64
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n = n*10 + int64(c-'0')
		} else {
			break
		}
	}
	return n
}

func (r *Repo) Log(count int) (string, error) {
	return r.run("log", fmt.Sprintf("-%d", count), "--oneline")
}

func (r *Repo) Diff(base string) (string, error) {
	return r.run("diff", base+"...HEAD")
}

func (r *Repo) DiffFiles(base string) ([]string, error) {
	out, err := r.run("diff", "--name-only", base+"...HEAD")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	return strings.Split(out, "\n"), nil
}

func (r *Repo) DiffStat(base string) (int, error) {
	out, err := r.run("diff", "--stat", base+"...HEAD")
	if err != nil {
		return 0, err
	}
	lines := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "insertion") || strings.Contains(line, "change") {
			var plus, minus int
			n, _ := fmt.Sscanf(line, "%d file changed, %d insertions(+), %d deletions(-)", &lines, &plus, &minus)
			if n >= 2 {
				return plus + minus, nil
			}
		}
	}
	return lines, nil
}

func (r *Repo) MergeBase(a, b string) (string, error) {
	return r.run("merge-base", a, b)
}

func (r *Repo) BranchExists(branch string) bool {
	_, err := r.run("rev-parse", "--verify", "refs/heads/"+branch)
	return err == nil
}

func (r *Repo) Fetch() error {
	_, err := r.run("fetch", "origin")
	return err
}

func (r *Repo) RemoteBranchExists(branch string) bool {
	_, err := r.run("rev-parse", "--verify", "refs/remotes/origin/"+branch)
	return err == nil
}

func (r *Repo) Stash() error {
	_, err := r.run("stash")
	return err
}

func (r *Repo) StashList() string {
	out, _ := r.run("stash", "list")
	return out
}

func (r *Repo) Blame(path string, line int) (string, error) {
	return r.run("blame", "-L", fmt.Sprintf("%d,%d", line, line), path)
}

func (r *Repo) CommitWithBody(msg, body string) error {
	msgBytes := bytes.NewBufferString(msg)
	if body != "" {
		msgBytes.WriteString("\n\n")
		msgBytes.WriteString(body)
	}
	cmd := exec.Command("git", "commit", "-F", "-")
	cmd.Dir = r.WorkDir
	cmd.Stdin = msgBytes
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git commit: %w\n%s", err, string(out))
	}
	return nil
}

func (r *Repo) DefaultBranch() (string, error) {
	out, err := r.run("symbolic-ref", "refs/remotes/origin/HEAD")
	if err != nil {
		out, err = r.run("rev-parse", "--abbrev-ref", "HEAD")
		if err != nil {
			return "main", nil
		}
		return out, nil
	}
	return strings.TrimPrefix(out, "refs/remotes/origin/"), nil
}
