package cluster

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/spf13/afero"

	"github.com/openshift-eng/kubernetes-integration-testing/internal/host/store"
)

const metadataFile = "cluster.json"

// Metadata is the daemon-owned record of a cluster, persisted in its
// cluster directory and read back when the daemon restarts.
type Metadata struct {
	Name   string            `json:"name"`
	Labels map[string]string `json:"labels,omitempty"`
}

// SaveMetadata persists m in the cluster directory of the cluster
// named name.
func SaveMetadata(s store.Store, name string, m Metadata) error {
	dir, err := s.ClusterDir(name)
	if err != nil {
		return err
	}
	data, err := json.Marshal(m)
	if err != nil {
		return fmt.Errorf("marshaling cluster metadata: %w", err)
	}
	if err := afero.WriteFile(s.Fs(), filepath.Join(dir, metadataFile), data, 0o600); err != nil {
		return fmt.Errorf("writing cluster metadata: %w", err)
	}
	return nil
}

// LoadMetadata returns the record persisted for the cluster named name.
// A missing file reads as a zero record.
func LoadMetadata(s store.Store, name string) (Metadata, error) {
	dir, err := s.ClusterDir(name)
	if err != nil {
		return Metadata{}, err
	}
	path := filepath.Join(dir, metadataFile)
	exists, err := afero.Exists(s.Fs(), path)
	if err != nil {
		return Metadata{}, err
	}
	if !exists {
		return Metadata{}, nil
	}
	data, err := afero.ReadFile(s.Fs(), path)
	if err != nil {
		return Metadata{}, fmt.Errorf("reading cluster metadata: %w", err)
	}
	var m Metadata
	if err := json.Unmarshal(data, &m); err != nil {
		return Metadata{}, fmt.Errorf("parsing cluster metadata: %w", err)
	}
	return m, nil
}
