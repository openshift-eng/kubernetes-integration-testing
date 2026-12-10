package client

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "github.com/openshift-eng/kubernetes-integration-testing/daemon/grpc"
)

// fakeDaemon is a pb.DaemonClient that records calls and returns canned
// responses.
type fakeDaemon struct {
	pb.DaemonClient

	createCalls int
	createReq   *pb.CreateClusterRequest
	createResp  *pb.CreateClusterResponse
	createErr   error

	destroyCalls int
	destroyReq   *pb.DestroyClusterRequest

	listResp *pb.ListClustersResponse
	listErr  error

	kubeconfigReq  *pb.GetClusterKubeConfigRequest
	kubeconfigResp *pb.GetClusterKubeConfigResponse
	kubeconfigErr  error
}

func (f *fakeDaemon) CreateCluster(_ context.Context, req *pb.CreateClusterRequest, _ ...grpc.CallOption) (*pb.CreateClusterResponse, error) {
	f.createCalls++
	f.createReq = req
	return f.createResp, f.createErr
}

func (f *fakeDaemon) DestroyCluster(_ context.Context, req *pb.DestroyClusterRequest, _ ...grpc.CallOption) (*pb.DestroyClusterResponse, error) {
	f.destroyCalls++
	f.destroyReq = req
	return &pb.DestroyClusterResponse{}, nil
}

func (f *fakeDaemon) ListClusters(_ context.Context, _ *pb.ListClustersRequest, _ ...grpc.CallOption) (*pb.ListClustersResponse, error) {
	return f.listResp, f.listErr
}

func (f *fakeDaemon) GetClusterKubeConfig(_ context.Context, req *pb.GetClusterKubeConfigRequest, _ ...grpc.CallOption) (*pb.GetClusterKubeConfigResponse, error) {
	f.kubeconfigReq = req
	return f.kubeconfigResp, f.kubeconfigErr
}

func newTestClient(fake *fakeDaemon) *Client {
	return &Client{pb: fake}
}

func TestCreateBuildsClusterSpec(t *testing.T) {
	fake := &fakeDaemon{
		createResp: &pb.CreateClusterResponse{Kubeconfig: "/tmp/kubeconfig"},
	}
	c := newTestClient(fake)

	cl, err := c.Create(context.Background(),
		WithName("my-cluster"),
		WithProvider("kind"),
		WithImage("registry.example/ocp/release:5.1"),
		WithKubeVersion("v1.36.1"),
		WithFeatureSet("TechPreviewNoUpgrade"),
		WithWorkers(3),
		WithPullSecret("/secrets/pull-secret"),
	)
	require.NoError(t, err)

	assert.Equal(t, 1, fake.createCalls)
	assert.Equal(t, "/secrets/pull-secret", fake.createReq.GetPullSecret())

	spec := fake.createReq.GetCluster()
	require.NotNil(t, spec)
	assert.Equal(t, "my-cluster", spec.GetName())
	assert.Equal(t, "kind", spec.GetProvider())
	assert.Equal(t, "registry.example/ocp/release:5.1", spec.GetImage())
	assert.Equal(t, "v1.36.1", spec.GetKubeVersion())
	assert.Equal(t, "TechPreviewNoUpgrade", spec.GetFeatureSet())
	assert.Equal(t, int32(3), spec.GetWorkers())

	assert.Equal(t, &Cluster{Name: "my-cluster", Kubeconfig: "/tmp/kubeconfig"}, cl)
}

func TestCreateDefaults(t *testing.T) {
	fake := &fakeDaemon{
		createResp: &pb.CreateClusterResponse{Kubeconfig: "/tmp/kubeconfig"},
	}
	c := newTestClient(fake)

	_, err := c.Create(context.Background(), WithName("minimal"))
	require.NoError(t, err)

	spec := fake.createReq.GetCluster()
	require.NotNil(t, spec)
	assert.Equal(t, "kwok", spec.GetProvider())
	assert.Equal(t, int32(1), spec.GetWorkers())
	assert.Empty(t, spec.GetImage())
	assert.Empty(t, spec.GetKubeVersion())
	assert.Empty(t, spec.GetFeatureSet())
}

// The daemon is the authority on names and versions, so the client
// forwards them untouched instead of second-guessing it. Rejection is
// covered daemon-side, in TestKitClusterFromSpec.
func TestCreateForwardsNameAndVersionVerbatim(t *testing.T) {
	for _, tc := range []struct{ name, kubeVersion string }{
		{"kv", "1.36"},
		{"kit-reserved", "nonsense"},
		{"", ""},
	} {
		fake := &fakeDaemon{
			createResp: &pb.CreateClusterResponse{Kubeconfig: "/tmp/kubeconfig"},
		}
		c := newTestClient(fake)

		_, err := c.Create(context.Background(), WithName(tc.name), WithKubeVersion(tc.kubeVersion))
		require.NoError(t, err)

		assert.Equal(t, 1, fake.createCalls)
		assert.Equal(t, tc.name, fake.createReq.GetCluster().GetName())
		assert.Equal(t, tc.kubeVersion, fake.createReq.GetCluster().GetKubeVersion())
	}
}

// A rejection by the daemon must reach the caller unchanged.
func TestCreateSurfacesDaemonValidationError(t *testing.T) {
	fake := &fakeDaemon{
		createErr: status.Error(codes.InvalidArgument, `invalid cluster name "kit-reserved": must not start with "kit-"`),
	}
	c := newTestClient(fake)

	_, err := c.Create(context.Background(), WithName("kit-reserved"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `must not start with "kit-"`)
}

func TestCreatePreservesRPCError(t *testing.T) {
	fake := &fakeDaemon{
		createErr: status.Error(codes.Unavailable, "connection refused"),
	}
	c := newTestClient(fake)

	_, err := c.Create(context.Background(), WithName("my-cluster"))
	require.Error(t, err)

	// The gRPC cause must stay extractable for programmatic handling.
	s, ok := status.FromError(err)
	require.True(t, ok, "gRPC status must be extractable from the returned error")
	assert.Equal(t, codes.Unavailable, s.Code())
}

func TestCreateWithResources(t *testing.T) {
	fake := &fakeDaemon{
		createResp: &pb.CreateClusterResponse{Kubeconfig: "/tmp/kubeconfig"},
	}
	c := newTestClient(fake)

	cl, err := c.Create(context.Background(),
		WithName("my-cluster"),
		WithPullSecret("/secrets/pull-secret"),
		WithResources(
			FromString("apiVersion: kit.openshift.io/v1alpha1\nkind: ResourceCollection\nmetadata:\n  name: coll\nspec: {}\n"),
			FromString("apiVersion: kit.openshift.io/v1alpha1\nkind: DeploymentPlan\nmetadata:\n  name: plan\nspec:\n  steps:\n  - name: s\n    collection:\n      source: coll\n"),
		),
		WithTimeout(5*time.Minute),
	)
	require.NoError(t, err)

	// The resources travel in order, as single JSON documents.
	require.Len(t, fake.createReq.GetResources(), 2)
	assert.JSONEq(t, `{"apiVersion":"kit.openshift.io/v1alpha1","kind":"ResourceCollection","metadata":{"name":"coll"},"spec":{}}`, string(fake.createReq.GetResources()[0]))
	assert.JSONEq(t, `{"apiVersion":"kit.openshift.io/v1alpha1","kind":"DeploymentPlan","metadata":{"name":"plan"},"spec":{"steps":[{"name":"s","collection":{"source":"coll"}}]}}`, string(fake.createReq.GetResources()[1]))

	assert.True(t, fake.createReq.GetWaitResources())
	assert.EqualValues(t, 300, fake.createReq.GetTimeoutSeconds())

	// The client reports how many resources it sent.
	assert.Equal(t, 2, cl.AppliedResources)
}

func TestCreateWaitDefaults(t *testing.T) {
	fake := &fakeDaemon{
		createResp: &pb.CreateClusterResponse{Kubeconfig: "/tmp/kubeconfig"},
	}
	c := newTestClient(fake)

	_, err := c.Create(context.Background(), WithName("my-cluster"))
	require.NoError(t, err)
	assert.True(t, fake.createReq.GetWaitResources())
	assert.EqualValues(t, 600, fake.createReq.GetTimeoutSeconds())

	_, err = c.Create(context.Background(), WithName("my-cluster"), WithWait(false))
	require.NoError(t, err)
	assert.False(t, fake.createReq.GetWaitResources())
}

func TestCreateRejectsKitClusterResource(t *testing.T) {
	fake := &fakeDaemon{}
	c := newTestClient(fake)

	_, err := c.Create(context.Background(),
		WithName("my-cluster"),
		WithResources(FromString("apiVersion: kit.openshift.io/v1alpha1\nkind: KitCluster\nmetadata:\n  name: cluster\nspec:\n  clusterName: other\n  provider: kwok\n")),
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "configured through the create options")
	assert.Zero(t, fake.createCalls)
}

func TestCreateRejectsInvalidResource(t *testing.T) {
	fake := &fakeDaemon{}
	c := newTestClient(fake)

	_, err := c.Create(context.Background(),
		WithName("my-cluster"),
		WithResources(FromString("kind: DeploymentPlan\nmetadata:\n  name: a\n")),
	)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing apiVersion")
	assert.Zero(t, fake.createCalls)
}

func TestDestroy(t *testing.T) {
	fake := &fakeDaemon{}
	c := newTestClient(fake)

	require.NoError(t, c.Destroy(context.Background(), "my-cluster"))
	assert.Equal(t, 1, fake.destroyCalls)
	assert.Equal(t, "my-cluster", fake.destroyReq.GetName())

	// Names are forwarded as given: the daemon validates them.
	require.NoError(t, c.Destroy(context.Background(), "kit-reserved"))
	assert.Equal(t, 2, fake.destroyCalls)
	assert.Equal(t, "kit-reserved", fake.destroyReq.GetName())
}

func TestList(t *testing.T) {
	fake := &fakeDaemon{
		listResp: &pb.ListClustersResponse{
			Clusters: []*pb.ClusterInfo{
				{Name: "a", Labels: map[string]string{"env": "ci"}},
				{Name: "b"},
			},
		},
	}
	c := newTestClient(fake)

	clusters, err := c.List(context.Background(), "")
	require.NoError(t, err)
	assert.Equal(t, []ClusterInfo{
		{Name: "a", Labels: map[string]string{"env": "ci"}},
		{Name: "b", Labels: nil},
	}, clusters)

	fake.listErr = status.Error(codes.NotFound, "boom")
	_, err = c.List(context.Background(), "")
	require.Error(t, err)
	s, ok := status.FromError(err)
	require.True(t, ok, "gRPC status must be extractable from the returned error")
	assert.Equal(t, codes.NotFound, s.Code())
}

func TestKubeconfig(t *testing.T) {
	fake := &fakeDaemon{
		kubeconfigResp: &pb.GetClusterKubeConfigResponse{Path: "/tmp/kubeconfig", Content: "content"},
	}
	c := newTestClient(fake)

	path, err := c.KubeconfigPath(context.Background(), "my-cluster")
	require.NoError(t, err)
	assert.Equal(t, "/tmp/kubeconfig", path)
	assert.False(t, fake.kubeconfigReq.GetContent())

	content, err := c.KubeconfigContent(context.Background(), "my-cluster")
	require.NoError(t, err)
	assert.Equal(t, "content", content)
	assert.True(t, fake.kubeconfigReq.GetContent())
}
