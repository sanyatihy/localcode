package harness

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// secretWords mark a variable as a credential by its name. Read broadly: one dropped by
// mistake is named in the pass file, and one passed by mistake is a key in a transcript.
var secretWords = []string{"KEY", "TOKEN", "SECRET", "PASSWORD", "PASSWD", "CREDENTIAL"}

// urlPassword is a login written inside a URL, which no variable's name gives away.
var urlPassword = regexp.MustCompile(`://[^/\s:@]*:[^/\s@]+@`)

// PassFile is where the owner names variables a harness may have after all, one a line.
var PassFile = func() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "localcode", "pass-env")
}

// WithoutSecrets is env less every variable that looks like a credential and is not named in
// the pass file, with the names of what was left out. An agent asked to do anything at all
// may list its environment, and what it lists goes into its transcript.
func WithoutSecrets(env []string) (kept, hidden []string) {
	pass := passed()
	for _, kv := range env {
		name, value, _ := strings.Cut(kv, "=")
		if looksSecret(name, value) && !slices.Contains(pass, name) {
			hidden = append(hidden, name)
			continue
		}
		kept = append(kept, kv)
	}
	return kept, hidden
}

func looksSecret(name, value string) bool {
	upper := strings.ToUpper(name)
	for _, w := range secretWords {
		if strings.Contains(upper, w) {
			return true
		}
	}
	return urlPassword.MatchString(value)
}

func passed() []string {
	body, err := os.ReadFile(PassFile())
	if err != nil {
		return nil // absent is the normal case, and passes nothing
	}
	var out []string
	for line := range strings.Lines(string(body)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}
