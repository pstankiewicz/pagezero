package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Pinned AppImage build inputs. Every release ships AppImages, so the tool
// fetches appimagetool and the type-2 runtime at these fixed versions and
// refuses any file whose SHA-256 differs. The binaries are git-ignored.
const (
	appimagetoolVersion = "1.9.1"
	appimageRuntimeTag  = "20251108"
)

// appimageInput is one pinned download.
type appimageInput struct {
	File   string // file name in tools/release/linux
	URL    string
	SHA256 string
}

// appimageArchs maps a Docker architecture to the AppImage architecture.
var appimageArchs = map[string]string{"amd64": "x86_64", "arm64": "aarch64"}

var appimageTools = map[string]appimageInput{
	"x86_64": {
		"appimagetool-x86_64.AppImage",
		"https://github.com/AppImage/appimagetool/releases/download/" + appimagetoolVersion + "/appimagetool-x86_64.AppImage",
		"ed4ce84f0d9caff66f50bcca6ff6f35aae54ce8135408b3fa33abfc3cb384eb0",
	},
	"aarch64": {
		"appimagetool-aarch64.AppImage",
		"https://github.com/AppImage/appimagetool/releases/download/" + appimagetoolVersion + "/appimagetool-aarch64.AppImage",
		"f0837e7448a0c1e4e650a93bb3e85802546e60654ef287576f46c71c126a9158",
	},
}

var appimageRuntimes = map[string]appimageInput{
	"x86_64": {
		"runtime-x86_64",
		"https://github.com/AppImage/type2-runtime/releases/download/" + appimageRuntimeTag + "/runtime-x86_64",
		"2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d",
	},
	"aarch64": {
		"runtime-aarch64",
		"https://github.com/AppImage/type2-runtime/releases/download/" + appimageRuntimeTag + "/runtime-aarch64",
		"00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444",
	},
}

// appimageName is the AppImage file name for a version and AppImage arch.
func appimageName(version, aarch string) string {
	return "pagezero-" + version + "-linux-" + aarch + ".AppImage"
}

// checkPinned verifies a file against its pin. A mismatch is an error.
func checkPinned(dir string, in appimageInput) error {
	got, err := fileSHA256(filepath.Join(dir, in.File))
	if err != nil {
		return err
	}
	if got != in.SHA256 {
		return fmt.Errorf("%s: sha256 %s, expected %s: refusing to use it (delete it and run again)", in.File, got, in.SHA256)
	}
	return nil
}

// downloadFile fetches url into dest through a temporary file.
func downloadFile(url, dest string) error {
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	// 200 MB is far above any real file; the checksum decides anyway.
	_, err = io.Copy(f, io.LimitReader(resp.Body, 200<<20))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dest)
}

// ensureAppImageTools makes sure the pinned appimagetool and runtime for the
// given AppImage architectures are in dir with the right checksum. A missing
// file is downloaded (fetch is the download function, replaced in tests). A
// file with a wrong checksum is never used and never replaced silently.
func ensureAppImageTools(dir string, aarchs []string, fetch func(url, dest string) error) error {
	for _, a := range aarchs {
		for _, in := range []appimageInput{appimageTools[a], appimageRuntimes[a]} {
			if in.File == "" {
				return fmt.Errorf("no pinned AppImage tool for %q", a)
			}
			path := filepath.Join(dir, in.File)
			if _, err := os.Stat(path); err != nil {
				if !os.IsNotExist(err) {
					return err
				}
				fmt.Println("downloading", in.URL)
				if err := fetch(in.URL, path); err != nil {
					return fmt.Errorf("%s is missing and the download failed: %v\n"+
						"  fetch it by hand: curl -fsSL -o %s %s\n"+
						"  expected sha256 %s", in.File, err, path, in.URL, in.SHA256)
				}
			}
			if err := checkPinned(dir, in); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkAppImages fails when a Linux build left an AppImage out of the staged
// output of one architecture.
func checkAppImages(out, version, aarch string) error {
	name := appimageName(version, aarch)
	info, err := os.Stat(filepath.Join(out, name))
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return fmt.Errorf("AppImage %s was not built", name)
	}
	return nil
}

// hasSuffixAny reports whether s ends with one of the suffixes.
func hasSuffixAny(s string, suffixes ...string) bool {
	for _, x := range suffixes {
		if strings.HasSuffix(s, x) {
			return true
		}
	}
	return false
}
