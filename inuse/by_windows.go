package inuse

import (
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/birdtable/go-files/internal/fileid"
	"github.com/birdtable/go-files/internal/winapi"
)

// by is By's answer from Restart Manager (winapi.ProgramsUsing). A path that is not full, or that
// names a device, a pipe or a host's pipes share, is refused here, before anything is opened.
func by(path string) ([]Program, error) {
	switch {
	case !filepath.IsAbs(path):
		return nil, fmt.Errorf("the path is not a full one: %w", fs.ErrInvalid)
	case fileid.DevicePath(path) || winapi.PipesShare(path):
		return nil, fmt.Errorf("the path names a device or a pipe, or is on a host's pipes share, and nothing was opened: %w", fs.ErrInvalid)
	}
	using, err := winapi.ProgramsUsing(path)
	if err != nil {
		return nil, err //nolint:wrapcheck // go.errors.2: By wraps it, with the path and ErrCannotAsk
	}
	programs := make([]Program, 0, len(using))
	for _, p := range using {
		programs = append(programs, Program{PID: int(p.PID), Name: p.Name})
	}
	return programs, nil
}
