package cluster

import (
	"context"

	v1alpha1 "github.com/openshift-eng/kubernetes-integration-testing/api/v1alpha1"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/host/imageref"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/pullsecret"
)

type ControllerConfig struct {
	Provider      string
	Network       string
	LogsDir       string
	VolumesDir    string
	APIServerHost string
	APIServerPort string
}

type Cluster interface {
	Name() string
	KubeConfig() string
	CAData() (certPEM, keyPEM []byte, err error)
	Teardown(ctx context.Context) error
	ControllerConfig() ControllerConfig
}

type ControllerLauncher interface {
	Launch(ctx context.Context, name string, c Cluster, image imageref.Resolved) error
	WaitHealthy(ctx context.Context, name string) error
	// Stopper returns a best-effort force-stop for the cluster's
	// controller container.
	Stopper(name string) func()
}

type ImageLoader interface {
	// LoadImage makes the image available to the cluster and returns
	// the reference cluster workloads must use for it.
	LoadImage(ctx context.Context, image imageref.Resolved) (string, error)
}

type Provider interface {
	Create(ctx context.Context, cluster *v1alpha1.KitCluster, ps *pullsecret.PullSecret) (Cluster, error)
	Destroy(ctx context.Context, name string) error
	Get(name string) (Cluster, bool)
	List() []Cluster
}

type Info struct {
	Name   string
	Labels map[string]string
}

type Manager interface {
	Create(ctx context.Context, kc *v1alpha1.KitCluster, pullSecretPath string) (Cluster, error)
	Destroy(ctx context.Context, name string) error
	Get(name string) (Cluster, bool)
	List(selector LabelSelector) []Info
	Recover(ctx context.Context)
}
