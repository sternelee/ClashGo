// Package backup exports and restores the app's profiles and settings as a
// single JSON document.
package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"sternelee/clashgo/internal/profile"
)

// Version is the backup document's format version.
const Version = 1

// Document is what a backup file holds.
type Document struct {
	Version   int             `json:"version"`
	CreatedAt time.Time       `json:"createdAt"`
	Settings  json.RawMessage `json:"settings,omitempty"`
	ActiveID  string          `json:"activeId,omitempty"`
	Profiles  []profile.Entry `json:"profiles"`
}

// Export writes every profile (with its YAML) and the raw settings JSON into a
// backup document.
func Export(store *profile.Store, settingsJSON []byte) ([]byte, error) {
	if store == nil {
		return nil, errors.New("backup: no profile store")
	}
	idx, err := store.List()
	if err != nil {
		return nil, err
	}
	doc := Document{Version: Version, CreatedAt: time.Now(), Settings: settingsJSON, ActiveID: idx.Active}
	for _, p := range idx.Profiles {
		data, err := store.YAML(p.ID)
		if err != nil {
			return nil, fmt.Errorf("backup: read %q: %w", p.Name, err)
		}
		doc.Profiles = append(doc.Profiles, profile.Entry{Profile: p, YAML: string(data)})
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Import restores a backup document into store, replacing the profile list.
// It returns the document's settings JSON, which may be empty, and the active
// profile id (which may be empty).
func Import(data []byte, store *profile.Store) (settingsJSON []byte, activeID string, err error) {
	if store == nil {
		return nil, "", errors.New("backup: no profile store")
	}
	var doc Document
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, "", fmt.Errorf("backup: not a backup file: %w", err)
	}
	if doc.Version > Version {
		return nil, "", fmt.Errorf("backup: version %d is newer than this app reads (%d)", doc.Version, Version)
	}
	// Build the new store contents aside, then swap: a failed import leaves
	// the current profiles alone.
	for _, e := range doc.Profiles {
		if e.ID == "" || e.Name == "" {
			return nil, "", errors.New("backup: a profile has no id or name")
		}
	}
	if err := store.Replace(doc.Profiles, doc.ActiveID); err != nil {
		return nil, "", err
	}
	idx, err := store.List()
	if err != nil {
		return nil, "", err
	}
	return doc.Settings, idx.Active, nil
}
