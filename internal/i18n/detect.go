package i18n

import "os"

// Detect returns the user's UI language as a BCP 47 tag, or "" when it is
// unknown. The environment (LC_ALL, LC_MESSAGES, LANG) wins; otherwise the
// operating system is asked where that is supported.
func Detect() string {
	for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if t := posixLocaleTag(os.Getenv(v)); t != "" {
			return t
		}
	}
	return systemLanguage()
}
