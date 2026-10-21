package sync

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/sync/errgroup"
)

const (
	defaultDebounce     = 500 * time.Millisecond
	defaultCeiling      = 5 * time.Second
	defaultPollInterval = 1 * time.Second
	defaultUploadLimit  = 8
)

// Config configures the sync daemon.
type Config struct {
	WorkDir      string
	Store        ObjectStore
	Debounce     time.Duration // idle window before flush (default 500ms)
	Ceiling      time.Duration // max wait since first dirty (default 5s)
	UseFSNotify  *bool
	PollInterval time.Duration
	UploadLimit  int // max concurrent Put/Delete (default 8)
}

// Daemon watches workDir and uploads changed files to Store after debounce.
type Daemon struct {
	workDir      string
	store        ObjectStore
	debounce     time.Duration
	ceiling      time.Duration
	useFSNotify  bool
	pollInterval time.Duration
	uploadLimit  int

	mu           sync.Mutex
	pending      map[string]struct{}
	timer        *time.Timer
	ceilingTimer *time.Timer
	watcher      *fsnotify.Watcher
	stopCh       chan struct{}
	doneCh       chan struct{}
	lastScan     map[string]time.Time
}

// New creates a sync daemon from cfg.
func New(cfg Config) (*Daemon, error) {
	if cfg.WorkDir == "" {
		return nil, errors.New("sync: WorkDir is required")
	}
	if cfg.Store == nil {
		return nil, errors.New("sync: Store is required")
	}
	workDir, err := filepath.Abs(cfg.WorkDir)
	if err != nil {
		return nil, err
	}

	debounce := cfg.Debounce
	if debounce <= 0 {
		debounce = defaultDebounce
	}
	ceiling := cfg.Ceiling
	if ceiling <= 0 {
		ceiling = defaultCeiling
	}
	pollInterval := cfg.PollInterval
	if pollInterval <= 0 {
		pollInterval = defaultPollInterval
	}
	uploadLimit := cfg.UploadLimit
	if uploadLimit <= 0 {
		uploadLimit = defaultUploadLimit
	}
	useFSNotify := true
	if cfg.UseFSNotify != nil {
		useFSNotify = *cfg.UseFSNotify
	}

	return &Daemon{
		workDir:      workDir,
		store:        cfg.Store,
		debounce:     debounce,
		ceiling:      ceiling,
		useFSNotify:  useFSNotify,
		pollInterval: pollInterval,
		uploadLimit:  uploadLimit,
		pending:      make(map[string]struct{}),
		lastScan:     make(map[string]time.Time),
	}, nil
}

// Restore downloads all store objects into workDir.
func (d *Daemon) Restore(ctx context.Context) error {
	keys, err := d.store.List(ctx, "")
	if err != nil {
		return err
	}
	for _, key := range keys {
		if !ShouldSync(key) {
			continue
		}
		data, err := d.store.Get(ctx, key)
		if err != nil {
			return fmt.Errorf("sync restore get %q: %w", key, err)
		}
		dst := filepath.Join(d.workDir, filepath.FromSlash(key))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Start begins watching workDir for changes.
func (d *Daemon) Start(ctx context.Context) error {
	d.mu.Lock()
	if d.stopCh != nil {
		d.mu.Unlock()
		return errors.New("sync: already started")
	}
	d.stopCh = make(chan struct{})
	d.doneCh = make(chan struct{})
	d.mu.Unlock()

	if d.useFSNotify {
		watcher, err := fsnotify.NewWatcher()
		if err != nil {
			return d.startPolling(ctx)
		}
		if err := addWatchRecursive(watcher, d.workDir); err != nil {
			_ = watcher.Close()
			return d.startPolling(ctx)
		}
		d.watcher = watcher
		go d.runFSNotify(ctx)
		return nil
	}

	return d.startPolling(ctx)
}

func (d *Daemon) startPolling(ctx context.Context) error {
	go d.runPoll(ctx)
	return nil
}

// Stop stops the watcher and flushes pending uploads.
func (d *Daemon) Stop() error {
	d.mu.Lock()
	if d.stopCh == nil {
		d.mu.Unlock()
		return nil
	}
	close(d.stopCh)
	d.stopTimersLocked()
	if d.watcher != nil {
		_ = d.watcher.Close()
	}
	doneCh := d.doneCh
	d.mu.Unlock()

	<-doneCh
	return d.Flush(context.Background())
}

// Flush uploads all pending changes immediately (suspend/terminate / force sync).
func (d *Daemon) Flush(ctx context.Context) error {
	d.mu.Lock()
	d.stopTimersLocked()
	d.mu.Unlock()
	return d.flush(ctx)
}

func (d *Daemon) runFSNotify(ctx context.Context) {
	defer close(d.doneCh)

	for {
		select {
		case <-ctx.Done():
			return
		case <-d.stopCh:
			return
		case event, ok := <-d.watcher.Events:
			if !ok {
				return
			}
			if event.Has(fsnotify.Chmod) && !event.Has(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) {
				continue
			}
			d.handlePath(event.Name)
			if event.Has(fsnotify.Create) {
				if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
					_ = addWatchRecursive(d.watcher, event.Name)
				}
			}
		case err, ok := <-d.watcher.Errors:
			if !ok {
				return
			}
			_ = err
		}
	}
}

func (d *Daemon) runPoll(ctx context.Context) {
	defer close(d.doneCh)

	ticker := time.NewTicker(d.pollInterval)
	defer ticker.Stop()

	d.scanOnce()

	for {
		select {
		case <-ctx.Done():
			return
		case <-d.stopCh:
			return
		case <-ticker.C:
			d.scanOnce()
		}
	}
}

func (d *Daemon) scanOnce() {
	_ = filepath.Walk(d.workDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if shouldSkipDir(path, d.workDir) {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(d.workDir, path)
		if err != nil {
			return nil
		}
		key := filepath.ToSlash(rel)
		if !ShouldSync(key) {
			return nil
		}
		mod := info.ModTime()
		d.mu.Lock()
		prev, ok := d.lastScan[key]
		if ok && !mod.After(prev) {
			d.mu.Unlock()
			return nil
		}
		d.lastScan[key] = mod
		d.mu.Unlock()
		d.handlePath(path)
		return nil
	})
}

func (d *Daemon) handlePath(absPath string) {
	rel, err := filepath.Rel(d.workDir, absPath)
	if err != nil {
		return
	}
	key := filepath.ToSlash(rel)
	if !ShouldSync(key) {
		return
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.stopCh != nil {
		select {
		case <-d.stopCh:
			return
		default:
		}
	}

	d.pending[key] = struct{}{}
	if d.timer != nil {
		d.timer.Stop()
	}
	d.timer = time.AfterFunc(d.debounce, func() {
		_ = d.flush(context.Background())
	})
	// Ceiling: first dirty starts a non-resetting max-wait (§9.5).
	if d.ceilingTimer == nil {
		d.ceilingTimer = time.AfterFunc(d.ceiling, func() {
			_ = d.flush(context.Background())
		})
	}
}

func (d *Daemon) stopTimersLocked() {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if d.ceilingTimer != nil {
		d.ceilingTimer.Stop()
		d.ceilingTimer = nil
	}
}

func (d *Daemon) flush(ctx context.Context) error {
	d.mu.Lock()
	d.stopTimersLocked()
	pending := d.pending
	d.pending = make(map[string]struct{})
	d.mu.Unlock()

	if len(pending) == 0 {
		return nil
	}

	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(d.uploadLimit)
	for key := range pending {
		key := key
		g.Go(func() error {
			src := filepath.Join(d.workDir, filepath.FromSlash(key))
			info, err := os.Stat(src)
			if err != nil {
				if os.IsNotExist(err) {
					return d.store.Delete(ctx, key)
				}
				return err
			}
			if info.IsDir() {
				return nil
			}
			data, err := os.ReadFile(src)
			if err != nil {
				return err
			}
			return d.store.Put(ctx, key, data)
		})
	}
	return g.Wait()
}

func addWatchRecursive(w *fsnotify.Watcher, root string) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			if path != root && shouldSkipDir(path, root) {
				return filepath.SkipDir
			}
			if err := w.Add(path); err != nil {
				return err
			}
		}
		return nil
	})
}

func shouldSkipDir(absPath, workDir string) bool {
	rel, err := filepath.Rel(workDir, absPath)
	if err != nil {
		return false
	}
	key := filepath.ToSlash(rel)
	if key == "." {
		return false
	}
	key += "/"
	for _, p := range ignorePrefixes {
		if hasPrefix(key, p) {
			return true
		}
	}
	return false
}
