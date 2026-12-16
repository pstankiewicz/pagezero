package gitrepo

import "strings"

// The files of one commit, split out of `git show` for the split history
// view. The parser only reads text git printed, so every size is capped.
const (
	MaxDetailFiles = 300  // files kept of one commit
	MaxDetailLines = 4000 // lines kept of one file
	MaxDetailHead  = 200  // lines of message and stat kept
	maxDetailLine  = 400  // bytes kept of one line
)

// CommitFile is one file of a commit with its diff lines.
type CommitFile struct {
	Path string
	// Status is A (added), D (deleted), R (renamed) or M (anything else).
	Status byte
	// OldPath is the name before a rename ("" otherwise or when quoted).
	OldPath string
	Lines   []string
}

// CommitDetail is a commit split into its message and its files.
type CommitDetail struct {
	Hash string
	// Head is the message and the stat, the lines before the first diff.
	Head  []string
	Files []CommitFile
	// Truncated says something was cut: files, lines or the text itself.
	Truncated bool
}

// ParseCommitDetail splits the output of Client.Show. truncated says the
// text itself was cut at MaxDiffBytes.
func ParseCommitDetail(hash, text string, truncated bool) *CommitDetail {
	d := &CommitDetail{Hash: hash, Truncated: truncated}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var cur *CommitFile
	for text != "" {
		var l string
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			l, text = text[:i], text[i+1:]
		} else {
			l, text = text, ""
		}
		if len(l) > maxDetailLine {
			l = l[:maxDetailLine]
			for l != "" && !validUTF8Tail(l) {
				l = l[:len(l)-1]
			}
		}
		l = strings.ReplaceAll(l, "\t", "    ")
		if strings.HasPrefix(l, "diff --git ") {
			if len(d.Files) >= MaxDetailFiles {
				d.Truncated, cur = true, nil
				continue
			}
			d.Files = append(d.Files, CommitFile{Path: diffGitPath(l), Status: 'M'})
			cur = &d.Files[len(d.Files)-1]
		}
		if cur == nil {
			if len(d.Head) < MaxDetailHead {
				d.Head = append(d.Head, l)
			} else {
				d.Truncated = true
			}
			continue
		}
		switch {
		case strings.HasPrefix(l, "new file mode"):
			cur.Status = 'A'
		case strings.HasPrefix(l, "deleted file mode"):
			cur.Status = 'D'
		case strings.HasPrefix(l, "rename from "):
			if p := l[len("rename from "):]; p != "" && !strings.HasPrefix(p, `"`) {
				cur.OldPath = p
			}
		case strings.HasPrefix(l, "rename to "):
			cur.Status = 'R'
			if p := l[len("rename to "):]; p != "" && !strings.HasPrefix(p, `"`) {
				cur.Path = p
			}
		}
		if len(cur.Lines) < MaxDetailLines {
			cur.Lines = append(cur.Lines, l)
		} else {
			d.Truncated = true
		}
	}
	return d
}

// validUTF8Tail says the string does not end inside a multi-byte character.
func validUTF8Tail(s string) bool {
	for i := len(s) - 1; i >= 0 && i >= len(s)-4; i-- {
		c := s[i]
		if c < 0x80 {
			return true
		}
		if c >= 0xC0 {
			need := 2
			switch {
			case c >= 0xF0:
				need = 4
			case c >= 0xE0:
				need = 3
			}
			return len(s)-i >= need
		}
	}
	return true
}

// diffGitPath reads the path out of "diff --git a/P b/P". When the two sides
// differ (a rename) or the names are quoted, the whole rest of the line is
// the best that can be said; a rename line replaces it later.
func diffGitPath(l string) string {
	rest := strings.TrimPrefix(l, "diff --git ")
	if strings.HasPrefix(rest, "a/") {
		body := rest[2:]
		if n := len(body); n >= 4 && (n-3)%2 == 0 {
			half := (n - 3) / 2
			if body[half:half+3] == " b/" && body[:half] == body[half+3:] {
				return body[:half]
			}
		}
		if i := strings.LastIndex(body, " b/"); i >= 0 {
			return body[i+3:]
		}
	}
	return rest
}
