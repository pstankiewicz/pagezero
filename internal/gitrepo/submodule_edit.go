package gitrepo

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// ValidSubmoduleURL checks the address of a submodule to add: https, ssh
// (ssh:// or the scp form "git@host:path") or file:// of a local path (empty
// host). Plain http, git://, remote helpers (transport::address), a leading
// dash, a password in the address and any local path without file:// are
// refused.
func ValidSubmoduleURL(u string) error {
	bad := func(why string) error { return usage("clone", "%s", why) }
	switch {
	case u == "":
		return bad("the address is empty")
	case len(u) > maxURL:
		return bad("the address is too long")
	case !utf8.ValidString(u):
		return bad("the address is not valid UTF-8")
	case u[0] == '-':
		return bad("the address starts with a dash")
	case strings.Contains(u, "::"):
		return bad("remote helpers (transport::address) are not allowed")
	}
	for i := 0; i < len(u); i++ {
		if u[i] <= 0x20 || u[i] == 0x7f || u[i] == '\\' {
			return bad("the address has a space, a backslash or a control character")
		}
	}
	if i := strings.Index(u, "://"); i >= 0 {
		rest := u[i+3:]
		switch strings.ToLower(u[:i]) {
		case "https":
			host, _, _ := strings.Cut(rest, "/")
			if host == "" || host[0] == '-' || strings.Contains(host, "@") {
				return bad("an https address needs a host and no login")
			}
		case "ssh":
			host, _, _ := strings.Cut(rest, "/")
			if _, h, ok := strings.Cut(host, "@"); ok {
				host = h
			}
			if host == "" || host[0] == '-' || strings.Contains(host, "@") {
				return bad("an ssh address needs a host")
			}
		case "file":
			if !strings.HasPrefix(rest, "/") || len(rest) < 2 {
				return bad("a file address is file:/// and a local path")
			}
		default:
			return bad("this kind of address is not allowed")
		}
		return nil
	}
	// scp form: [user@]host:path
	head, path, ok := strings.Cut(u, ":")
	if !ok || path == "" || head == "" || strings.Contains(head, "/") || head[0] == '-' {
		return bad("use https://, ssh://, git@host:path or file:///path")
	}
	if len(head) == 1 { // a drive letter: a local path
		return bad("a local path needs file:///")
	}
	host := head
	if _, h, ok := strings.Cut(head, "@"); ok {
		host = h
	}
	if host == "" || host[0] == '-' || strings.Contains(host, "@") {
		return bad("the host of the address is not valid")
	}
	return nil
}

// checkInsideRoot refuses a path whose existing part has a symbolic link
// (or is not a folder), so what git creates stays inside the work tree.
func (c *Client) checkInsideRoot(path string) error {
	if c.Project != "" {
		rel, err := filepath.Rel(c.Project, filepath.Join(c.Root, filepath.FromSlash(path)))
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return usage("path", "the path is outside the project folder")
		}
	}
	cur := c.Root
	for _, el := range strings.Split(path, "/") {
		cur = filepath.Join(cur, el)
		st, err := os.Lstat(cur)
		if err != nil {
			return nil // the rest does not exist yet
		}
		if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
			return usage("path", "the path goes through a link or a file")
		}
	}
	return nil
}

// SubmoduleAdd adds the repository at url as a submodule in path (relative
// to the work tree, inside it) and stages it with .gitmodules. For a
// file:// address, git's refusal of the file transport is lifted for this one
// call: the address was typed by the user, not read from a repository.
func (c *Client) SubmoduleAdd(ctx context.Context, url, path string) error {
	if err := ValidSubmoduleURL(url); err != nil {
		return err
	}
	if err := ValidPath(path); err != nil {
		return err
	}
	if err := c.checkInsideRoot(path); err != nil {
		return err
	}
	o := RunOpts{Timeout: CloneTimeout}
	if strings.HasPrefix(strings.ToLower(url), "file://") {
		o.Config = []string{"protocol.file.allow=always"}
	}
	_, err := c.Run(ctx, o, "submodule", "add", "--", url, path)
	return err
}

// submoduleName finds the name of the submodule at path in .gitmodules ("" if
// it has none).
func (c *Client) submoduleName(ctx context.Context, path string) (string, error) {
	res, err := c.Run(ctx, RunOpts{Limit: 1 << 20, ReadOnly: true, OKCodes: []int{1}},
		"config", "-z", "--file", ".gitmodules", "--get-regexp", `^submodule\..*\.path$`)
	if err != nil {
		return "", err
	}
	data := res.Stdout
	for len(data) > 0 {
		var rec []byte
		if i := bytes.IndexByte(data, 0); i >= 0 {
			rec, data = data[:i], data[i+1:]
		} else {
			rec, data = data, nil
		}
		key, val, ok := strings.Cut(string(rec), "\n")
		if !ok || val != path {
			continue
		}
		return strings.TrimSuffix(strings.TrimPrefix(key, "submodule."), ".path"), nil
	}
	return "", nil
}

// isGitlink says whether path is a submodule of the index (mode 160000).
func (c *Client) isGitlink(ctx context.Context, path string) (bool, error) {
	res, err := c.Run(ctx, RunOpts{Limit: 16 << 10, ReadOnly: true, Literal: true}, "ls-files", "-s", "-z", "--", path)
	if err != nil {
		return false, err
	}
	rec, _, _ := bytes.Cut(res.Stdout, []byte{0})
	return bytes.HasPrefix(rec, []byte("160000 ")), nil
}

// SubmoduleRemove removes the submodule at path: deinit, git rm (which also
// drops its section of .gitmodules) and the copy of its repository in the git
// folder (modules/<name>). Only a submodule of this repository, not one
// nested in another, can be removed.
func (c *Client) SubmoduleRemove(ctx context.Context, path string) error {
	if err := ValidPath(path); err != nil {
		return err
	}
	if err := c.checkInsideRoot(path); err != nil {
		return err
	}
	ok, err := c.isGitlink(ctx, path)
	if err != nil {
		return err
	}
	if !ok {
		return &Error{Op: "submodule", Kind: KindUsage, Code: -1, Reason: "submodule", Msg: "this path is not a submodule"}
	}
	name, err := c.submoduleName(ctx, path)
	if err != nil {
		return err
	}
	if _, err := c.Run(ctx, RunOpts{Literal: true}, "submodule", "deinit", "-f", "--", path); err != nil {
		return err
	}
	if _, err := c.Run(ctx, RunOpts{Literal: true}, "rm", "-f", "-q", "--", path); err != nil {
		return err
	}
	return c.removeModuleDir(name)
}

// removeModuleDir deletes <git folder>/modules/<name>. The name comes from
// .gitmodules, which a repository can fill with anything, so it is checked:
// the result must stay inside the modules folder, with no link on the way.
func (c *Client) removeModuleDir(name string) error {
	if name == "" || c.GitDir == "" || ValidPath(name) != nil {
		return nil
	}
	base := filepath.Join(c.GitDir, "modules")
	if st, err := os.Lstat(base); err != nil || st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return nil
	}
	dir := filepath.Join(base, filepath.FromSlash(name))
	if rel, err := filepath.Rel(base, dir); err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return nil
	}
	cur := base
	for _, el := range strings.Split(name, "/") {
		cur = filepath.Join(cur, el)
		st, err := os.Lstat(cur)
		if err != nil {
			return nil
		}
		if st.Mode()&os.ModeSymlink != 0 {
			return nil
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		return &Error{Op: "submodule", Code: -1, Msg: err.Error()}
	}
	return nil
}
