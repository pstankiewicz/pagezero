package i18n

import "os"

// Detect returns the user's UI language as a BCP 47 tag, or "" when it is
// unknown. The environment (LC_ALL, LC_MESSAGES, LANG) wins; otherwise the
// operating system is asked where that is supported.
func Detect() string {
	return pick("", "", os.Getenv, systemLanguage)
}

// Choose returns the UI language tag: the -lang flag value, else the
// [ui] language setting, else the system language (see Detect). It may be
// "", which New turns into English.
func Choose(flagTag, settingTag string) string {
	return pick(flagTag, settingTag, os.Getenv, systemLanguage)
}

func pick(flagTag, settingTag string, getenv func(string) string, system func() string) string {
	if t := cleanTag(flagTag); t != "" {
		return t
	}
	if t := cleanTag(settingTag); t != "" {
		return t
	}
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if t := posixLocaleTag(getenv(v)); t != "" {
			return t
		}
	}
	return cleanTag(system())
}

// cleanTag rejects anything that is not a plausible language tag, so odd OS
// output never reaches the parser.
func cleanTag(s string) string {
	if len(s) > 35 {
		return ""
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return ""
		}
	}
	return s
}
