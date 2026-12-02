package reconciler_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/openshift-eng/kubernetes-integration-testing/internal/controller/reconciler"
)

func TestInstallOrdersByTierThenFilename(t *testing.T) {
	crdYAML := `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: foos.example.com
spec:
  group: example.com
  names:
    kind: Foo
    plural: foos
  scope: Cluster
  versions:
    - name: v1
      served: true
      storage: true
      schema:
        openAPIV3Schema:
          type: object
`
	crYAML1 := `apiVersion: example.com/v1
kind: Foo
metadata:
  name: second
`
	crYAML2 := `apiVersion: example.com/v1
kind: Foo
metadata:
  name: first
`
	vapYAML := `apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingAdmissionPolicy
metadata:
  name: test-policy
`

	// VAP sorts first alphabetically (00) but belongs to tier 2, CRD (02) is tier 0, CRs (03, 04) are tier 1.
	// The installer must reorder by tier: CRD → CRs (filename order) → VAP.
	fsys := fstest.MapFS{
		"00-vap.yaml":     {Data: []byte(vapYAML)},
		"02-crd.yaml":     {Data: []byte(crdYAML)},
		"03-cr.yaml":      {Data: []byte(crYAML1)},
		"04-another.yaml": {Data: []byte(crYAML2)},
	}

	history := &applyHistory{}
	crdFake := newFakeCRDClient(history)
	dynFake := &recordingDynClient{history: history}

	installer := reconciler.NewManifestInstaller(crdFake, dynFake, &fakeDiscovery{}, testBackoff, slog.Default())

	if err := installer.Install(context.Background(), fsys); err != nil {
		t.Fatal(err)
	}

	wantOps := []string{
		"crd:foos.example.com",
		"dyn:Foo/second",
		"dyn:Foo/first",
		"dyn:ValidatingAdmissionPolicy/test-policy",
	}
	if len(history.ops) != len(wantOps) {
		t.Fatalf("expected %d ops, got %v", len(wantOps), history.ops)
	}
	for i, want := range wantOps {
		if history.ops[i] != want {
			t.Errorf("op[%d]: got %q, want %q", i, history.ops[i], want)
		}
	}
}

func TestInstallCRDsBeforeVAPs(t *testing.T) {
	crdYAML := `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: foos.example.com
spec:
  group: example.com
  names:
    kind: Foo
    plural: foos
  scope: Cluster
  versions:
    - name: v1
      served: true
      storage: true
      schema:
        openAPIV3Schema:
          type: object
`
	vapYAML := `apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingAdmissionPolicy
metadata:
  name: test-policy
`

	fsys := fstest.MapFS{
		"01-vap.yaml": {Data: []byte(vapYAML)},
		"02-crd.yaml": {Data: []byte(crdYAML)},
	}

	history := &applyHistory{}
	crdFake := newFakeCRDClient(history)
	dynFake := &recordingDynClient{history: history}

	installer := reconciler.NewManifestInstaller(crdFake, dynFake, &fakeDiscovery{}, testBackoff, slog.Default())

	if err := installer.Install(context.Background(), fsys); err != nil {
		t.Fatal(err)
	}

	wantOps := []string{
		"crd:foos.example.com",
		"dyn:ValidatingAdmissionPolicy/test-policy",
	}
	if len(history.ops) != len(wantOps) {
		t.Fatalf("expected %d ops, got %v", len(wantOps), history.ops)
	}
	for i, want := range wantOps {
		if history.ops[i] != want {
			t.Errorf("op[%d]: got %q, want %q", i, history.ops[i], want)
		}
	}
}

func TestInstallRetriesTransientAPIFailures(t *testing.T) {
	crdYAML := `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: foos.example.com
spec:
  group: example.com
  names:
    kind: Foo
    plural: foos
  scope: Cluster
  versions:
    - name: v1
      served: true
      storage: true
      schema:
        openAPIV3Schema:
          type: object
`
	fsys := fstest.MapFS{"00-crd.yaml": {Data: []byte(crdYAML)}}

	history := &applyHistory{}
	crdFake := &flakyCRDClient{CRDClient: newFakeCRDClient(history), failures: 2}

	installer := reconciler.NewManifestInstaller(crdFake, &recordingDynClient{history: history}, &fakeDiscovery{}, testBackoff, slog.Default())

	if err := installer.Install(context.Background(), fsys); err != nil {
		t.Fatalf("transient failures should be retried: %v", err)
	}
	if len(history.ops) != 1 || history.ops[0] != "crd:foos.example.com" {
		t.Errorf("expected the CRD to be applied once, got %v", history.ops)
	}
}

func TestInstallFailsWhenAPIKeepsFailing(t *testing.T) {
	crdYAML := `apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: foos.example.com
spec:
  group: example.com
  names:
    kind: Foo
    plural: foos
  scope: Cluster
  versions:
    - name: v1
      served: true
      storage: true
      schema:
        openAPIV3Schema:
          type: object
`
	fsys := fstest.MapFS{"00-crd.yaml": {Data: []byte(crdYAML)}}

	history := &applyHistory{}
	crdFake := &flakyCRDClient{CRDClient: newFakeCRDClient(history), failures: 1000}

	installer := reconciler.NewManifestInstaller(crdFake, &recordingDynClient{history: history}, &fakeDiscovery{}, testBackoff, slog.Default())

	err := installer.Install(context.Background(), fsys)
	if err == nil {
		t.Fatal("expected the install to fail once the budget is exhausted")
	}
	if !strings.Contains(err.Error(), "error resolving resource") {
		t.Errorf("expected the last API error to surface, got %v", err)
	}
}

func TestInstallEmptyFS(t *testing.T) {
	fsys := fstest.MapFS{}

	history := &applyHistory{}
	installer := reconciler.NewManifestInstaller(newFakeCRDClient(history), &recordingDynClient{history: history}, &fakeDiscovery{}, testBackoff, slog.Default())

	if err := installer.Install(context.Background(), fsys); err != nil {
		t.Fatalf("empty fs should not error: %v", err)
	}
}
