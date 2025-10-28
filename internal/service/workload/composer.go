package workload

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/infradohq/infracore/internal/domain"
	cpv1 "github.com/k0sproject/k0smotron/api/controlplane/v1beta1"
	infrav1 "github.com/k0sproject/k0smotron/api/infrastructure/v1beta1"
	kmapi "github.com/k0sproject/k0smotron/api/k0smotron.io/v1beta1"
	traefikv1alpha1 "github.com/traefik/traefik/v3/pkg/provider/kubernetes/crd/traefikio/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	clusterv1 "sigs.k8s.io/cluster-api/api/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Config controls how workload resources are rendered.
type Config struct {
	// DomainSuffix is appended to the cluster name to form the public control plane hostname.
	DomainSuffix string
	// ServiceCIDR is the default services CIDR when the domain model lacks a value.
	ServiceCIDR string
	// APIIngressPort is the TCP port exposed via Traefik for the Kubernetes API.
	APIIngressPort int
	// KonnectivityIngressPort is the TCP port exposed via Traefik for Konnectivity.
	KonnectivityIngressPort int
}

// Composer renders workload control plane objects for a cluster.
type Composer struct {
	config Config
}

var (
	errClusterNil              = errors.New("cluster cannot be nil")
	errClusterVersionMissing   = errors.New("cluster version must be loaded before composing workload resources")
	errClusterPlanMissing      = errors.New("cluster plan must be loaded before composing workload resources")
	errClusterPortsUnallocated = errors.New("cluster ports must be allocated before composing workload resources")
	errClusterReplicaOverflow  = errors.New("cluster replicas exceed supported range")
)

// NewComposer returns a Composer with the provided configuration.
func NewComposer(cfg Config) *Composer {
	return &Composer{config: cfg}
}

// Compose generates the list of client objects that should be applied for the workload cluster.
func (c *Composer) Compose(ctx context.Context, cluster *domain.Cluster) ([]client.Object, error) {
	_ = ctx

	if cluster == nil {
		return nil, errClusterNil
	}

	if cluster.ClusterVersion == nil {
		return nil, errClusterVersionMissing
	}

	if cluster.Plan == nil {
		return nil, errClusterPlanMissing
	}

	if cluster.APIPort <= 0 || cluster.KonnectivityPort <= 0 {
		return nil, errClusterPortsUnallocated
	}

	namespace := cluster.Name
	podCIDR := cluster.NodeCIDR
	replicas := cluster.Plan.Replicas

	version := cluster.ClusterVersion.Name
	externalAddress := fmt.Sprintf("%s.%s", cluster.UUID.String(), c.config.DomainSuffix)
	serviceName := "kmc-" + cluster.UUID.String()
	apiIngressName := cluster.Name + "-api"
	konnectivityIngressName := cluster.Name + "-konnectivity"

	if replicas > math.MaxInt32 {
		return nil, fmt.Errorf("%w: %d", errClusterReplicaOverflow, replicas)
	}

	replicaCount := int32(replicas)

	clusterObj := c.buildClusterObject(cluster.Name, namespace, podCIDR)
	controlPlane := c.buildControlPlaneObject(cluster.Name, namespace, replicaCount, version, externalAddress, cluster.APIPort, cluster.KonnectivityPort)
	remoteCluster := c.buildRemoteClusterObject(cluster.Name, namespace)
	apiIngress := c.buildIngressRoute(namespace, apiIngressName, externalAddress, serviceName, "k8s-api", c.config.APIIngressPort)
	konnectivityIngress := c.buildIngressRoute(namespace, konnectivityIngressName, externalAddress, serviceName, "k8s-konnectivity", c.config.KonnectivityIngressPort)

	return []client.Object{remoteCluster, controlPlane, clusterObj, apiIngress, konnectivityIngress}, nil
}

func (c *Composer) buildClusterObject(name, namespace, podCIDR string) *clusterv1.Cluster {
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
					CIDRBlocks: []string{c.config.ServiceCIDR},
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

func (c *Composer) buildControlPlaneObject(name, namespace string, replicas int32, version, externalAddress string, apiPort, konnectivityPort int) client.Object {
	// Build k0s config as unstructured since it's a k0s-specific config
	k0sConfig := &unstructured.Unstructured{
		Object: map[string]interface{}{
			"apiVersion": "k0s.k0sproject.io/v1beta1",
			"kind":       "ClusterConfig",
			"spec": map[string]interface{}{
				"network": map[string]interface{}{
					"provider": "calico",
					"calico": map[string]interface{}{
						"ipAutodetectionMethod": "interface=netmaker",
					},
				},
				"telemetry": map[string]interface{}{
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
				Type:             corev1.ServiceTypeNodePort,
				APIPort:          apiPort,
				KonnectivityPort: konnectivityPort,
			},
			ExternalAddress: externalAddress,
			K0sConfig:       k0sConfig,
		},
	}
}

func (c *Composer) buildRemoteClusterObject(name, namespace string) client.Object {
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

func (c *Composer) buildIngressRoute(namespace, name, host, serviceName, entryPoint string, port int) client.Object {
	return &traefikv1alpha1.IngressRouteTCP{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "traefik.io/v1alpha1",
			Kind:       "IngressRouteTCP",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: traefikv1alpha1.IngressRouteTCPSpec{
			EntryPoints: []string{entryPoint},
			Routes: []traefikv1alpha1.RouteTCP{
				{
					Match: fmt.Sprintf("HostSNI(`%s`)", host),
					Services: []traefikv1alpha1.ServiceTCP{
						{
							Name: serviceName,
							Port: intstr.FromInt(port),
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
