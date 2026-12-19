package main

import (
	"fmt"
	"strings"
)

// The install instructions exist once, as data, and are rendered twice: as
// plain text for the README.txt inside the macOS disk image and as Markdown
// for the GitHub release notes. Keeping one source stops the two from drifting.

type blockKind int

const (
	blockPara  blockKind = iota // one paragraph
	blockSteps                  // numbered steps
	blockCode                   // verbatim lines
)

type block struct {
	kind  blockKind
	lines []string // one paragraph, the steps, or the code lines
}

func para(s string) block        { return block{blockPara, []string{s}} }
func steps(s ...string) block    { return block{blockSteps, s} }
func code(lines ...string) block { return block{blockCode, lines} }

// section is a titled run of blocks; an empty title means no heading.
type section struct {
	title  string
	blocks []block
}

// macInstall is the macOS part: how to start the unsigned app. The last
// section is "After each update"; the README puts its own checks before it.
func macInstall() []section {
	return []section{
		{"", []block{
			para("This build is ad-hoc signed and not notarized (no Apple Developer ID), so Gatekeeper blocks the first start with a message that Apple cannot check the app. That is expected. Do this once for each new version you download."),
		}},
		{"macOS 15 Sequoia and later (right-click > Open no longer works)", []block{
			steps(
				"In Finder open Applications and double-click PageZero.app. Click Done (or OK) in the message. Do not move the app to the Bin.",
				"Open Apple menu > System Settings > Privacy & Security.",
				"Scroll to the Security section, where PageZero is listed as blocked, and click \"Open Anyway\". (The button is there for about an hour after the attempt; if it is gone, try to open the app again.)",
				"Confirm with your password or Touch ID.",
				"Click \"Open Anyway\" (or Open) in the last dialog. PageZero starts, and from then on it opens with a double-click.",
			),
			para("On macOS 26 Tahoe the blocked-app dialog itself may offer only Done and Move to Bin. Do not choose Move to Bin. Use the System Settings route above or the Terminal command below."),
		}},
		{"macOS 13 Ventura and 14 Sonoma", []block{
			para("In Finder, right-click (or Control-click) PageZero.app, choose Open, then Open again in the dialog. If that is refused, use the steps above."),
		}},
		{"Any macOS version, in Terminal", []block{
			para("Remove the quarantine mark, then open the app normally:"),
			code("xattr -dr com.apple.quarantine /Applications/PageZero.app"),
			para("If macOS says the app is \"damaged\", this is the fix."),
		}},
		{"After each update", []block{
			para("Every new download is quarantined again: replace the app in Applications and repeat the steps above. Settings and projects are kept."),
		}},
	}
}

// installNotes is the "Installing" section appended to every release's notes.
func installNotes(version string) string {
	one := func(bs ...block) []section { return []section{{"", bs}} }
	var b strings.Builder
	b.WriteString("## Installing\n\n### macOS\n\n")
	b.WriteString("Needs macOS 13 or later (Apple silicon or Intel). Open `pagezero-" + version + "-macos-universal.dmg` and drag PageZero.app to the Applications folder.\n\n")
	b.WriteString(renderMarkdown(macInstall(), "####"))
	b.WriteString("### Windows\n\n")
	b.WriteString(renderMarkdown(one(
		para("Unzip `pagezero-"+version+"-windows-amd64.zip` (or the arm64 one on Windows for ARM) or run the `-setup.exe`. The files are not signed with a certificate that Windows trusts, so SmartScreen may show \"Windows protected your PC\" on the first start. Click More info, then Run anyway."),
		para("If a downloaded file is blocked, right-click it > Properties and tick Unblock before opening (for a .zip, do this before unzipping)."),
	), ""))
	b.WriteString("### Linux\n\n")
	b.WriteString(renderMarkdown(one(
		para("Debian, Ubuntu and relatives (use the arm64 file on ARM):"),
		code("sudo apt install ./pagezero_"+version+"_amd64.deb"),
		para("Any distribution:"),
		code("tar xzf pagezero-"+version+"-linux-amd64.tar.gz", "cd pagezero-"+version+"-linux-amd64", "./pagezero"),
		para("Or the AppImage (use the aarch64 file on ARM):"),
		code("chmod +x pagezero-"+version+"-linux-x86_64.AppImage", "./pagezero-"+version+"-linux-x86_64.AppImage"),
		para("If your system has no FUSE, run the AppImage with `--appimage-extract-and-run`."),
	), ""))
	b.WriteString("### Verify the download\n\n")
	b.WriteString(renderMarkdown(one(
		para("Put SHA256SUMS next to the files you downloaded. On macOS and Linux:"),
		code("shasum -a 256 -c SHA256SUMS --ignore-missing"),
		para("On Windows (PowerShell), compare the hash with the matching line in SHA256SUMS:"),
		code("Get-FileHash pagezero-"+version+"-windows-amd64.zip"),
	), ""))
	return strings.TrimRight(b.String(), "\n") + "\n"
}

func renderMarkdown(secs []section, headingPrefix string) string {
	var b strings.Builder
	for _, s := range secs {
		if s.title != "" {
			b.WriteString(headingPrefix + " " + s.title + "\n\n")
		}
		for _, bl := range s.blocks {
			switch bl.kind {
			case blockPara:
				b.WriteString(bl.lines[0] + "\n\n")
			case blockSteps:
				for i, l := range bl.lines {
					fmt.Fprintf(&b, "%d. %s\n", i+1, l)
				}
				b.WriteString("\n")
			case blockCode:
				b.WriteString("```\n" + strings.Join(bl.lines, "\n") + "\n```\n\n")
			}
		}
	}
	return b.String()
}

// renderText renders sections as wrapped plain text (76 columns).
func renderText(secs []section) string {
	var b strings.Builder
	for _, s := range secs {
		if s.title != "" {
			b.WriteString(s.title + "\n" + strings.Repeat("-", len(s.title)) + "\n")
		}
		for _, bl := range s.blocks {
			switch bl.kind {
			case blockPara:
				b.WriteString(wrap(bl.lines[0], "", "", 76))
			case blockSteps:
				for i, l := range bl.lines {
					b.WriteString(wrap(l, fmt.Sprintf("  %d. ", i+1), "     ", 76))
				}
			case blockCode:
				for _, l := range bl.lines {
					b.WriteString("    " + l + "\n")
				}
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// wrap breaks s into lines of at most width columns (a longer word stays
// whole); first and rest are the prefixes of the first and later lines.
func wrap(s, first, rest string, width int) string {
	var b strings.Builder
	line := first
	empty := true
	for _, w := range strings.Fields(s) {
		if !empty && len(line)+1+len(w) > width {
			b.WriteString(line + "\n")
			line, empty = rest, true
		}
		if !empty {
			line += " "
		}
		line += w
		empty = false
	}
	b.WriteString(line + "\n")
	return b.String()
}
