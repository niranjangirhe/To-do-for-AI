package core

import (
	"net/url"
	"path"
	"strings"
)

// NormalizeRemote turns any common form of a git remote URL into
// "host/owner/repo" (lowercase, no scheme, user, port, or ".git"), so the
// same repository is found however the agent wrote its remote.
//
//	git@github.com:Acme/App.git        → github.com/acme/app
//	https://user:tok@github.com/acme/app → github.com/acme/app
//	ssh://git@github.com:22/acme/app.git → github.com/acme/app
//
// It returns "" if the input doesn't look like a remote.
func NormalizeRemote(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}

	var host, p string
	if strings.Contains(s, "://") {
		u, err := url.Parse(s)
		if err != nil || u.Host == "" {
			return ""
		}
		host = u.Hostname()
		p = u.Path
	} else if at := strings.Index(s, "@"); at >= 0 || strings.Contains(s, ":") {
		// scp-like: [user@]host:owner/repo
		rest := s
		if at >= 0 {
			rest = s[at+1:]
		}
		h, after, ok := strings.Cut(rest, ":")
		if !ok {
			return ""
		}
		host, p = h, after
	} else {
		// "github.com/acme/app" with no scheme
		h, after, ok := strings.Cut(s, "/")
		if !ok {
			return ""
		}
		host, p = h, after
	}

	p = strings.Trim(path.Clean("/"+p), "/")
	p = strings.TrimSuffix(p, ".git")
	if host == "" || p == "" || p == "." {
		return ""
	}
	return strings.ToLower(host + "/" + p)
}

// repoName is the last path segment of a normalized remote, used as the
// default project name.
func repoName(normalized string) string {
	return path.Base(normalized)
}
