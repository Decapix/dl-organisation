package editor

import "os"

// Fake is a test double for Editor. It lives in the production package rather
// than a _test.go file because the actions package needs it too.
type Fake struct {
	// Result is what Edit returns.
	Result string
	// Err, when non-nil, is what Edit returns instead.
	Err error
	// Seen records the content Edit was handed, so tests can assert that the
	// current note was passed in.
	Seen string
	// Calls counts invocations.
	Calls int
	// Hook, when set, is what Edit returns instead of Result. It runs while
	// the "editor" is notionally open, so a test can look at the world at
	// that moment — for instance, check that the store lock is free.
	Hook func(initial string) (string, error)

	// Path is the file EditFile was last handed.
	Path string
	// FileHook, when set, runs in place of the default EditFile behaviour,
	// while the "editor" is open on path.
	FileHook func(path string) error
}

// Edit implements Editor.
func (f *Fake) Edit(initial string) (string, error) {
	f.Calls++
	f.Seen = initial
	if f.Err != nil {
		return "", f.Err
	}
	if f.Hook != nil {
		return f.Hook(initial)
	}
	return f.Result, nil
}

// EditFile implements Editor. Unless FileHook says otherwise it saves Result
// into the file, the way a user typing it would; an empty Result leaves the
// file as it was, like quitting without writing.
func (f *Fake) EditFile(path string) error {
	f.Calls++
	f.Path = path
	if f.Err != nil {
		return f.Err
	}
	if f.FileHook != nil {
		return f.FileHook(path)
	}
	if f.Result == "" {
		return nil
	}
	return os.WriteFile(path, []byte(f.Result+"\n"), 0o644)
}
