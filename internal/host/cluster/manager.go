package cluster

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	v1alpha1 "github.com/openshift-eng/kubernetes-integration-testing/api/v1alpha1"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/bootstrap"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/host/imageref"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/host/store"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/kube"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/pullsecret"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/naming"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"
)

type managedCluster struct {
	Cluster
	stopController func()
	labels         map[string]string
}

type clusterManager struct {
	ctx             context.Context
	store           store.Store
	imageResolver   imageref.Resolver
	providers       map[string]Provider
	defaultProvider string
	launcher        ControllerLauncher
	mu              sync.Mutex
	clusters        map[string]*managedCluster
	clusterLocks    map[string]*sync.Mutex
	log             *slog.Logger
}

func NewClusterManager(ctx context.Context, s store.Store, log *slog.Logger, defaultProvider string, providers map[string]Provider, imageResolver imageref.Resolver, launcher ControllerLauncher) Manager {
	return &clusterManager{
		ctx:             ctx,
		store:           s,
		imageResolver:   imageResolver,
		providers:       providers,
		defaultProvider: defaultProvider,
		launcher:        launcher,
		clusters:        make(map[string]*managedCluster),
		clusterLocks:    make(map[string]*sync.Mutex),
		log:             log,
	}
}

func (cm *clusterManager) Recover(ctx context.Context) {
	for _, p := range cm.providers {
		for _, c := range p.List() {
			name := c.Name()
			if ctx.Err() != nil {
				cm.log.Warn("recover aborted", "cluster", name, "error", ctx.Err())
				return
			}

			meta, err := LoadMetadata(cm.store, name)
			if err != nil {
				cm.log.Warn("could not read cluster metadata", "cluster", name, "error", err)
			}

			// Every cluster is registered with the same force-stop
			// for its controller; recovering the controller is best
			// effort.
			stop := cm.launcher.Stopper(name)
			if err := cm.recoverController(ctx, name, c); err != nil {
				cm.log.Warn("controller not recovered", "cluster", name, "error", err)
			}

			cm.mu.Lock()
			cm.clusters[name] = &managedCluster{Cluster: c, stopController: stop, labels: meta.Labels}
			cm.mu.Unlock()
		}
	}
}

// recoverController relaunches or adopts the controller of a cluster.
// An unavailable controller image is not an error: the cluster keeps
// whatever controller it has.
func (cm *clusterManager) recoverController(ctx context.Context, name string, c Cluster) error {
	// The image is re-resolved from the current configuration: the
	// launcher refuses a stale controller container.
	image, err := cm.imageResolver.Resolve(ctx)
	if err != nil {
		cm.log.Info("controller not re-created: no controller image", "cluster", name, "error", err)
		return nil
	}

	cm.log.Info("recovering cluster", "cluster", name, "image", image)
	if err := cm.launcher.Launch(ctx, name, c, image); err != nil {
		return err
	}
	if err := cm.launcher.WaitHealthy(ctx, name); err != nil {
		cm.log.Warn("controller not healthy after recover", "cluster", name, "error", err)
	}
	cm.log.Info("cluster recovered", "cluster", name)
	return nil
}

func (cm *clusterManager) clusterLock(name string) *sync.Mutex {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	mu, ok := cm.clusterLocks[name]
	if !ok {
		mu = &sync.Mutex{}
		cm.clusterLocks[name] = mu
	}
	return mu
}

func (cm *clusterManager) Create(ctx context.Context, kc *v1alpha1.KitCluster, pullSecretPath string) (Cluster, error) {
	name := kc.Spec.ClusterName
	if err := naming.ValidateClusterName(name); err != nil {
		return nil, err
	}

	mu := cm.clusterLock(name)
	mu.Lock()
	defer mu.Unlock()

	if _, ok := cm.Get(name); ok {
		return nil, fmt.Errorf("cluster %q already exists", name)
	}

	if err := SaveMetadata(cm.store, name, Metadata{Name: name, Labels: kc.Labels}); err != nil {
		return nil, err
	}

	p, err := cm.provider(kc.Spec.Provider)
	if err != nil {
		return nil, err
	}

	var ps pullsecret.PullSecret
	if pullSecretPath != "" {
		if err := ps.SetFromFile(pullSecretPath); err != nil {
			return nil, err
		}
	}

	controllerImage, err := cm.imageResolver.Resolve(ctx)
	if err != nil {
		return nil, fmt.Errorf("resolving controller image: %w", err)
	}

	c, err := p.Create(ctx, kc, &ps)
	if err != nil {
		return nil, err
	}

	clusterImage := controllerImage.String()
	if loader, ok := c.(ImageLoader); ok {
		var err error
		if clusterImage, err = loader.LoadImage(ctx, controllerImage); err != nil {
			destroyErr := p.Destroy(ctx, name)
			return nil, errors.Join(fmt.Errorf("loading controller image: %w", err), destroyErr)
		}
	}

	clusterKC, err := kube.New(c.KubeConfig(), "")
	if err != nil {
		destroyErr := p.Destroy(ctx, name)
		return nil, errors.Join(fmt.Errorf("loading cluster kubeconfig: %w", err), destroyErr)
	}

	var caCertPEM, caKeyPEM []byte
	if certPEM, keyPEM, err := c.CAData(); err != nil {
		cm.log.Warn("could not extract CA data from provider, controller will generate self-signed", "error", err)
	} else {
		caCertPEM, caKeyPEM = certPEM, keyPEM
	}

	ccfg := c.ControllerConfig()
	if err := bootstrap.Store(ctx, clusterKC, bootstrap.ClusterConfig{
		ControllerImageRef: clusterImage,
		Network:            ccfg.Network,
		LogsDir:            ccfg.LogsDir,
		VolumesDir:         ccfg.VolumesDir,
		APIServerHost:      ccfg.APIServerHost,
		APIServerPort:      ccfg.APIServerPort,
	}, kc, ps.Data(), caCertPEM, caKeyPEM); err != nil {
		destroyErr := p.Destroy(ctx, name)
		return nil, errors.Join(fmt.Errorf("storing bootstrap config: %w", err), destroyErr)
	}

	stop := cm.launcher.Stopper(name)
	if err := cm.launcher.Launch(cm.ctx, name, c, controllerImage); err != nil {
		// A refused stale controller container would block any
		// recreate of this cluster name.
		stop()
		destroyErr := p.Destroy(ctx, name)
		return nil, errors.Join(fmt.Errorf("launching controller: %w", err), destroyErr)
	}

	if err := cm.launcher.WaitHealthy(ctx, name); err != nil {
		stop()
		destroyErr := p.Destroy(ctx, name)
		return nil, errors.Join(fmt.Errorf("waiting for controller readiness: %w", err), destroyErr)
	}

	mc := &managedCluster{Cluster: c, stopController: stop, labels: kc.Labels}
	cm.mu.Lock()
	cm.clusters[name] = mc
	cm.mu.Unlock()
	return mc, nil
}

func (cm *clusterManager) Destroy(ctx context.Context, name string) error {
	if err := naming.ValidateClusterName(name); err != nil {
		return err
	}

	mu := cm.clusterLock(name)
	mu.Lock()
	defer mu.Unlock()

	cm.mu.Lock()
	mc, ok := cm.clusters[name]
	if ok {
		delete(cm.clusters, name)
	}
	cm.mu.Unlock()

	if ok {
		if err := cm.deleteKitCluster(ctx, mc.Cluster, name); err != nil {
			cm.log.Warn("failed to delete KitCluster CR, proceeding with teardown", "cluster", name, "error", err)
		}
		mc.stopController()
	}

	for _, p := range cm.providers {
		if _, ok := p.Get(name); ok {
			return p.Destroy(ctx, name)
		}
	}
	return fmt.Errorf("cluster %q not found", name)
}

func (cm *clusterManager) deleteKitCluster(ctx context.Context, c Cluster, name string) error {
	clusterKC, err := kube.New(c.KubeConfig(), "")
	if err != nil {
		return fmt.Errorf("building kubeconfig: %w", err)
	}

	cfg, err := clusterKC.RestConfig()
	if err != nil {
		return fmt.Errorf("building rest config: %w", err)
	}

	dynClient, err := dynamic.NewForConfig(cfg)
	if err != nil {
		return err
	}

	if err := dynClient.Resource(kitClusterGVR).Delete(ctx, v1alpha1.KitClusterName, metav1.DeleteOptions{}); err != nil {
		return fmt.Errorf("deleting KitCluster CR: %w", err)
	}

	cm.log.Info("waiting for KitCluster deletion (finalizer teardown)", "cluster", name)
	return wait.PollUntilContextTimeout(ctx, 200*time.Millisecond, 30*time.Second, true, func(ctx context.Context) (bool, error) {
		_, err := dynClient.Resource(kitClusterGVR).Get(ctx, v1alpha1.KitClusterName, metav1.GetOptions{})
		if err != nil {
			return true, nil
		}
		return false, nil
	})
}

func (cm *clusterManager) Get(name string) (Cluster, bool) {
	for _, p := range cm.providers {
		if c, ok := p.Get(name); ok {
			return c, true
		}
	}
	return nil, false
}

func (cm *clusterManager) List(selector LabelSelector) []Info {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	out := make([]Info, 0, len(cm.clusters))
	for _, name := range slices.Sorted(maps.Keys(cm.clusters)) {
		if selector.Matches(cm.clusters[name].labels) {
			out = append(out, Info{Name: name, Labels: cm.clusters[name].labels})
		}
	}
	return out
}

var kitClusterGVR = schema.GroupVersionResource{
	Group:    v1alpha1.GroupVersion.Group,
	Version:  v1alpha1.GroupVersion.Version,
	Resource: "kitclusters",
}

func (cm *clusterManager) provider(name string) (Provider, error) {
	if name == "" {
		name = cm.defaultProvider
	}
	p, ok := cm.providers[name]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", name)
	}
	return p, nil
}
