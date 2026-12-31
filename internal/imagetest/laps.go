package imagetest

import (
	"fmt"
	"strings"
	"time"
)

// laps is when each command of a cleanup began and how long it took, from the end of its last try,
// for a red: what held a disk while a try failed can be gone by the time it is asked for, and the
// times say how long that was, and which command filled it. It is for a reader alone: it decides
// nothing. Its clock is now. A nil laps times nothing, for a command no detach runs.
type laps struct {
	now  func() time.Time
	from time.Time
	said []string
}

// tryEnded begins the record again: a try has just ended.
func (l *laps) tryEnded() {
	if l != nil {
		l.from, l.said = l.now(), nil
	}
}

// lap times the command what, from this call to the call of the func it answers. One before the
// first try is not kept.
func (l *laps) lap(what string) (ended func()) {
	if l == nil {
		return func() {}
	}
	began := l.now()
	return func() {
		if !l.from.IsZero() {
			l.said = append(l.said, fmt.Sprintf("at %s, took %s: %s", began.Sub(l.from).Round(time.Millisecond), l.now().Sub(began).Round(time.Millisecond), what))
		}
	}
}

// since is the record, a line each, after a line break; "" where no try has ended.
func (l *laps) since() string {
	if l == nil || l.from.IsZero() {
		return ""
	}
	return fmt.Sprintf("\nthe last try ended %s before this; each command since, by when it began after that end:\n%s",
		l.now().Sub(l.from).Round(time.Millisecond), strings.Join(l.said, "\n"))
}
