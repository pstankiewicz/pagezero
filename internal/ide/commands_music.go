package ide

// The commands of the music tools: the Music panel with its tunes and sound
// effects, and what acts on the tune selected in it.
const (
	CmdMusicToggle   Command = "music.toggle"
	CmdSFXToggle     Command = "sfx.toggle"
	CmdMusicAdd      Command = "music.add"
	CmdMusicInclude  Command = "music.include"
	CmdMusicPlayer   Command = "music.player"
	CmdMusicReloc    Command = "music.relocate"
	CmdMusicTracker  Command = "music.tracker"
	CmdMusicExport   Command = "music.export"
	CmdMusicSIDChips Command = "music.sidchips"
	CmdSFXExport     Command = "sfx.export"
)

// MusicCommands lists them in menu order.
var MusicCommands = []Command{
	CmdMusicToggle, CmdSFXToggle, CmdMusicAdd, CmdMusicInclude, CmdMusicPlayer,
	CmdMusicReloc, CmdMusicTracker, CmdMusicExport, CmdMusicSIDChips, CmdSFXExport,
}

func init() { AllCommands = append(AllCommands, MusicCommands...) }
