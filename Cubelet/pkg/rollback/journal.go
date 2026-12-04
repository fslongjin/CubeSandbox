// Copyright (c) 2026 Tencent Inc.
// SPDX-License-Identifier: Apache-2.0

package rollback

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type journal struct{ dir string }

func (j *journal) path(id string) string {
	digest := sha256.Sum256([]byte(id))
	return filepath.Join(j.dir, hex.EncodeToString(digest[:])+".json")
}

func openJournal(dir string, quarantine func(string, error)) (*journal, []Record, error) {
	if dir == "" {
		return nil, nil, fmt.Errorf("rollback journal directory is required")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	j := &journal{dir: dir}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	// Unidentifiable files are retained for offline inspection, but cannot
	// establish ownership of any sandbox. Report them again after restart.
	archived, err := os.ReadDir(filepath.Join(dir, "quarantine"))
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	for _, entry := range archived {
		if quarantine != nil {
			quarantine("", fmt.Errorf("unidentified rollback journal %s requires inspection", entry.Name()))
		}
	}
	var records []Record
	for _, entry := range entries {
		name := entry.Name()
		corrupt := strings.HasSuffix(name, ".json.corrupt")
		if !corrupt && !strings.HasSuffix(name, ".json") {
			continue
		}
		path := filepath.Join(dir, name)
		key := strings.TrimSuffix(name, ".corrupt")
		if _, valid := journalFilenameHash(key); !valid && quarantine != nil {
			if err := j.archiveUnidentified(path); err != nil {
				return nil, nil, err
			}
			quarantine("", fmt.Errorf("unidentified rollback journal %s moved to quarantine", name))
			continue
		}
		if corrupt {
			if quarantine == nil {
				return nil, nil, fmt.Errorf("quarantined rollback journal %s requires operator recovery", name)
			}
			quarantine(key, fmt.Errorf("quarantined journal %s requires operator recovery", name))
			continue
		}
		r, readErr := j.readRecord(path)
		if readErr != nil {
			if quarantine == nil {
				return nil, nil, readErr
			}
			if err := os.Rename(path, path+".corrupt"); err != nil {
				return nil, nil, err
			}
			if err := j.syncDir(); err != nil {
				return nil, nil, err
			}
			// Only the filename identifies an owner. Never manufacture a gate
			// from the embedded ID in a record that failed validation.
			quarantine(name, readErr)
			continue
		}
		records = append(records, r)
	}
	return j, records, nil
}

func (j *journal) readRecord(path string) (Record, error) {
	var r Record
	data, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return r, fmt.Errorf("read rollback journal %s: %w", path, err)
	}
	if r.Version != 1 || r.ID == "" || path != j.path(r.ID) {
		return r, fmt.Errorf("invalid rollback journal %s", path)
	}
	for _, id := range r.Evidence.Identities {
		if id.PID <= 1 || id.StartTime == 0 {
			return r, fmt.Errorf("invalid runtime identity in %s", path)
		}
	}
	for _, c := range r.Evidence.Unresolved {
		if c.PID <= 1 || (c.Identity != nil && (c.Identity.PID != c.PID || c.Identity.StartTime == 0)) {
			return r, fmt.Errorf("invalid unresolved runtime in %s", path)
		}
	}
	return r, nil
}

func (j *journal) save(r Record) error {
	if err := os.MkdirAll(j.dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(j.dir, ".rollback-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), j.path(r.ID)); err != nil {
		return err
	}
	return j.syncDir()
}

func (j *journal) remove(id string) error {
	if err := os.Remove(j.path(id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return j.syncDir()
}

func (j *journal) syncDir() error {
	f, err := os.Open(j.dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

// journalFilenameHash accepts exactly the canonical name emitted by path.
func journalFilenameHash(name string) (string, bool) {
	if !strings.HasSuffix(name, ".json") {
		return "", false
	}
	hash := strings.TrimSuffix(name, ".json")
	decoded, err := hex.DecodeString(hash)
	return hash, err == nil && len(decoded) == sha256.Size && hash == strings.ToLower(hash)
}

func (j *journal) archiveUnidentified(path string) error {
	dir := filepath.Join(j.dir, "quarantine")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// A unique destination preserves earlier evidence with the same bad name.
	f, err := os.CreateTemp(dir, "unidentified-*")
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(path, f.Name()); err != nil {
		os.Remove(f.Name())
		return err
	}
	if err := (&journal{dir: dir}).syncDir(); err != nil {
		return err
	}
	return j.syncDir()
}
