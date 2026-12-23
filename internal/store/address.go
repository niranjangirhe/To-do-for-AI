package store

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// Target is an online database as a person enters it: the address their
// provider shows, or its parts. The password may be in either place; the
// separate field wins, and needs no percent-encoding.
type Target struct {
	Address  string `json:"address,omitempty"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Database string `json:"database,omitempty"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
}

var errNoPassword = &Problem{Code: "no_password", Message: "Enter the database password."}

// URL is the full address, password included, checked with ParseAddress.
// saved is the address in use or used before: its password is taken when t
// has none, but only for the same host and user, so a saved password is
// never sent to another server.
func (t Target) URL(saved string) (string, error) {
	var u *url.URL
	password := t.Password
	if strings.TrimSpace(t.Address) != "" {
		var inAddress string
		var err error
		if u, inAddress, err = splitAddress(t.Address); err != nil {
			return "", err
		}
		if password == "" {
			password = inAddress
		}
	} else {
		host := strings.Trim(strings.TrimSpace(t.Host), "[]")
		if host == "" {
			return "", &Problem{Code: "bad_address", Message: "Enter the address your provider shows."}
		}
		port := t.Port
		if port == 0 {
			port = 5432
		}
		if port < 1 || port > 65535 {
			return "", &Problem{Code: "bad_address", Message: "The port must be a number from 1 to 65535."}
		}
		name := strings.TrimSpace(t.Database)
		if name == "" {
			name = "postgres"
		}
		u = &url.URL{Scheme: "postgresql", Host: net.JoinHostPort(host, strconv.Itoa(port)), Path: "/" + name,
			User: url.User(strings.TrimSpace(t.User))}
	}
	if u.User.Username() == "" {
		return "", &Problem{Code: "bad_address", Message: "The address has no user name. Copy the whole address your provider shows."}
	}
	if password == "" && saved != "" {
		if old, pass, err := splitAddress(saved); err == nil &&
			strings.EqualFold(old.Host, u.Host) && old.User.Username() == u.User.Username() {
			password = pass
		}
	}
	if password == "" {
		return "", errNoPassword
	}
	u.User = url.UserPassword(u.User.Username(), password)
	full := u.String()
	if _, err := ParseAddress(full); err != nil {
		return "", &Problem{Code: "bad_address", Message: upperFirst(err.Error()) + "."}
	}
	return full, nil
}

// splitAddress takes the password out of an address. It accepts what
// providers put on the clipboard: the bare address, or a psql command around
// it, and passwords with characters that should have been encoded.
func splitAddress(raw string) (u *url.URL, password string, err error) {
	bad := &Problem{Code: "bad_address", Message: "That isn’t a database address. It starts with postgresql:// or postgres://."}
	s := strings.TrimSpace(raw)
	s = strings.TrimSpace(strings.TrimPrefix(s, "psql "))
	s = strings.Trim(s, `'"`)
	scheme, rest, ok := strings.Cut(s, "://")
	if !ok || (scheme != "postgres" && scheme != "postgresql") {
		return nil, "", bad
	}
	user := ""
	if at := strings.LastIndex(rest, "@"); at >= 0 {
		var info string
		info, rest = rest[:at], rest[at+1:]
		user, password, _ = strings.Cut(info, ":")
		user, password = decode(user), decode(password)
	}
	u, err = url.Parse(scheme + "://" + rest)
	if err != nil || u.Hostname() == "" {
		return nil, "", bad
	}
	u.User = url.User(user)
	// Postgres addresses may also carry the password as a setting.
	q := u.Query()
	if p := q.Get("password"); p != "" && password == "" {
		password = p
	}
	if q.Has("password") {
		q.Del("password")
		u.RawQuery = q.Encode()
	}
	if strings.EqualFold(password, "[YOUR-PASSWORD]") { // Supabase's placeholder
		password = ""
	}
	return u, password, nil
}

func decode(s string) string {
	if d, err := url.PathUnescape(s); err == nil {
		return d
	}
	return s
}

// WithoutPassword is an address that is safe to show. Empty if address
// isn't valid.
func WithoutPassword(address string) string {
	u, _, err := splitAddress(address)
	if err != nil {
		return ""
	}
	return u.String()
}

// Provider names the service a host belongs to, or is empty.
func Provider(host string) string {
	host = strings.ToLower(host)
	switch {
	case strings.HasSuffix(host, ".neon.tech"):
		return "Neon"
	case strings.HasSuffix(host, ".supabase.co"), strings.HasSuffix(host, ".supabase.com"):
		return "Supabase"
	}
	return ""
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// passwordOf is for removing the password from messages.
func passwordOf(address string) string {
	_, p, err := splitAddress(address)
	if err != nil {
		return ""
	}
	return p
}

// AsProblem returns the Problem in err's chain, if any.
func AsProblem(err error) *Problem {
	var p *Problem
	if errors.As(err, &p) {
		return p
	}
	return nil
}
