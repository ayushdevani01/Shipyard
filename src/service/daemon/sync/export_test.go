package sync

import "time"

// DefaultDebounce exposes the production debounce default for tests.
func DefaultDebounce() time.Duration { return defaultDebounce }

// DefaultCeiling exposes the production max-wait ceiling for tests.
func DefaultCeiling() time.Duration { return defaultCeiling }

// DebounceForTest exposes the daemon's effective debounce for tests.
func (d *Daemon) DebounceForTest() time.Duration { return d.debounce }

// CeilingForTest exposes the daemon's effective ceiling for tests.
func (d *Daemon) CeilingForTest() time.Duration { return d.ceiling }
