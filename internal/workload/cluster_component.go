package workload

import (
	"fmt"
	"strings"

	"github.com/infradohq/infracore/internal/config"
	"github.com/infradohq/infracore/internal/domain"
	cpv1 "github.com/k0sproject/k0smotron/api/controlplane/v1beta1"
	infrav1 "github.com/k0sproject/k0smotron/api/infrastructure/v1beta1"
	kmapi "github.com/k0sproject/k0smotron/api/k0smotron.io/v1beta1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	clusterv1 "sigs.k8s.io/cluster-api/api/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type clusterComponent struct {
	cfg *config.Config
}

func newClusterComponent(cfg *config.Config) ComponentComposer {
	return &clusterComponent{cfg: cfg}
}

func (c *clusterComponent) Compose(cluster *domain.Cluster, seedCluster *domain.SeedCluster) ([]client.Object, error) {
	namespace := strings.ToLower(cluster.UUID.String())
	clusterUUIDLowerCase := namespace
	podCIDR := cluster.PodCIDR
	serviceCIDR := cluster.ServiceCIDR
	replicas := cluster.Plan.Replicas
	version := cluster.ClusterVersion.Name

	externalAddress := fmt.Sprintf("%s.%s", clusterUUIDLowerCase, fmt.Sprintf(c.cfg.Kubernetes.Workload.DomainTemplate, seedCluster.Slug, seedCluster.Region.Slug))

	remote := c.buildRemoteCluster(cluster.Name, namespace)
	controlPlane := c.buildControlPlane(cluster.Name, namespace, replicas, version, externalAddress, cluster.APIPort, cluster.KonnectivityPort)
	clusterObj := c.buildCluster(cluster.Name, namespace, podCIDR, serviceCIDR)

	return []client.Object{remote, controlPlane, clusterObj}, nil
}

func (c *clusterComponent) buildCluster(name, namespace, podCIDR, serviceCIDR string) client.Object {
	return &clusterv1.Cluster{
		TypeMeta: metav1.TypeMeta{
			APIVersion: clusterv1.GroupVersion.String(),
			Kind:       "Cluster",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: clusterv1.ClusterSpec{
			ClusterNetwork: &clusterv1.ClusterNetwork{
				Pods: &clusterv1.NetworkRanges{
					CIDRBlocks: []string{podCIDR},
				},
				Services: &clusterv1.NetworkRanges{
					CIDRBlocks: []string{serviceCIDR},
				},
				ServiceDomain: "cluster.local",
			},
			ControlPlaneRef: &corev1.ObjectReference{
				APIVersion: "controlplane.cluster.x-k8s.io/v1beta1",
				Kind:       "K0smotronControlPlane",
				Name:       name,
				Namespace:  namespace,
			},
			InfrastructureRef: &corev1.ObjectReference{
				APIVersion: "infrastructure.cluster.x-k8s.io/v1beta1",
				Kind:       "RemoteCluster",
				Name:       name,
				Namespace:  namespace,
			},
		},
	}
}

func (c *clusterComponent) buildControlPlane(name, namespace string, replicas int32, version, externalAddress string, apiPort, konnectivityPort int) client.Object {
	k0sConfig := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "k0s.k0sproject.io/v1beta1",
			"kind":       "ClusterConfig",
			"spec": map[string]any{
				"network": map[string]any{
					"provider": "calico",
					"calico": map[string]any{
						"ipAutodetectionMethod": "interface=tailscale0",
					},
				},
				"telemetry": map[string]any{
					"enabled": false,
				},
			},
		},
	}

	return &cpv1.K0smotronControlPlane{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "controlplane.cluster.x-k8s.io/v1beta1",
			Kind:       "K0smotronControlPlane",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: kmapi.ClusterSpec{
			Replicas: replicas,
			Version:  version,
			Persistence: kmapi.PersistenceSpec{
				Type: "emptyDir",
			},
			Service: kmapi.ServiceSpec{
				Type:                  corev1.ServiceTypeNodePort,
				APIPort:               apiPort,
				KonnectivityPort:      konnectivityPort,
				ExternalTrafficPolicy: corev1.ServiceExternalTrafficPolicyLocal,
			},
			ExternalAddress: externalAddress,
			K0sConfig:       k0sConfig,
		},
	}
}

func (c *clusterComponent) buildRemoteCluster(name, namespace string) client.Object {
	return &infrav1.RemoteCluster{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "infrastructure.cluster.x-k8s.io/v1beta1",
			Kind:       "RemoteCluster",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: infrav1.RemoteClusterSpec{},
	}
}
