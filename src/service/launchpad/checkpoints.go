package launchpad

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func syncDirectory(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (s *Service) sweep(ctx context.Context) {
	entries, err := os.ReadDir(s.cfg.Root)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, err := entry.Info()
		if err != nil || time.Since(info.ModTime()) < time.Hour {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".capture-") {
			_ = os.Remove(filepath.Join(s.cfg.Root, name))
			continue
		}
		id := strings.TrimSuffix(name, ".zip")
		if name == id || !validID(id) {
			continue
		}
		job, err := s.cfg.Store.Get(ctx, id)
		if errors.Is(err, ErrNotFound) || (err == nil && (job.RefConfirmed || !job.Active && time.Since(job.Created) > 24*time.Hour)) {
			_ = os.Remove(filepath.Join(s.cfg.Root, name))
		}
	}
}
