package garden

import (
	"bytes"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// gitDates returns when each file under dir was last committed, keyed by its
// slash-separated path relative to dir. It reads the whole history with one
// `git log`, so it stays fast however many notes there are.
//
// Files with uncommitted changes are left out, so they fall back to their
// modification time like files git doesn't know. If dir is not in a git
// repository, or git is not installed, it returns nil. If the repository is a
// shallow clone (CI checkouts usually are) the dates would be wrong, so it
// warns and returns nil.
func gitDates(dir string, warn func(string, ...any)) map[string]time.Time {
	git := func(args ...string) ([]byte, error) {
		return exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	}

	shallow, err := git("rev-parse", "--is-shallow-repository")
	if err != nil {
		return nil // not a repository, or no git
	}
	if strings.TrimSpace(string(shallow)) == "true" {
		warn("%s is in a shallow git clone, so last-updated dates come from file modification times; "+
			"fetch the full history (e.g. actions/checkout with fetch-depth: 0) to use commit dates", dir)
		return nil
	}

	// -z keeps paths unquoted. The output is NUL-separated: "\x01<unix time>"
	// starts a commit, followed by the paths it changed. --relative makes
	// paths relative to dir; newest commits come first. --no-renames because
	// rename detection reads old file contents, which a partial clone
	// (filter: blob:none) would have to download one at a time.
	out, err := git("log", "-z", "--no-renames", "--format=%x01%at", "--name-only", "--relative", "--", ".")
	if err != nil {
		return nil // e.g. a repository with no commits yet
	}
	dates := map[string]time.Time{}
	var current time.Time
	for _, tok := range bytes.Split(out, []byte{0}) {
		s := strings.TrimPrefix(string(tok), "\n")
		if ts, ok := strings.CutPrefix(s, "\x01"); ok {
			sec, err := strconv.ParseInt(ts, 10, 64)
			if err != nil {
				return nil
			}
			current = time.Unix(sec, 0)
			continue
		}
		if s != "" && !current.IsZero() {
			if _, seen := dates[s]; !seen {
				dates[s] = current
			}
		}
	}

	// Staged or unstaged changes since the last commit.
	dirty, err := git("diff", "HEAD", "-z", "--name-only", "--relative", "--", ".")
	if err == nil {
		for _, p := range bytes.Split(dirty, []byte{0}) {
			delete(dates, string(p))
		}
	}
	return dates
}
