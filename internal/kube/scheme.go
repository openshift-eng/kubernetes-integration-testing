package kube

import (
	v1alpha1 "github.com/openshift-eng/kubernetes-integration-testing/internal/api/v1alpha1"

	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/serializer"
)

var Scheme = runtime.NewScheme()

var Decoder runtime.Decoder

func init() {
	_ = admissionregistrationv1.AddToScheme(Scheme)
	_ = corev1.AddToScheme(Scheme)
	_ = rbacv1.AddToScheme(Scheme)
	_ = apiextensionsv1.AddToScheme(Scheme)
	_ = v1alpha1.AddToScheme(Scheme)
	Decoder = serializer.NewCodecFactory(Scheme).UniversalDeserializer()
}
