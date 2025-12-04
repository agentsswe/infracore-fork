package workload

import (
	"fmt"

	"github.com/infradohq/infracore/internal/config"
	"github.com/infradohq/infracore/internal/domain"
	traefikv1alpha1 "github.com/traefik/traefik/v3/pkg/provider/kubernetes/crd/traefikio/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// ingressTCPComponent creates Traefik IngressRouteTCP resources for TLS passthrough
// routing to the cluster's API server and Konnectivity endpoints.
type ingressTCPComponent struct {
	cfg *config.Config
}

// newIngressTCPComponent creates a new component that generates Traefik IngressRouteTCP
// resources for routing TCP traffic to the workload cluster control plane.
func newIngressTCPComponent(cfg *config.Config) ComponentComposer {
	return &ingressTCPComponent{cfg: cfg}
}

func (c *ingressTCPComponent) Compose(cluster *domain.Cluster, seedCluster *domain.SeedCluster) ([]client.Object, error) {
	namespace := cluster.GetNamespace()
	externalAddress := cluster.GetExternalAddress(c.cfg.Kubernetes.Workload.DomainTemplate, seedCluster)
	serviceName := cluster.GetNodePortServiceName()

	apiIngress := c.buildAPIIngressRouteTCP(namespace, externalAddress, serviceName)

	return []client.Object{apiIngress}, nil
}

// buildAPIIngressRouteTCP creates an IngressRouteTCP for the Kubernetes API server.
// It uses TLS passthrough with SNI-based routing to route traffic to the cluster's API port.
func (c *ingressTCPComponent) buildAPIIngressRouteTCP(namespace, externalAddress, serviceName string) client.Object {
	const apiPortName = "api"

	return &traefikv1alpha1.IngressRouteTCP{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "traefik.io/v1alpha1",
			Kind:       "IngressRouteTCP",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-api",
			Namespace: namespace,
		},
		Spec: traefikv1alpha1.IngressRouteTCPSpec{
			EntryPoints: []string{c.cfg.Kubernetes.Workload.APIEntryPoint},
			Routes: []traefikv1alpha1.RouteTCP{
				{
					Match: fmt.Sprintf("HostSNI(`%s`)", externalAddress),
					Services: []traefikv1alpha1.ServiceTCP{
						{
							Name:      serviceName,
							Port:      intstr.FromString(apiPortName),
							Namespace: namespace,
						},
					},
				},
			},
			TLS: &traefikv1alpha1.TLSTCP{
				Passthrough: true,
			},
		},
	}
}
