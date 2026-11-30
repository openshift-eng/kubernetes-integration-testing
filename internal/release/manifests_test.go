package release

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func crdManifest(name, featureSet string) Manifest {
	annotations := map[string]interface{}{
		"include.release.openshift.io/self-managed-high-availability": "true",
	}
	if featureSet != "" {
		annotations["release.openshift.io/feature-set"] = featureSet
	}
	obj := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "apiextensions.k8s.io/v1",
		"kind":       "CustomResourceDefinition",
		"metadata": map[string]interface{}{
			"name":        name,
			"annotations": annotations,
		},
	}}
	return Manifest{Filename: name + "-" + featureSet + ".crd.yaml", Obj: obj}
}

func nsManifest(name string) Manifest {
	obj := &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": "v1",
		"kind":       "Namespace",
		"metadata":   map[string]interface{}{"name": name},
	}}
	return Manifest{Filename: name + ".yaml", Obj: obj}
}

func TestSplitCRDsKeepsAllVariants(t *testing.T) {
	// Payloads carry several feature-set variants of the same CRD name;
	// collapsing them here would drop the CRD entirely whenever the
	// surviving variant does not match the requested feature set.
	manifests := []Manifest{
		nsManifest("openshift-config"),
		crdManifest("infrastructures.config.openshift.io", "Default"),
		crdManifest("infrastructures.config.openshift.io", "OKD"),
		crdManifest("infrastructures.config.openshift.io", "TechPreviewNoUpgrade"),
		crdManifest("oauths.config.openshift.io", ""),
	}

	crds, rest := SplitCRDs(manifests)

	require.Len(t, crds, 4, "every CRD variant must survive the split")
	assert.Len(t, rest, 1)
}

func TestMatchesProfileSelectsSingleVariant(t *testing.T) {
	variants := []Manifest{
		crdManifest("infrastructures.config.openshift.io", "Default"),
		crdManifest("infrastructures.config.openshift.io", "OKD"),
		crdManifest("infrastructures.config.openshift.io", "TechPreviewNoUpgrade"),
	}

	for _, tc := range []struct {
		featureSet string
		want       string
	}{
		{"Default", "Default"},
		{"TechPreviewNoUpgrade", "TechPreviewNoUpgrade"},
	} {
		var matched []string
		for _, v := range variants {
			if MatchesProfile(v.Obj.GetAnnotations(), tc.featureSet) {
				matched = append(matched, v.Filename)
			}
		}
		assert.Equal(t, []string{"infrastructures.config.openshift.io-" + tc.want + ".crd.yaml"}, matched,
			"feature set %s must select exactly the %s variant", tc.featureSet, tc.want)
	}
}
