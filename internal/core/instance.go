package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Instance is the small record kept in the data volume. It shows that an
// update or a rollback kept the same volume: the page tells which version
// created the instance and which one started before the current one.
//
// The format stays readable by every 0.1.x version: fields are only added,
// never renamed, and unknown fields are ignored. A rollback therefore reads
// the file written by a newer version.
type Instance struct {
	Format          int       `json:"format"`
	Created         time.Time `json:"created"`
	CreatedWith     string    `json:"created_with"`
	PreviousVersion string    `json:"previous_version,omitempty"`
	CurrentVersion  string    `json:"current_version"`
	Started         time.Time `json:"started"`
}

const instanceFile = "instance.json"

// VolumeState describes the data volume for the page, without hiding a
// failure: an unwritable volume is reported, never shown as working.
type VolumeState struct {
	Instance *Instance
	Problem  string
}

// OpenInstance records this start in dir/instance.json. A missing file
// starts a new instance. A file it cannot read or write gives a Problem; the
// page still opens and shows it.
func OpenInstance(dir, running string, now time.Time) VolumeState {
	path := filepath.Join(dir, instanceFile)
	var record Instance
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err = json.Unmarshal(raw, &record); err != nil || record.Format < 1 || record.CreatedWith == "" {
			return VolumeState{Problem: "Le fichier instance.json du volume est illisible ; il n’a pas été modifié."}
		}
		record.PreviousVersion = record.CurrentVersion
	case errors.Is(err, os.ErrNotExist):
		record = Instance{Format: 1, Created: now.UTC(), CreatedWith: running}
	default:
		return VolumeState{Problem: fmt.Sprintf("Le volume de données ne peut pas être lu (%s).", describe(err))}
	}
	record.CurrentVersion = running
	record.Started = now.UTC()
	if err = writeAtomically(dir, path, record); err != nil {
		return VolumeState{Problem: fmt.Sprintf("Le volume de données n’accepte pas l’écriture (%s).", describe(err))}
	}
	return VolumeState{Instance: &record}
}

// writeAtomically replaces path with record as JSON: a reader sees the old
// file or the new one, never a partial write.
func writeAtomically(dir, path string, record any) error {
	raw, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+strings.TrimSuffix(filepath.Base(path), ".json")+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(append(raw, '\n')); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// describe keeps the reason without the host path.
func describe(err error) string {
	switch {
	case errors.Is(err, os.ErrPermission):
		return "permission refusée"
	case errors.Is(err, os.ErrNotExist):
		return "dossier absent"
	default:
		var pathErr *os.PathError
		if errors.As(err, &pathErr) {
			return pathErr.Err.Error()
		}
		return err.Error()
	}
}
