package daemon

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1alpha1 "github.com/openshift-eng/kubernetes-integration-testing/api/v1alpha1"
	pb "github.com/openshift-eng/kubernetes-integration-testing/daemon/grpc"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/host/cluster"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/kube"
	"github.com/openshift-eng/kubernetes-integration-testing/internal/naming"
)

type server struct {
	pb.UnimplementedDaemonServer
	clusterManager cluster.Manager
	log            *slog.Logger
	shutdown       func()
}

// kitClusterFromSpec materializes the KitCluster resource from what the
// client asked for, validating the request on the way: the daemon is
// the only authority on what it accepts.
func kitClusterFromSpec(spec *pb.ClusterSpec) (v1alpha1.KitCluster, error) {
	if spec == nil {
		return v1alpha1.KitCluster{}, fmt.Errorf("cluster spec is required")
	}

	if err := naming.ValidateClusterName(spec.GetName()); err != nil {
		return v1alpha1.KitCluster{}, err
	}

	// The CRD only accepts the canonical v-prefixed form, so "1.36" is
	// normalized rather than rejected.
	kubeVersion := spec.GetKubeVersion()
	if kubeVersion != "" {
		v, err := kube.ParseVersion(kubeVersion)
		if err != nil {
			return v1alpha1.KitCluster{}, fmt.Errorf("invalid kube version %q: expected vMAJOR.MINOR[.PATCH], e.g. v1.36 or v1.36.4", kubeVersion)
		}
		kubeVersion = v.String()
	}

	if err := naming.ValidateLabels(spec.GetLabels()); err != nil {
		return v1alpha1.KitCluster{}, err
	}

	return v1alpha1.KitCluster{
		TypeMeta: metav1.TypeMeta{
			APIVersion: v1alpha1.GroupVersion.String(),
			Kind:       "KitCluster",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:   v1alpha1.KitClusterName,
			Labels: maps.Clone(spec.GetLabels()),
		},
		Spec: v1alpha1.KitClusterSpec{
			ClusterName: spec.GetName(),
			Provider:    spec.GetProvider(),
			Image:       spec.GetImage(),
			KubeVersion: kubeVersion,
			FeatureSet:  spec.GetFeatureSet(),
			Workers:     int(spec.GetWorkers()),
		},
	}, nil
}

func (s *server) CreateCluster(ctx context.Context, req *pb.CreateClusterRequest) (*pb.CreateClusterResponse, error) {
	kc, err := kitClusterFromSpec(req.GetCluster())
	if err != nil {
		return nil, err
	}

	// Resources are parsed and validated before the cluster is created,
	// so that invalid input fails without leaving a cluster behind.
	objs, err := prepareResources(req.GetResources())
	if err != nil {
		return nil, err
	}

	// TODO: validate full KitCluster spec (provider, featureSet, workers, image, defaultCA)
	// against the CRD OpenAPI schema once the daemon accepts KIT CRs at startup.

	s.log.Info("creating cluster", "name", kc.Spec.ClusterName, "provider", kc.Spec.Provider, "resources", len(objs))

	c, err := s.clusterManager.Create(ctx, &kc, req.GetPullSecret())
	if err != nil {
		s.log.Error("cluster creation failed", "name", kc.Spec.ClusterName, "error", err)
		return nil, err
	}

	if len(objs) > 0 {
		timeout := defaultResourceTimeout
		if t := req.GetTimeoutSeconds(); t > 0 {
			timeout = time.Duration(t) * time.Second
		}
		if err := applyResources(ctx, s.log, c.KubeConfig(), objs, req.GetWaitResources(), timeout); err != nil {
			// The cluster is left running for debugging on purpose: the
			// failure may be in the applied resources, and inspecting a
			// live cluster beats reading a log.
			return nil, fmt.Errorf("%w (cluster %q was left running for debugging; destroy it with `kit cluster destroy %s`)", err, kc.Spec.ClusterName, kc.Spec.ClusterName)
		}
	}

	return &pb.CreateClusterResponse{Kubeconfig: c.KubeConfig()}, nil
}

func (s *server) DestroyCluster(ctx context.Context, req *pb.DestroyClusterRequest) (*pb.DestroyClusterResponse, error) {
	name := req.GetName()
	if err := naming.ValidateClusterName(name); err != nil {
		return nil, err
	}
	s.log.Info("destroying cluster", "name", name)

	if err := s.clusterManager.Destroy(ctx, name); err != nil {
		s.log.Error("cluster destruction failed", "name", name, "error", err)
		return nil, err
	}

	return &pb.DestroyClusterResponse{}, nil
}

func (s *server) ListClusters(_ context.Context, req *pb.ListClustersRequest) (*pb.ListClustersResponse, error) {
	selector, err := cluster.ParseLabelSelector(req.GetSelector())
	if err != nil {
		return nil, err
	}
	resp := &pb.ListClustersResponse{}
	for _, info := range s.clusterManager.List(selector) {
		resp.Clusters = append(resp.Clusters, &pb.ClusterInfo{Name: info.Name, Labels: info.Labels})
	}
	return resp, nil
}

func (s *server) GetClusterKubeConfig(_ context.Context, req *pb.GetClusterKubeConfigRequest) (*pb.GetClusterKubeConfigResponse, error) {
	c, ok := s.clusterManager.Get(req.GetName())
	if !ok {
		return nil, fmt.Errorf("cluster %q not found", req.GetName())
	}

	resp := &pb.GetClusterKubeConfigResponse{Path: c.KubeConfig()}
	if req.GetContent() {
		data, err := os.ReadFile(c.KubeConfig())
		if err != nil {
			return nil, fmt.Errorf("reading kubeconfig: %w", err)
		}
		resp.Content = string(data)
	}
	return resp, nil
}

// Shutdown asks the daemon to terminate gracefully. Asking the daemon to
// stop itself over its own protocol is the identity check: only the real
// daemon answers it. The response is delivered before the server stops
// because GracefulStop waits for in-flight RPCs.
func (s *server) Shutdown(ctx context.Context, _ *pb.ShutdownRequest) (*pb.ShutdownResponse, error) {
	s.log.Info("shutdown requested by client")
	s.shutdown()
	return &pb.ShutdownResponse{}, nil
}
