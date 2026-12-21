// Package gitenv holds what every git call of the IDE shares: the cleaned
// environment and the settings that keep git from starting programs named
// in a repository's own configuration (.git/config can arrive in a zip). The
// git panel (gitrepo) and the editor gutter (gitdiff) both use it, so the two
// cannot drift apart.
package gitenv

import (
	"os"
	"strings"
)

// dropEnv are variables that would send git somewhere other than the
// directory it is started in.
var dropEnv = []string{
	"GIT_DIR=", "GIT_WORK_TREE=", "GIT_INDEX_FILE=", "GIT_OBJECT_DIRECTORY=", "GIT_NAMESPACE=",
	"GIT_COMMON_DIR=", "GIT_ALTERNATE_OBJECT_DIRECTORIES=", "GIT_CEILING_DIRECTORIES=",
	"GIT_PREFIX=", "GIT_EXTERNAL_DIFF=", "GIT_PAGER=", "GIT_EDITOR=", "GIT_SEQUENCE_EDITOR=",
}

// Environ is the environment of git: the user's own (credential helpers, ssh
// agent, proxies and the config of the user all work through it) with the
// variables that would redirect git removed, and the ones that make it
// non-interactive added.
func Environ(readOnly, literal bool) []string {
	var env []string
next:
	for _, kv := range os.Environ() {
		for _, d := range dropEnv {
			if len(kv) >= len(d) && strings.EqualFold(kv[:len(d)], d) {
				continue next
			}
		}
		env = append(env, kv)
	}
	env = append(env,
		"GIT_TERMINAL_PROMPT=0", // never wait for a password on a terminal
		"GIT_PAGER=cat", "GIT_EDITOR=true", "GIT_SEQUENCE_EDITOR=true", "GIT_MERGE_AUTOEDIT=no",
		"LC_ALL=C",
	)
	if readOnly {
		env = append(env, "GIT_OPTIONAL_LOCKS=0")
	}
	if literal {
		// A path is a path, never a glob or a magic pathspec. Only for the
		// commands that are given paths: git runs its own pathspecs (stash,
		// clean) through the same variable.
		env = append(env, "GIT_LITERAL_PATHSPECS=1")
	}
	return env
}

// Config are the "-c key=value" settings (as an argument list) in front of
// every git call. core.fsmonitor and the pager would start programs named by
// the repository; protocol.ext is the transport that runs a command named by
// a URL. A read-only call also runs no hooks: core.hooksPath points at
// nothing. Calls the user starts (commit, pull) keep the normal hooks.
func Config(readOnly bool) []string {
	c := []string{
		"-c", "core.fsmonitor=false", "-c", "core.pager=cat", "-c", "color.ui=false",
		"-c", "core.quotepath=off", "-c", "protocol.ext.allow=never",
	}
	if readOnly {
		c = append(c, "-c", "core.hooksPath="+os.DevNull)
	}
	return c
}

// ReadOnlyArgs returns args for a read-only call: a command that can run a
// diff driver or a textconv filter named by the repository (diff, show, log)
// gets --no-ext-diff and --no-textconv right after its name.
func ReadOnlyArgs(args []string) []string {
	if len(args) == 0 {
		return args
	}
	switch args[0] {
	case "diff", "show", "log":
	default:
		return args
	}
	out := make([]string, 0, len(args)+2)
	out = append(out, args[0], "--no-ext-diff", "--no-textconv")
	for _, a := range args[1:] {
		if a == "--no-ext-diff" || a == "--no-textconv" {
			continue
		}
		out = append(out, a)
	}
	return out
}
