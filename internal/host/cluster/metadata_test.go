package cluster

import (
	"path/filepath"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/openshift-eng/kubernetes-integration-testing/internal/host/store"
)

func memStore(t *testing.T) (store.Store, afero.Fs) {
	t.Helper()
	fs := afero.NewMemMapFs()
	s, err := store.NewWithRoot(fs, "/data")
	require.NoError(t, err)
	return s, fs
}

func TestSaveLoadMetadata(t *testing.T) {
	for _, m := range []Metadata{
		{Name: "a", Labels: map[string]string{"env": "ci", "team": "mco"}},
		{Name: "b"}, // no labels: the record is written regardless
	} {
		s, _ := memStore(t)
		require.NoError(t, SaveMetadata(s, m.Name, m))
		got, err := LoadMetadata(s, m.Name)
		require.NoError(t, err)
		assert.Equal(t, m, got)
	}
}

func TestLoadMetadataMissing(t *testing.T) {
	s, _ := memStore(t)

	m, err := LoadMetadata(s, "never-created")
	require.NoError(t, err)
	assert.Equal(t, Metadata{}, m)
}

func TestLoadMetadataCorrupt(t *testing.T) {
	s, fs := memStore(t)
	require.NoError(t, SaveMetadata(s, "a", Metadata{Name: "a"}))

	dir, err := s.ClusterDir("a")
	require.NoError(t, err)
	require.NoError(t, afero.WriteFile(fs, filepath.Join(dir, "cluster.json"), []byte("not json"), 0o600))

	_, err = LoadMetadata(s, "a")
	require.Error(t, err)
}
