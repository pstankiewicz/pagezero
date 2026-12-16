package extools

// The table of tools. Every recipe here was checked against the package
// site or the release itself on 2026-12-09 (see Recipe.Verified); a
// download recipe's SHA-256 was computed from a downloaded copy and matched
// the hash the publisher (GitHub release digest or the winget manifest)
// gives. Change a pinned release only together with its hash.

const (
	brewAPI   = "formulae.brew.sh API (formula exists, version, licence)"
	wingetGH  = "microsoft/winget-pkgs manifests on GitHub"
	scoopGH   = "ScoopInstaller bucket manifest on GitHub"
	debianPkg = "packages.debian.org (trixie) and sources.debian.org"
	ubuntuPkg = "packages.ubuntu.com (noble)"
	fedoraPkg = "mdapi.fedoraproject.org (rawhide)"
	ghDigest  = "downloaded; SHA-256 matches the GitHub release digest"

	spindleURL      = "https://hd0.linusakesson.net/files/spindle-3.1.zip"
	spindleSHA      = "4abbf757ed550d1da7aac3d9f04cf10566a1f6e9079780e02f84cfd4a164431b"
	spindleSize     = 977096
	spindleVerified = "downloaded from the official page; SHA-256 measured on the download (the site gives none)"

	maxImage = 4 << 20   // a cartridge or disk image
	maxJar   = 256 << 20 // a jar
)

var viceSearchWin = []string{"%LOCALAPPDATA%/Microsoft/WinGet/Packages/VICE-Team.VICE.GTK3_*/GTK3VICE-*/bin"}

func brew(pkgs ...string) Recipe {
	return Recipe{Method: Brew, OS: "darwin", Packages: pkgs, Verified: brewAPI}
}

func winget(id string, search ...string) Recipe {
	return Recipe{Method: Winget, OS: "windows", Packages: []string{id}, SearchAfter: search, Verified: wingetGH}
}

func apt(verified string, pkgs ...string) Recipe {
	return Recipe{Method: Apt, OS: "linux", Packages: pkgs, Verified: verified}
}

func dnf(pkgs ...string) Recipe {
	return Recipe{Method: Dnf, OS: "linux", Packages: pkgs, Verified: fedoraPkg}
}

func scoop(bucket string, pkgs ...string) Recipe {
	return Recipe{Method: Scoop, OS: "windows", Packages: pkgs, Bucket: bucket, Verified: scoopGH}
}

func execProbe(parse func(string) string, args ...string) Probe {
	return Probe{Kind: ProbeExec, Args: args, Parse: parse}
}

func fileProbe(max int64) Probe { return Probe{Kind: ProbeFile, MaxSize: max} }

// viceDownload is the official Windows build of VICE 3.10 (the archive the
// winget package installs).
func viceDownload(exe string) Recipe {
	return Recipe{
		Method: Download, OS: "windows", Version: "3.10", Format: FormatZip,
		URL:    "https://github.com/VICE-Team/svn-mirror/releases/download/3.10.0/GTK3VICE-3.10-win64.zip",
		SHA256: "beb3791d90e98f7e012c0028f26fbaa6545c8fce676f852a67f8ad893dee9d08", Size: 47330416,
		Dir: "vice-3.10", Binary: "GTK3VICE-3.10-win64/bin/" + exe,
		Verified: "downloaded; SHA-256 matches the winget manifest of VICE-Team.VICE.GTK3 3.10",
	}
}

func vice(id, machine, exe string) Tool {
	aptVice := apt(debianPkg+"; "+ubuntuPkg, "vice")
	aptVice.NoteKey = "xt_note_apt_vice"
	return Tool{
		ID: id, Name: "VICE " + exe + " (" + machine + ")", Group: GroupEmulator, Kind: KindProgram,
		Setting: Setting("vice." + map[string]string{"x64sc": "c64", "xvic": "vic20", "xplus4": "plus4", "x128": "c128"}[exe]),
		Program: exe, Probe: execProbe(ParseVICE, "--version"), MinVersion: "3.10",
		Licence: "GPL-2.0-or-later", Homepage: "https://vice-emu.sourceforge.io/",
		Recipes: []Recipe{brew("vice"), winget("VICE-Team.VICE.GTK3", viceSearchWin...), viceDownload(exe + ".exe"), aptVice},
	}
}

func dasmDownload(goos, osName, sum string, size int64, bin string) Recipe {
	return Recipe{
		Method: Download, OS: goos, Version: "2.20.18", Format: FormatZip,
		URL:    "https://github.com/dasm-assembler/dasm/releases/download/v2.20.18/dasm-v2.20.18-" + osName + ".zip",
		SHA256: sum, Size: size, Dir: "dasm-2.20.18", Binary: bin, Verified: ghDigest,
	}
}

func prog8Jar(goos string) Recipe {
	return Recipe{
		Method: Download, OS: goos, Version: "14.0", Format: FormatFile,
		URL:    "https://github.com/irmen/prog8/releases/download/v14.0/prog8c-14.0-all.jar",
		SHA256: "3f842d1647e1fef88927fe85fd05de826ed634e31107032eeca72fdc682dbc3c", Size: 8185998,
		Dir: "prog8-14.0", Binary: "prog8c-14.0-all.jar", NoteKey: "xt_note_needs_java", Verified: ghDigest,
	}
}

func mospeedJar(goos string) Recipe {
	return Recipe{
		Method: Download, OS: goos, Version: "1.0.7.3", Format: FormatFile,
		URL:    "https://raw.githubusercontent.com/EgonOlsen71/basicv2/1.0.7.3/dist/basicv2.jar",
		SHA256: "41bb9ea106847a92d54ef90110e8a4b3244369458afe16e5b68dcfe8cf5f3a2a", Size: 1413687,
		Dir: "mospeed-1.0.7.3", Binary: "basicv2.jar", NoteKey: "xt_note_needs_java",
		Verified: "downloaded from the 1.0.7.3 tag of the BasicV2 repository; SHA-256 computed locally",
	}
}

func durexCRT(goos string) Recipe {
	return Recipe{
		Method: Download, OS: goos, Version: "5.0.0", Format: FormatFile,
		URL:    "https://github.com/jkotlinski/durexforth/releases/download/v5.0.0/durexforth-v5_0_0.crt",
		SHA256: "834f0140bb914f89e0fbec66aedea2d276deb323c67c301d5087b471c8eb1e14", Size: 16480,
		Dir: "durexforth-5.0.0", Binary: "durexforth-v5_0_0.crt",
		Verified: "downloaded from the v5.0.0 GitHub release; SHA-256 computed locally (the release has no digest); licence MIT (LICENSE.txt)",
	}
}

// xemuZip is a zip of the Xemu master build 20261205130457, with the
// emulators (and the SDL library) at its top level.
func xemuZip(goos, name, sum string, size int64, binary string) Recipe {
	return Recipe{
		Method: Download, OS: goos, Version: "20261205130457", Format: FormatZip,
		URL:    "https://github.com/lgblgblgb/xemu/releases/download/20261205130457-master/" + name,
		SHA256: sum, Size: size, Dir: "xemu-20261205130457", Binary: binary, Verified: ghDigest,
	}
}

func all3(f func(goos string) Recipe) []Recipe {
	return []Recipe{f("darwin"), f("windows"), f("linux")}
}

var table = func() []Tool {
	cc65Recipes := []Recipe{brew("cc65"), scoop("", "cc65"), apt(debianPkg+"; "+ubuntuPkg, "cc65"), dnf("cc65", "cc65-devel")}
	javaBrew := brew("openjdk")
	javaBrew.SearchAfter = []string{"/opt/homebrew/opt/openjdk/bin", "/usr/local/opt/openjdk/bin"}
	javaBrew.NoteKey = "xt_note_brew_keg"
	clangdBrew := brew("llvm")
	clangdBrew.SearchAfter = []string{"/opt/homebrew/opt/llvm/bin", "/usr/local/opt/llvm/bin"}
	clangdBrew.NoteKey = "xt_note_brew_keg"
	gitWinget := winget("Git.Git", "%ProgramFiles%/Git/cmd")
	gitWinget.NoteKey = "xt_note_winget_admin"
	javaWinget := winget("EclipseAdoptium.Temurin.21.JRE", "%ProgramFiles%/Eclipse Adoptium/jre-21*/bin")
	javaWinget.NoteKey = "xt_note_winget_admin"
	needsJava := []string{"java"}
	return []Tool{
		vice("vice_c64", "C64", "x64sc"),
		vice("vice_vic20", "VIC-20", "xvic"),
		vice("vice_plus4", "Plus/4", "xplus4"),
		vice("vice_c128", "C128", "x128"),
		{
			// The Commander X16 emulator (not VICE). "-version" prints the
			// release and exits before the window opens (src/main.c). Only
			// the Windows x64 zip is pinned: the macOS and Linux zips are
			// per processor and a recipe has no processor.
			ID: "x16emu", Name: "x16emu (Commander X16)", Group: GroupEmulator, Kind: KindProgram, Setting: "vice.x16",
			Program: "x16emu", Probe: execProbe(ParseX16, "-version"),
			Licence: "BSD-2-Clause", Homepage: "https://github.com/X16Community/x16-emulator",
			Recipes: []Recipe{{
				Method: Download, OS: "windows", Version: "r49", Format: FormatZip,
				URL:    "https://github.com/X16Community/x16-emulator/releases/download/r49/x16emu_win64-r49.zip",
				SHA256: "051047e59d86149e23471dce93f9f5511ef1e70897ac3a61b5b5a9c2cd397a1e", Size: 11215806,
				Dir: "x16emu-r49", Binary: "x16emu.exe", Verified: ghDigest + "; the zip holds x16emu.exe and rom.bin side by side",
			}},
		},
		{
			// Xemu's MEGA65 emulator (not VICE). "-version" prints the
			// build ("VERSION: https://github.com/lgblgblgb/xemu master
			// <commit> 20261205130457 official-build") and exits with 1
			// before a window opens. Xemu publishes rolling builds; this
			// pins the master build of 2026-12-05. The macOS zip is
			// universal (arm64 and x86_64); Linux has only an amd64 .deb.
			ID: "xmega65", Name: "xmega65 (MEGA65, Xemu)", Group: GroupEmulator, Kind: KindProgram, Setting: "vice.mega65",
			Program: "xmega65", Probe: execProbe(ParseXemu, "-version"),
			Licence: "GPL-2.0-or-later", Homepage: "https://github.com/lgblgblgb/xemu",
			Recipes: []Recipe{xemuZip("windows", "xemu-binaries-win64.zip", "1e690881ad699522bb1240b7acaca032e10c947c5548f126b7fc4c0041078beb", 2170695, "xmega65.exe"),
				xemuZip("darwin", "xemu-binaries-osx.zip", "688c344c2307261cb350bb687b124e28a5b35e212ed2be8dd01494d2d43b2b72", 3506028, "xmega65")},
		},
		{
			// The MEGA65 ROM is copyrighted: the user supplies MEGA65.ROM
			// (from the MEGA65's SD card or files.mega65.org); locate only.
			// Without it PageZero runs the Open-ROMs built into Xemu
			// (-useinitrom), which run C64-mode programs only
			// (xt_where_mega65_rom).
			ID: "mega65_rom", Name: "MEGA65 ROM", Group: GroupEmulator, Kind: KindFile, Setting: "images.mega65_rom",
			Probe: fileProbe(maxImage), Licence: "copyrighted, supplied by the user", Access: LocateOnly,
			Homepage: "https://files.mega65.org/", WhereKey: "xt_where_mega65_rom",
		},
		{
			ID: "vice_roms", Name: "C64 ROMs (from VICE)", Group: GroupEmulator, Kind: KindFile,
			Setting: "vice.c64", Probe: Probe{Kind: ProbeROM},
			Licence: "Commodore ROM images, supplied with VICE (see VICE's documentation)", Homepage: "https://vice-emu.sourceforge.io/",
			WhereKey: "xt_where_roms",
		},
		{
			ID: "acme", Name: "ACME", Group: GroupAssembler, Kind: KindProgram, Setting: "tools.acme", Program: "acme",
			Probe: execProbe(ParseACME, "--version"), Licence: "GPL-2.0-or-later", Homepage: "https://sourceforge.net/projects/acme-crossass/",
			Recipes: []Recipe{brew("acme"), apt(debianPkg, "acme")},
		},
		{
			ID: "tass64", Name: "64tass", Group: GroupAssembler, Kind: KindProgram, Setting: "tools.64tass", Program: "64tass",
			Probe: execProbe(ParseVWord, "--version"), Licence: "GPL-2.0-or-later", Homepage: "https://tass64.sourceforge.net/",
			Recipes: []Recipe{brew("tass64"), apt(debianPkg+"; "+ubuntuPkg, "64tass"), dnf("64tass")},
		},
		{
			ID: "kickass", Name: "Kick Assembler", Group: GroupAssembler, Kind: KindJar, Setting: "tools.kickass_jar",
			Probe: fileProbe(maxJar), Licence: "Freeware (closed source)", Homepage: "https://theweb.dk/KickAssembler/",
			Needs: needsJava,
		},
		{
			ID: "cc65", Name: "cc65 (C compiler)", Group: GroupCompiler, Kind: KindProgram, Setting: "tools.cc65", Program: "cc65",
			Probe: execProbe(ParseVWord, "--version"), Licence: "Zlib", Homepage: "https://cc65.github.io/", Recipes: cc65Recipes,
		},
		{
			ID: "cl65", Name: "cl65 (cc65 compile and link)", Group: GroupCompiler, Kind: KindProgram, Setting: "tools.cl65", Program: "cl65",
			Probe: execProbe(ParseVWord, "--version"), Licence: "Zlib", Homepage: "https://cc65.github.io/", Recipes: cc65Recipes,
		},
		{
			ID: "ca65", Name: "ca65 (cc65 assembler)", Group: GroupAssembler, Kind: KindProgram, Setting: "tools.ca65", Program: "ca65",
			Probe: execProbe(ParseVWord, "--version"), Licence: "Zlib", Homepage: "https://cc65.github.io/", Recipes: cc65Recipes,
		},
		{
			ID: "ld65", Name: "ld65 (cc65 linker)", Group: GroupAssembler, Kind: KindProgram, Setting: "tools.ld65", Program: "ld65",
			Probe: execProbe(ParseVWord, "--version"), Licence: "Zlib", Homepage: "https://cc65.github.io/", Recipes: cc65Recipes,
		},
		{
			ID: "dasm", Name: "DASM", Group: GroupAssembler, Kind: KindProgram, Setting: "tools.dasm", Program: "dasm",
			Probe: execProbe(ParseDASM), Licence: "GPL-2.0-or-later", Homepage: "https://dasm-assembler.github.io/",
			Recipes: []Recipe{
				brew("dasm"),
				dasmDownload("darwin", "macos", "85646bee3ebbf33444b7241fae8869cfebf5509d8b1ae78cc7b3a059e82b3a38", 50016, "dasm"),
				dasmDownload("windows", "windows", "bccad44636054cf4cf35c941eeadb7fc12ad7fe68bdc8c0d4c32e5f920930906", 64935, "dasm.exe"),
				dasmDownload("linux", "linux", "44e67abd9d742b3269574a6c6e3fc455ef53fffe5ff81d9e8e8afc15b88767c5", 58876, "dasm"),
				apt(debianPkg+"; "+ubuntuPkg, "dasm"),
			},
		},
		{
			ID: "oscar64", Name: "Oscar64", Group: GroupCompiler, Kind: KindProgram, Setting: "tools.oscar64", Program: "oscar64",
			Probe: execProbe(ParseOscar64, "-v"), Licence: "GPL-3.0-only", Homepage: "https://github.com/drmortalwombat/oscar64",
			Recipes: []Recipe{
				brew("oscar64"),
				{
					Method: Download, OS: "windows", Version: "1.32.273", Format: FormatZip,
					URL:    "https://github.com/drmortalwombat/oscar64/releases/download/v1.32.273/oscar64.zip",
					SHA256: "a68d255ab63f6aac12acd234689f6f4e4e5ebe6a04cae06a69072c9792d08ac8", Size: 1257573,
					Dir: "oscar64-1.32.273", Binary: "oscar64/bin/oscar64.exe", Verified: ghDigest,
				},
			},
		},
		{
			ID: "llvm_mos", Name: "llvm-mos (mos-c64-clang)", Group: GroupCompiler, Kind: KindProgram, Setting: "tools.llvm_mos", Program: "mos-c64-clang",
			Probe: execProbe(ParseClang, "--version"), Licence: "Apache-2.0 WITH LLVM-exception", Homepage: "https://github.com/llvm-mos/llvm-mos-sdk",
		},
		{
			ID: "prog8c", Name: "Prog8 (prog8c)", Group: GroupCompiler, Kind: KindProgram, Setting: "tools.prog8c", Program: "prog8c",
			Probe: execProbe(ParseProg8, "-version"), Licence: "GPL-3.0-only", Homepage: "https://prog8.readthedocs.io/",
			Needs: needsJava, Recipes: append([]Recipe{brew("prog8")}, all3(prog8Jar)...),
		},
		{
			// Locate only: TRSE is a Qt program with no verified command
			// line version flag (checked: none; "-cli" alone prints usage, and running
			// it without -cli opens its window)
			// and no pinned download is checked, so nothing is run or fetched.
			ID: "trse", Name: "Turbo Rascal SE (TRSE)", Group: GroupCompiler, Kind: KindProgram, Setting: "tools.trse", Program: "trse",
			Probe: fileProbe(0), Licence: "GPL-3.0-only", Homepage: "https://github.com/leuat/TRSE",
		},
		{
			ID: "mospeed", Name: "MOSpeed (basicv2.jar)", Group: GroupCompiler, Kind: KindJar, Setting: "tools.mospeed_jar",
			Probe: fileProbe(maxJar), Licence: "Unlicense", Homepage: "https://github.com/EgonOlsen71/basicv2",
			Needs: needsJava, Recipes: all3(mospeedJar),
		},
		{
			ID: "java", Name: "Java runtime", Group: GroupRuntime, Kind: KindProgram, Setting: "tools.java", Program: "java",
			Probe:   Probe{Kind: ProbeExec, Args: []string{"-version"}, Parse: ParseJava, Timeout: 10e9, NeedVersion: true},
			Licence: "GPL-2.0-only WITH Classpath-exception-2.0", Homepage: "https://adoptium.net/", MinVersion: "11",
			Recipes: []Recipe{javaBrew, javaWinget, scoop("java", "java/temurin21-jre"),
				apt(debianPkg+"; "+ubuntuPkg, "default-jre-headless"), dnf("java-25-openjdk-headless")},
		},
		{
			ID: "exomizer", Name: "Exomizer", Group: GroupSupport, Kind: KindProgram, Setting: "tools.exomizer", Program: "exomizer",
			Probe: execProbe(ParseExomizer), Licence: "Zlib AND GPL-3.0-or-later WITH Bison-exception-2.2", Homepage: "https://bitbucket.org/magli143/exomizer/",
			Recipes: []Recipe{brew("exomizer")},
		},
		{
			// tscrunch makes self-extracting programs. The release has
			// binaries per processor (macOS arm64 only, Linux amd64
			// only) and a recipe has no processor, so only the Windows
			// x64 zip is pinned; elsewhere the user locates it. The tool
			// has no version flag: its usage text (no arguments) has the
			// version.
			ID: "tscrunch", Name: "TSCrunch", Group: GroupSupport, Kind: KindProgram, Setting: "tools.tscrunch", Program: "tscrunch",
			Probe: execProbe(ParseTSCrunch), Licence: "Apache-2.0", Homepage: "https://github.com/tonysavon/TSCrunch", WhereKey: "xt_where_tscrunch",
			Recipes: []Recipe{{
				Method: Download, OS: "windows", Version: "1.3.2", Format: FormatZip,
				URL:    "https://github.com/tonysavon/TSCrunch/releases/download/1.3.2/tscrunch-1.3.2-windows-amd64.zip",
				SHA256: "04b7471911d22b5f011450d8cc02351c385e6b942db3d81fbe625e820755187b", Size: 14453,
				Dir: "tscrunch-1.3.2", Binary: "tscrunch.exe", Verified: ghDigest + "; the zip holds tscrunch.exe",
			}},
		},
		{
			// dali (bitfire) is source only (packer/dali in the bitfire
			// repository, BSD-3-Clause, build with make): locate only.
			// "dali --version" prints its banner and exits.
			ID: "dali", Name: "dali (bitfire)", Group: GroupSupport, Kind: KindProgram, Setting: "tools.dali", Program: "dali",
			Probe: execProbe(ParseDali, "--version"), Licence: "BSD-3-Clause", Homepage: "https://github.com/bboxy/bitfire", WhereKey: "xt_where_dali",
		},
		{
			// The reference ZX0 compressor has no release binaries and
			// no C64 decruncher: locate only, data only (comparison).
			ID: "zx0", Name: "ZX0 (data only)", Group: GroupSupport, Kind: KindProgram, Setting: "tools.zx0", Program: "zx0",
			Probe: execProbe(ParseZX0), Licence: "BSD-3-Clause", Homepage: "https://github.com/einar-saukas/ZX0", WhereKey: "xt_where_zx0",
		},
		{
			// OpenCBM (GPL-2.0-only): d64copy writes a .d64 to a real 1541
			// through a ZoomFloppy or XUM1541, cbmctrl looks for the drive.
			// Homebrew and Debian/Ubuntu package it; Windows has an
			// installer only (locate).
			ID: "d64copy", Name: "d64copy (OpenCBM)", Group: GroupSupport, Kind: KindProgram, Setting: "tools.d64copy", Program: "d64copy",
			Probe: execProbe(ParseD64Copy, "--version"), Licence: "GPL-2.0-only", Homepage: "https://opencbm.gitlab.io/opencbm/", WhereKey: "xt_where_opencbm",
			Recipes: []Recipe{brew("opencbm"), apt(debianPkg+"; "+ubuntuPkg, "opencbm")},
		},
		{
			ID: "cbmctrl", Name: "cbmctrl (OpenCBM)", Group: GroupSupport, Kind: KindProgram, Setting: "tools.cbmctrl", Program: "cbmctrl",
			Probe: execProbe(ParseCbmCtrl, "--version"), Licence: "GPL-2.0-only", Homepage: "https://opencbm.gitlab.io/opencbm/", WhereKey: "xt_where_opencbm",
			Recipes: []Recipe{brew("opencbm"), apt(debianPkg+"; "+ubuntuPkg, "opencbm")},
		},
		{
			// Spindle (lft) links a trackmo into a .d64 with an IRQ loader.
			// The 3.1 archive has prebuilt spin for Windows (32-bit) and
			// Linux x86_64 and none for macOS (build from source, needs xa),
			// so only the Windows zip is pinned (a recipe has no processor,
			// and the Linux binaries are x86_64 and i386 only); on Linux
			// and macOS the user locates spin.
			// "spin -V" prints the version on stderr and exits 0.
			ID: "spindle", Name: "Spindle (spin)", Group: GroupSupport, Kind: KindProgram, Setting: "tools.spindle", Program: "spin",
			Probe: execProbe(ParseSpindle, "-V"), Licence: "MIT", Homepage: "https://www.linusakesson.net/software/spindle/", WhereKey: "xt_where_spindle",
			Recipes: []Recipe{
				{
					Method: Download, OS: "windows", Version: "3.1", Format: FormatZip,
					URL:    spindleURL,
					SHA256: spindleSHA, Size: spindleSize,
					Dir: "spindle-3.1", Binary: "spindle-3.1/prebuilt-binaries/windows/spin.exe", Verified: spindleVerified,
				},
			},
		},
		{
			ID: "clangd", Name: "clangd", Group: GroupSupport, Kind: KindProgram, Setting: "tools.clangd", Program: "clangd",
			Probe: execProbe(ParseClang, "--version"), Licence: "Apache-2.0 WITH LLVM-exception", Homepage: "https://clangd.llvm.org/",
			Recipes: []Recipe{clangdBrew,
				winget("LLVM.clangd", "%LOCALAPPDATA%/Microsoft/WinGet/Links", "%LOCALAPPDATA%/Microsoft/WinGet/Packages/LLVM.clangd_*/clangd_*/bin"),
				scoop("", "llvm"), apt(debianPkg, "clangd"), dnf("clang-tools-extra")},
		},
		{
			ID: "git", Name: "Git", Group: GroupSupport, Kind: KindProgram, Setting: "tools.git", Program: "git",
			Probe: execProbe(ParseGit, "--version"), Licence: "GPL-2.0-only", Homepage: "https://git-scm.com/",
			Recipes: []Recipe{brew("git"), gitWinget, scoop("", "git"), apt(debianPkg+"; "+ubuntuPkg, "git"), dnf("git")},
		},
		{
			ID: "sidreloc", Name: "sidreloc", Group: GroupMusic, Kind: KindProgram, Setting: "tools.sidreloc", Program: "sidreloc",
			Probe: fileProbe(0), Licence: "MIT", Homepage: "https://www.linusakesson.net/software/sidreloc/",
		},
		{
			ID: "goattracker", Name: "GoatTracker 2", Group: GroupMusic, Kind: KindProgram, Setting: "trackers.goattracker.program",
			Probe: fileProbe(0), Licence: "GPL-2.0", Homepage: "https://sourceforge.net/projects/goattracker2/",
			Recipes: []Recipe{apt(debianPkg+"; "+ubuntuPkg, "goattracker")},
		},
		{
			ID: "gt2reloc", Name: "gt2reloc (GoatTracker)", Group: GroupMusic, Kind: KindProgram, Setting: "trackers.goattracker.exporter",
			Probe: fileProbe(0), Licence: "GPL-2.0", Homepage: "https://sourceforge.net/projects/goattracker2/",
		},
		{
			ID: "sidwizard", Name: "SID-Wizard", Group: GroupMusic, Kind: KindProgram, Setting: "trackers.sidwizard.program",
			Probe: fileProbe(0), Licence: "Public domain", Homepage: "https://sourceforge.net/projects/sid-wizard/",
		},
		{
			ID: "cheesecutter", Name: "CheeseCutter", Group: GroupMusic, Kind: KindProgram, Setting: "trackers.cheesecutter.program",
			Probe: fileProbe(0), Licence: "GPL-2.0", Homepage: "https://github.com/theyamo/CheeseCutter",
		},
		{
			ID: "ct2util", Name: "ct2util (CheeseCutter)", Group: GroupMusic, Kind: KindProgram, Setting: "trackers.cheesecutter.exporter",
			Probe: fileProbe(0), Licence: "GPL-2.0", Homepage: "https://github.com/theyamo/CheeseCutter",
		},
		{
			ID: "hvsc", Name: "High Voltage SID Collection", Group: GroupData, Kind: KindFolder, Setting: "sid.hvsc_path",
			Probe: Probe{Kind: ProbeFolder, Marker: "DOCUMENTS"}, Licence: "Free collection; see its DOCUMENTS folder", Homepage: "https://www.hvsc.c64.org/",
		},
		{
			ID: "simons", Name: "Simons' BASIC", Group: GroupLanguage, Kind: KindFile, Setting: "dialects.simons",
			Probe: fileProbe(maxImage), Licence: "Commercial (Commodore, 1983)", Access: LocateOnly,
		},
		{
			ID: "tsb", Name: "TSB (Tuned Simons' BASIC)", Group: GroupLanguage, Kind: KindFile, Setting: "dialects.tsb",
			Probe: fileProbe(maxImage), Licence: "Proprietary", Access: LocateOnly,
		},
		{
			ID: "tsbneo", Name: "TSB Neo", Group: GroupLanguage, Kind: KindFile, Setting: "dialects.tsbneo",
			Probe: fileProbe(maxImage), Licence: "Proprietary", Access: LocateOnly,
		},
		{
			ID: "comal80", Name: "COMAL 80", Group: GroupLanguage, Kind: KindFile, Setting: "images.comal80",
			Probe: fileProbe(maxImage), Licence: "Commercial (UniComal)", Access: LocateOnly,
		},
		{
			ID: "logo", Name: "C64 Logo", Group: GroupLanguage, Kind: KindFile, Setting: "images.logo",
			Probe: fileProbe(maxImage), Licence: "Commercial (Commodore)", Access: LocateOnly,
		},
		{
			ID: "oxford_pascal", Name: "Oxford Pascal", Group: GroupLanguage, Kind: KindFile, Setting: "images.oxford_pascal",
			Probe: fileProbe(maxImage), Licence: "Commercial (Limbic Systems UK, 1984)", Access: LocateOnly,
		},
		{
			ID: "pascal64", Name: "Pascal 64", Group: GroupLanguage, Kind: KindFile, Setting: "images.pascal64",
			Probe: fileProbe(maxImage), Licence: "Commercial (Data Becker)", Access: LocateOnly,
		},
		{
			ID: "durexforth", Name: "durexForth", Group: GroupLanguage, Kind: KindFile, Setting: "images.durexforth",
			Probe: fileProbe(maxImage), Licence: "MIT", Homepage: "https://github.com/jkotlinski/durexforth",
			Recipes: all3(durexCRT),
		},
	}
}()

// All returns the tools in display order (grouped by Group).
func All() []Tool {
	out := make([]Tool, 0, len(table))
	for _, g := range Groups {
		for _, t := range table {
			if t.Group == g {
				out = append(out, t)
			}
		}
	}
	return out
}
