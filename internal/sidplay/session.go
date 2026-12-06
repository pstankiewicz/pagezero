// Package sidplay is the logic of the SID player panel and the SID keyboard,
// without a window: it opens a .sid or .mus file, owns the engine, the player
// and the audio output, and keeps the settings the user changes (PAL or NTSC,
// SID model, panning, voice mutes, the loop of a fragment, which scopes are
// on). Nothing exists until the caller opens a file or starts the keyboard: no
// chip, no engine, no audio device, no goroutine. Everything is tested with a
// fake output.
//
// A Session or a Keyboard is used from one goroutine (the UI's); the reading
// methods that the UI calls every frame (State, Position, Snapshot, Scope) are
// safe because they only read atomics of the player.
package sidplay

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"pagezero/internal/audio"
	"pagezero/internal/sid"
)

// Output is an audio output the session closes when it is done with it.
type Output interface {
	sid.Output
	Close()
}

// Deps are the things a Session gets from outside; tests replace them.
type Deps struct {
	// NewOutput makes the audio output; nil means the real device.
	NewOutput func(rate, channels int) (Output, error)
	// NewChip makes the chips; nil means reSIDfp.
	NewChip sid.ChipFactory
	// LoadROMs finds the BASIC and KERNAL images of the user's VICE for a
	// BASIC tune; nil means there are none.
	LoadROMs func() (*sid.ROMs, error)
	// Lengths looks a tune up in a song length database (HVSC's
	// Songlengths.md5); nil means there is none.
	Lengths func(file []byte, t *sid.Tune) ([]time.Duration, bool)
}

// SampleRate is the rate of the output.
const SampleRate = sid.DefaultSampleRate

func (d Deps) output() (Output, error) {
	if d.NewOutput != nil {
		return d.NewOutput(SampleRate, 2)
	}
	dev, err := audio.New(audio.Config{SampleRate: SampleRate, Channels: 2})
	if err != nil {
		return nil, err
	}
	return dev, nil
}

// LengthSource says where the length of the songs of a tune came from.
type LengthSource uint8

// Length sources.
const (
	LengthNone     LengthSource = iota
	LengthFile                  // the table of a version 5 file
	LengthDatabase              // Songlengths.md5
)

// Settings are what the user can change about the playback; they survive a
// new file and the rebuilding of the engine.
type Settings struct {
	Video    sid.VideoStandard
	Model    sid.ModelChoice
	FoldDown bool // mono: every chip to both channels
	// AutoNext goes on to the next song when one ends.
	AutoNext bool
}

// Session plays one tune at a time.
type Session struct {
	deps Deps
	Settings

	path    string
	file    []byte
	tune    *sid.Tune
	lengths []time.Duration
	lenSrc  LengthSource

	song int // the song chosen (1-based); 0 before Open
	eng  *sid.Engine
	pl   *sid.Player
	out  Output
	roms *sid.ROMs

	pans  [sid.MaxSIDs]sid.Pan
	mutes [sid.MaxSIDs][3]bool
	scope uint16
	// The loop of a fragment: from loopA to loopB when loopOn.
	loopA, loopB time.Duration
	loopOn       bool

	last sid.Snapshot // the registers when the engine was dropped
	err  error        // the last error to show
}

// New makes a session with nothing open.
func New(d Deps) *Session { return &Session{deps: d} }

// Path is the file that is open, or "".
func (s *Session) Path() string { return s.path }

// Tune is the tune that is open, or nil.
func (s *Session) Tune() *sid.Tune { return s.tune }

// Song is the song chosen, 1-based; 0 when nothing is open.
func (s *Session) Song() int { return s.song }

// Err is the last problem (a refused file, a failure to start, a JAM in the
// tune), or nil. A new Open or Play clears it.
func (s *Session) Err() error {
	if s.err != nil {
		return s.err
	}
	if s.pl != nil {
		return s.pl.Err()
	}
	return nil
}

// Open reads a .sid or .mus file (at most sid.MaxFileSize bytes) and makes it
// the current tune, stopping the one before. A MUS file may have a second,
// stereo file with the same name and the extension .str beside it.
func (s *Session) Open(path string) error {
	s.Stop()
	s.err = nil
	data, err := readCapped(path)
	if err != nil {
		s.err = err
		return err
	}
	var t *sid.Tune
	if strings.EqualFold(filepath.Ext(path), ".mus") {
		var str []byte
		base := strings.TrimSuffix(path, filepath.Ext(path))
		for _, ext := range []string{".str", ".STR"} {
			if b, err := readCapped(base + ext); err == nil {
				str = b
				break
			}
		}
		t, err = sid.ParseMUS(data, str)
	} else {
		t, err = sid.Parse(data)
	}
	if err != nil {
		s.err = err
		return err
	}
	s.closeEngine()
	s.last = sid.Snapshot{}
	s.path, s.file, s.tune = path, data, t
	s.song = t.StartSong
	s.loopOn, s.loopA, s.loopB = false, 0, 0
	s.setLengths()
	return nil
}

// Errors of the session, for a user interface to translate.
var (
	// ErrNoTune: there is no tune open.
	ErrNoTune = errors.New("sidplay: no tune is open")
	// ErrTooLarge: the file is larger than sid.MaxFileSize.
	ErrTooLarge = errors.New("sidplay: file is too large")
	// ErrOutput: the audio output could not be started.
	ErrOutput = errors.New("sidplay: the audio output could not be started")
)

// readCapped reads a file of at most sid.MaxFileSize bytes.
func readCapped(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, sid.MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(b) > sid.MaxFileSize {
		return nil, fmt.Errorf("%w: %s is larger than %d bytes", ErrTooLarge, filepath.Base(path), sid.MaxFileSize)
	}
	return b, nil
}

// setLengths finds the lengths of the songs: the table of the file, else the
// database.
func (s *Session) setLengths() {
	s.lengths, s.lenSrc = nil, LengthNone
	if len(s.tune.SongLengths) > 0 {
		s.lengths, s.lenSrc = s.tune.SongLengths, LengthFile
		return
	}
	if s.deps.Lengths != nil {
		if l, ok := s.deps.Lengths(s.file, s.tune); ok && len(l) > 0 {
			s.lengths, s.lenSrc = l, LengthDatabase
		}
	}
}

// RefreshLengths looks the tune up in the database again, for when the
// database was loaded after the file was opened.
func (s *Session) RefreshLengths() {
	if s.tune != nil && s.lenSrc != LengthFile {
		s.setLengths()
	}
}

// Length is the length of the current song, if it is known.
func (s *Session) Length() (time.Duration, LengthSource, bool) {
	if s.song >= 1 && s.song <= len(s.lengths) && s.lengths[s.song-1] > 0 {
		return s.lengths[s.song-1], s.lenSrc, true
	}
	return 0, LengthNone, false
}

// LengthOf is the length of song n (1-based), if it is known.
func (s *Session) LengthOf(n int) (time.Duration, bool) {
	if n >= 1 && n <= len(s.lengths) && s.lengths[n-1] > 0 {
		return s.lengths[n-1], true
	}
	return 0, false
}

// Models are the model of each chip as it will play with the settings now.
func (s *Session) Models() []sid.Model {
	if s.tune == nil {
		return nil
	}
	return sid.ModelsFor(s.tune, s.Model)
}

// PAL says whether the tune plays on PAL timing with the settings now.
func (s *Session) PAL() bool { return s.tune == nil || sid.IsPAL(s.tune, s.Video) }

// PanChoice is what the user chose for a chip: sid.PanDefault means the
// tune's own placement.
func (s *Session) PanChoice(chip int) sid.Pan {
	if chip < 0 || chip >= sid.MaxSIDs {
		return sid.PanDefault
	}
	return s.pans[chip]
}

// Choose makes a song (1-based) the one Play starts next, without starting
// it; while something plays or is paused it plays that song instead.
func (s *Session) Choose(song int) error {
	if s.tune == nil || song < 1 || song > s.tune.Songs {
		return fmt.Errorf("sidplay: no song %d", song)
	}
	if s.State() != sid.Stopped {
		return s.Play(song)
	}
	s.song = song
	return nil
}

// Pans returns where each chip is heard now: the choice, or the default of
// the tune.
func (s *Session) Pans() []sid.Pan {
	if s.tune == nil {
		return nil
	}
	def := s.tune.Pans()
	out := make([]sid.Pan, s.tune.SIDCount())
	for i := range out {
		switch {
		case s.pans[i] != sid.PanDefault:
			out[i] = s.pans[i]
		case i < len(def) && len(def) == len(out):
			out[i] = def[i]
		default:
			out[i] = sid.PanCentre
		}
	}
	return out
}

// ---- the engine ----

// build makes the engine and the player for the settings now.
func (s *Session) build() error {
	if s.tune == nil {
		return ErrNoTune
	}
	s.closeEngine()
	cfg := sid.Config{
		SampleRate: SampleRate, Channels: 2, Video: s.Video, Model: s.Model,
		FoldDown: s.FoldDown, Pan: s.pans, NewChip: s.deps.NewChip,
	}
	if s.tune.BASIC {
		if s.roms == nil {
			if s.deps.LoadROMs == nil {
				return sid.ErrNoBASICROM
			}
			r, err := s.deps.LoadROMs()
			if err != nil {
				return err
			}
			s.roms = r
		}
		cfg.ROMs = s.roms
	} else if !s.tune.MUS && s.deps.LoadROMs != nil {
		// An RSID tune runs on a booted machine when the ROM images of the
		// user's VICE are there, and on the stand-in KERNAL when they are not.
		// A PSID tune runs on the stand-in KERNAL, with the zero page and
		// page 2 of a booted machine when the images are there.
		if s.roms == nil {
			if r, err := s.deps.LoadROMs(); err == nil {
				s.roms = r
			}
		}
		cfg.ROMs = s.roms
	}
	eng, err := sid.NewEngine(s.tune, cfg)
	if err != nil {
		return err
	}
	if s.out == nil {
		out, err := s.deps.output()
		if err != nil {
			eng.Close()
			return fmt.Errorf("%w: %v", ErrOutput, err)
		}
		s.out = out
	}
	pl, err := sid.NewPlayer(eng, s.out)
	if err != nil {
		eng.Close()
		return err
	}
	s.eng, s.pl = eng, pl
	for i := 0; i < sid.MaxSIDs; i++ {
		for v := 0; v < 3; v++ {
			if s.mutes[i][v] {
				pl.SetVoiceMute(i, v, true)
			}
		}
	}
	pl.SetScope(s.scope)
	s.applyLoop()
	return nil
}

func (s *Session) closeEngine() {
	if s.pl != nil {
		if snap := s.pl.Snapshot(); len(snap.SIDs) > 0 {
			s.last = snap
		}
		s.pl.Stop()
		s.pl = nil
	}
	if s.eng != nil {
		s.eng.Close()
		s.eng = nil
	}
}

func (s *Session) applyLoop() {
	if s.pl == nil {
		return
	}
	if s.loopOn && s.loopB > s.loopA {
		if err := s.pl.SetLoop(s.loopA, s.loopB); err != nil {
			s.err = err
		}
	} else {
		s.pl.ClearLoop()
	}
}

// Play starts a song (1-based) from its beginning, making the engine when
// there is none, or when the settings changed since.
func (s *Session) Play(song int) error {
	if s.tune == nil {
		return ErrNoTune
	}
	if song < 1 || song > s.tune.Songs {
		return fmt.Errorf("%w: %d (the tune has %d)", sid.ErrNoSong, song, s.tune.Songs)
	}
	s.err = nil
	s.song = song
	if s.pl == nil {
		if err := s.build(); err != nil {
			s.err = err
			return err
		}
	}
	if err := s.pl.Play(song); err != nil {
		s.err = err
		return err
	}
	return nil
}

// State is what the player is doing.
func (s *Session) State() sid.State {
	if s.pl == nil {
		return sid.Stopped
	}
	return s.pl.State()
}

// Pause pauses a playing song; Resume carries on.
func (s *Session) Pause() {
	if s.pl != nil {
		s.pl.Pause()
	}
}

// Resume continues a paused song.
func (s *Session) Resume() error {
	if s.pl == nil {
		return nil
	}
	return s.pl.Resume()
}

// TogglePause plays the chosen song when stopped, pauses a playing one and
// resumes a paused one.
func (s *Session) TogglePause() error {
	switch s.State() {
	case sid.Playing:
		s.Pause()
	case sid.Paused:
		return s.Resume()
	default:
		if s.tune != nil {
			return s.Play(s.song)
		}
	}
	return nil
}

// Stop ends playback and closes the audio output: nothing runs afterwards.
// The engine is dropped too, so a stopped session holds no chip.
func (s *Session) Stop() {
	s.closeEngine()
	if s.out != nil {
		s.out.Stop()
	}
}

// Close stops and frees everything, the audio device included.
func (s *Session) Close() {
	s.Stop()
	if s.out != nil {
		s.out.Close()
		s.out = nil
	}
}

// Position is the time played in the song.
func (s *Session) Position() time.Duration {
	if s.pl == nil {
		return 0
	}
	return s.pl.Position()
}

// Seek moves to a time in the song.
func (s *Session) Seek(to time.Duration) error {
	if s.pl == nil {
		return sid.ErrNotStarted
	}
	if to < 0 {
		to = 0
	}
	if l, _, ok := s.Length(); ok && to >= l {
		to = max(l-time.Second, 0)
	}
	if err := s.pl.Seek(to); err != nil {
		s.err = err
		return err
	}
	return nil
}

// Snapshot is the registers as of the last frame played; after a stop it is
// what they were then.
func (s *Session) Snapshot() sid.Snapshot {
	if s.pl == nil {
		return s.last
	}
	if snap := s.pl.Snapshot(); len(snap.SIDs) > 0 {
		return snap
	}
	return s.last
}

// Scope returns the newest oscilloscope frame; it is empty while the scope is
// off or nothing plays.
func (s *Session) Scope() sid.ScopeFrame {
	if s.pl == nil {
		return sid.ScopeFrame{}
	}
	return s.pl.Scope()
}

// ---- the settings ----

// restart applies a change that needs a new engine: when something is playing
// or paused, it starts the same song again at the same place; otherwise the
// engine is just dropped, to be made at the next Play.
func (s *Session) restart() error {
	st := s.State()
	if st == sid.Stopped || s.tune == nil {
		s.closeEngine()
		return nil
	}
	pos := s.Position()
	s.closeEngine()
	if err := s.Play(s.song); err != nil {
		return err
	}
	if pos > 0 {
		if err := s.pl.Seek(pos); err != nil {
			return err
		}
	}
	if st == sid.Paused {
		s.Pause()
	}
	return nil
}

// SetVideo chooses PAL, NTSC or the tune's own clock.
func (s *Session) SetVideo(v sid.VideoStandard) error {
	if v == s.Video {
		return nil
	}
	s.Video = v
	return s.restart()
}

// SetModel chooses the SID model for every chip, or the tune's own.
func (s *Session) SetModel(m sid.ModelChoice) error {
	if m == s.Model {
		return nil
	}
	s.Model = m
	return s.restart()
}

// SetMute mutes or unmutes voice 0..2 of chip 0..MaxSIDs-1.
func (s *Session) SetMute(chip, voice int, mute bool) {
	if chip < 0 || chip >= sid.MaxSIDs || voice < 0 || voice > 2 {
		return
	}
	s.mutes[chip][voice] = mute
	if s.pl != nil {
		s.pl.SetVoiceMute(chip, voice, mute)
	}
}

// Muted reports the mute of a voice.
func (s *Session) Muted(chip, voice int) bool {
	if chip < 0 || chip >= sid.MaxSIDs || voice < 0 || voice > 2 {
		return false
	}
	return s.mutes[chip][voice]
}

// SetPan places a chip; sid.PanDefault goes back to what the tune asks for.
func (s *Session) SetPan(chip int, p sid.Pan) {
	if chip < 0 || chip >= sid.MaxSIDs || p > sid.PanRight {
		return
	}
	s.pans[chip] = p
	if s.pl != nil {
		_ = s.pl.SetPan(chip, p)
	}
}

// SetFoldDown mixes every chip into both channels (mono).
func (s *Session) SetFoldDown(on bool) {
	s.FoldDown = on
	if s.pl != nil {
		s.pl.SetFoldDown(on)
	}
}

// SetScope turns the oscilloscope on for the chips in mask (bit i is chip i).
func (s *Session) SetScope(mask uint16) {
	if mask == s.scope {
		return
	}
	s.scope = mask
	if s.pl != nil {
		s.pl.SetScope(mask)
	}
}

// ScopeHistory returns the last 100 ms of the voices of the chips that have the
// scope on (see sid.Player.ScopeHistory); empty while the scope is off.
func (s *Session) ScopeHistory() sid.ScopeFrame {
	if s.pl == nil {
		return sid.ScopeFrame{}
	}
	return s.pl.ScopeHistory()
}

// ScopeErr is why the scope could not be turned on, if it could not.
func (s *Session) ScopeErr() error {
	if s.pl == nil {
		return nil
	}
	return s.pl.ScopeErr()
}

// SetLoopPoints sets the fragment to loop (from < to); LoopOn turns it on.
func (s *Session) SetLoopPoints(from, to time.Duration) error {
	if from < 0 || to <= from {
		return fmt.Errorf("%w: the loop must end after it starts", sid.ErrBadLoop)
	}
	s.loopA, s.loopB = from, to
	s.applyLoop()
	return nil
}

// LoopPoints returns the fragment and whether the loop is on.
func (s *Session) LoopPoints() (from, to time.Duration, on bool) {
	return s.loopA, s.loopB, s.loopOn
}

// SetLoop turns the loop on or off; it needs points (SetLoopPoints).
func (s *Session) SetLoop(on bool) error {
	if on && s.loopB <= s.loopA {
		return fmt.Errorf("%w: set the start and the end of the loop first", sid.ErrBadLoop)
	}
	s.loopOn = on
	s.applyLoop()
	return nil
}

// Tick is called now and then while the UI shows a playing song. It reports
// that the song reached its length: it then goes on to the next song (when
// AutoNext is on and there is one) or stops. A loop turned on never ends.
func (s *Session) Tick() (ended bool) {
	if s.pl == nil {
		return false
	}
	if s.pl.State() == sid.Stopped && s.pl.Err() != nil {
		s.err = s.pl.Err()
		return false
	}
	if s.pl.State() != sid.Playing || s.loopOn {
		return false
	}
	l, _, ok := s.Length()
	if !ok || s.pl.Position() < l {
		return false
	}
	if s.AutoNext && s.song < s.tune.Songs {
		_ = s.Play(s.song + 1)
	} else {
		s.Stop()
	}
	return true
}
