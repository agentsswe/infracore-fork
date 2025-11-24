package workload

import (
	"github.com/infradohq/infracore/internal/domain"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type namespaceComponent struct{}

func newNamespaceComponent() ComponentComposer {
	return &namespaceComponent{}
}

func (n *namespaceComponent) Compose(cluster *domain.Cluster, seedCluster *domain.SeedCluster) ([]client.Object, error) {
	namespace := domain.GetClusterNamespace(cluster.UUID)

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
