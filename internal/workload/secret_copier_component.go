package workload

import (
	"context"
	"os"
	"strings"

	"github.com/infradohq/infracore/internal/domain"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// secretCopierComponent fetches secrets by name from the runtime namespace
// and produces copies for the workload namespace.
type secretCopierComponent struct {
	runtimeClient kubernetes.Interface
	secretNames   []string
}

// newSecretCopierComponent creates a component that will copy the named secrets
// from the runtime namespace into the target workload namespace.
func newSecretCopierComponent(runtimeClient kubernetes.Interface, secretNames []string) ComponentComposer {
	return &secretCopierComponent{
		runtimeClient: runtimeClient,
		secretNames:   secretNames,
	}
}

func (c *secretCopierComponent) Compose(cluster *domain.Cluster, _ *domain.SeedCluster) ([]client.Object, error) {
	if len(c.secretNames) == 0 {
		return nil, nil
	}

	targetNamespace := domain.GetClusterNamespace(cluster.UUID)
	runtimeNamespace := getCurrentNamespace()

	copies := make([]client.Object, 0, len(c.secretNames))

	for _, secretName := range c.secretNames {
		secret, err := c.runtimeClient.CoreV1().Secrets(runtimeNamespace).Get(context.Background(), secretName, metav1.GetOptions{})
		if err != nil {
			// Skip missing secrets rather than failing the entire compose
			continue
		}

		secretCopy := &corev1.Secret{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "v1",
				Kind:       "Secret",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      secret.Name,
				Namespace: targetNamespace,
			},
			Type: secret.Type,
			Data: secret.Data,
		}
		copies = append(copies, secretCopy)
	}

	return copies, nil
}

// getCurrentNamespace returns the namespace the current pod is running in.
// It reads from the service account namespace file mounted by Kubernetes.
// Falls back to "default" if the file cannot be read.
func getCurrentNamespace() string {
	const namespaceFile = "/var/run/secrets/kubernetes.io/serviceaccount/namespace"

	data, err := os.ReadFile(namespaceFile)
	if err != nil {
		return "default"
	}

	namespace := strings.TrimSpace(string(data))
	if namespace == "" {
		return "default"
	}

	return namespace
}
