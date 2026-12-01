package v1alpha1_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v1alpha1 "github.com/openshift-eng/kubernetes-integration-testing/internal/api/v1alpha1"
)

// clientManifest is the manifest the client module builds for Create
// (client/cluster.go, kitClusterManifest). The literal is duplicated
// here on purpose: this test is the wire contract between the client
// module and the KitCluster CRD served by the daemon. If either side
// changes, this test and the golden assertion in
// client/cluster_test.go must change together.
const clientManifest = `{"apiVersion":"kit.openshift.io/v1alpha1","kind":"KitCluster","metadata":{"name":"cluster"},"spec":{"clusterName":"wire-test","provider":"kind","image":"registry.example/ocp/release:5.1","kubeVersion":"v1.36.4","featureSet":"TechPreviewNoUpgrade","workers":3}}`

func TestClientManifestDecodesIntoKitCluster(t *testing.T) {
	assert.Equal(t, "kit.openshift.io/v1alpha1", v1alpha1.GroupVersion.String())

	var kc v1alpha1.KitCluster
	require.NoError(t, json.Unmarshal([]byte(clientManifest), &kc))
	assert.Equal(t, "cluster", kc.Name)
	assert.Equal(t, "kit.openshift.io/v1alpha1", kc.APIVersion)
	assert.Equal(t, "KitCluster", kc.Kind)
	assert.Equal(t, "wire-test", kc.Spec.ClusterName)
	assert.Equal(t, "kind", kc.Spec.Provider)
	assert.Equal(t, "registry.example/ocp/release:5.1", kc.Spec.Image)
	assert.Equal(t, "v1.36.4", kc.Spec.KubeVersion)
	assert.Equal(t, "TechPreviewNoUpgrade", kc.Spec.FeatureSet)
	assert.Equal(t, 3, kc.Spec.Workers)
}
