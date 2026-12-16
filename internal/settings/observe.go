package settings

import "sync"

// Observers of the settings file. A program that keeps the settings in memory
// subscribes to learn of every edit made through this package, with the text
// that was written, so it never has to read the file again to see its own
// change. A test installs a load observer to see who reads the file.
var observers struct {
	mu    sync.Mutex
	next  int
	subs  map[int]func(path, text string)
	load  func(path string)
	write func(path string)
}

// Subscribe calls f after every successful write of a settings file by this
// package (every Set function), with the path and the new text of the file. f
// runs on the goroutine of the writer and must not block. The returned
// function removes the subscription.
func Subscribe(f func(path, text string)) (cancel func()) {
	observers.mu.Lock()
	defer observers.mu.Unlock()
	if observers.subs == nil {
		observers.subs = map[int]func(string, string){}
	}
	id := observers.next
	observers.next++
	observers.subs[id] = f
	return func() {
		observers.mu.Lock()
		delete(observers.subs, id)
		observers.mu.Unlock()
	}
}

func notifyWritten(path, text string) {
	observers.mu.Lock()
	subs := make([]func(string, string), 0, len(observers.subs))
	for _, f := range observers.subs {
		subs = append(subs, f)
	}
	observers.mu.Unlock()
	for _, f := range subs {
		f(path, text)
	}
}

// SetLoadObserver makes Load call f with the path before it reads the file
// (tests use it to find reads on a thread that must not touch the disk). The
// returned function puts the previous observer back.
func SetLoadObserver(f func(path string)) (restore func()) {
	observers.mu.Lock()
	prev := observers.load
	observers.load = f
	observers.mu.Unlock()
	return func() {
		observers.mu.Lock()
		observers.load = prev
		observers.mu.Unlock()
	}
}

func observeLoad(path string) {
	observers.mu.Lock()
	f := observers.load
	observers.mu.Unlock()
	if f != nil {
		f(path)
	}
}

// SetWriteObserver makes every write of a settings file call f with the path
// before the file is read for the edit (tests use it to find writes on a
// thread that must not touch the disk). The returned function puts the
// previous observer back.
func SetWriteObserver(f func(path string)) (restore func()) {
	observers.mu.Lock()
	prev := observers.write
	observers.write = f
	observers.mu.Unlock()
	return func() {
		observers.mu.Lock()
		observers.write = prev
		observers.mu.Unlock()
	}
}

func observeWrite(path string) {
	observers.mu.Lock()
	f := observers.write
	observers.mu.Unlock()
	if f != nil {
		f(path)
	}
}
