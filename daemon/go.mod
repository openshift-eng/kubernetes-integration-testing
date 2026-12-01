// The kit daemon's public surface: the gRPC API it serves, the state
// layout that locates a running instance, and the client that drives it.
module github.com/openshift-eng/kubernetes-integration-testing/daemon

go 1.26.0

require (
	github.com/stretchr/testify v1.12.1
	go.yaml.in/yaml/v3 v3.0.5
	golang.org/x/sys v0.48.0
	google.golang.org/grpc v1.83.2
	google.golang.org/protobuf v1.36.12
)

require (
	golang.org/x/net v0.58.0 // indirect
	golang.org/x/text v0.41.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260526163538-3dc84a4a5aaa // indirect
)

// Not dependencies: api would pull in the Kubernetes API machinery and
// the root module the daemon itself. Fail loudly on an accidental
// import instead of shipping it to consumers.
replace (
	github.com/openshift-eng/kubernetes-integration-testing => ./FORBIDDEN_DEPENDENCY
	github.com/openshift-eng/kubernetes-integration-testing/api => ./FORBIDDEN_DEPENDENCY
)
