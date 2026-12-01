package daemon

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/openshift-eng/kubernetes-integration-testing/api/v1alpha1"
	pb "github.com/openshift-eng/kubernetes-integration-testing/daemon/grpc"
)

func TestKitClusterFromSpec(t *testing.T) {
	t.Run("materializes the KitCluster the client asked for", func(t *testing.T) {
		kc, err := kitClusterFromSpec(&pb.ClusterSpec{
			Name:        "my-cluster",
			Provider:    "kind",
			Image:       "registry.example/ocp/release:5.1",
			KubeVersion: "v1.36.1",
			FeatureSet:  "TechPreviewNoUpgrade",
			Workers:     3,
		})
		require.NoError(t, err)

		// The daemon owns the resource identity: the client never sends it.
		assert.Equal(t, "kit.openshift.io/v1alpha1", kc.APIVersion)
		assert.Equal(t, "KitCluster", kc.Kind)
		assert.Equal(t, v1alpha1.KitClusterName, kc.Name)

		assert.Equal(t, "my-cluster", kc.Spec.ClusterName)
		assert.Equal(t, "kind", kc.Spec.Provider)
		assert.Equal(t, "registry.example/ocp/release:5.1", kc.Spec.Image)
		assert.Equal(t, "v1.36.1", kc.Spec.KubeVersion)
		assert.Equal(t, "TechPreviewNoUpgrade", kc.Spec.FeatureSet)
		assert.Equal(t, 3, kc.Spec.Workers)
	})

	t.Run("normalizes the kube version to the canonical v-prefixed form", func(t *testing.T) {
		kc, err := kitClusterFromSpec(&pb.ClusterSpec{Name: "kv", Provider: "kwok", KubeVersion: "1.36"})
		require.NoError(t, err)
		assert.Equal(t, "v1.36", kc.Spec.KubeVersion)
	})

	t.Run("leaves an unset kube version empty", func(t *testing.T) {
		kc, err := kitClusterFromSpec(&pb.ClusterSpec{Name: "kv", Provider: "kwok"})
		require.NoError(t, err)
		assert.Empty(t, kc.Spec.KubeVersion)
	})

	t.Run("rejects an invalid kube version", func(t *testing.T) {
		_, err := kitClusterFromSpec(&pb.ClusterSpec{Name: "kv", Provider: "kwok", KubeVersion: "1"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), `invalid kube version "1"`)
	})

	t.Run("rejects an invalid cluster name", func(t *testing.T) {
		for _, name := range []string{"", "My-Cluster", "kit-foo"} {
			_, err := kitClusterFromSpec(&pb.ClusterSpec{Name: name, Provider: "kwok"})
			assert.Error(t, err, name)
		}
	})

	t.Run("rejects a missing spec", func(t *testing.T) {
		_, err := kitClusterFromSpec(nil)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "cluster spec is required")
	})
}
