package workload

import (
	"strings"

	"github.com/infradohq/infracore/internal/domain"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type namespaceComponent struct{}

func newNamespaceComponent() ComponentComposer {
	return &namespaceComponent{}
}

func (c *namespaceComponent) Compose(cluster *domain.Cluster, _ *domain.SeedCluster) ([]client.Object, error) {
	namespace := strings.ToLower(cluster.UUID.String())

	ns := &corev1.Namespace{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "v1",
			Kind:       "Namespace",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: namespace,
		},
	}

	return []client.Object{ns}, nil
}
