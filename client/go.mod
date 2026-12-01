module github.com/openshift-eng/kubernetes-integration-testing/client

go 1.26.0

require (
	github.com/openshift-eng/kubernetes-integration-testing/api v0.0.0-00010101000000-000000000000
	github.com/stretchr/testify v1.12.1
	go.yaml.in/yaml/v3 v3.0.5
	golang.org/x/sys v0.48.0
	google.golang.org/grpc v1.83.2
)

require (
	golang.org/x/net v0.58.0 // indirect
	golang.org/x/text v0.41.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20260526163538-3dc84a4a5aaa // indirect
	google.golang.org/protobuf v1.36.12 // indirect
)

// The api module lives in the same repository and is versioned by the
// same tags as this module.
replace github.com/openshift-eng/kubernetes-integration-testing/api => ../api
