package workload

import (
	"errors"
	"fmt"
	"strings"

	headscalev1beta1 "github.com/infradohq/headscale-operator/api/v1beta1"
	"github.com/infradohq/infracore/internal/domain"
	cpv1 "github.com/k0sproject/k0smotron/api/controlplane/v1beta1"
	infrav1 "github.com/k0sproject/k0smotron/api/infrastructure/v1beta1"
	kmapi "github.com/k0sproject/k0smotron/api/k0smotron.io/v1beta1"
	traefikv1alpha1 "github.com/traefik/traefik/v3/pkg/provider/kubernetes/crd/traefikio/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/utils/ptr"
	clusterv1 "sigs.k8s.io/cluster-api/api/v1beta1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Config controls how workload resources are rendered.
type Config struct {
	// DomainTemplate renders the cluster control plane hostname.
	// Use two `%s` placeholders: first for seed cluster slug, second for region slug.
	DomainTemplate string
	// ServiceCIDR is the default services CIDR when the domain model lacks a value.
	ServiceCIDR string
	// APIIngressPort is the TCP port exposed via Traefik for the Kubernetes API.
	APIIngressPort int
	// KonnectivityIngressPort is the TCP port exposed via Traefik for Konnectivity.
	KonnectivityIngressPort int
	// Headscale configuration.
	Headscale struct {
		// Version is the Headscale version to deploy.
		Version string
		// StorageSize is the storage size for Headscale PVC.
		StorageSize resource.Quantity
		// DomainTemplate renders the Headscale VPN hostname.
		// Use two `%s` placeholders: first for seed cluster slug, second for region slug.
		DomainTemplate string
		// APIKeyManagerImage is the container image for the API key manager.
		APIKeyManagerImage string
		// TLSStoreName is the name of the TLS store for Headscale ingress.
		TLSStoreName string
		// TLSStoreNamespace is the namespace of the TLS store for Headscale ingress.
		TLSStoreNamespace string
		// ImagePullSecrets is the list of image pull secrets for Headscale.
		ImagePullSecrets []string
	}
}

// Composer renders workload control plane objects for a cluster.
type Composer struct {
	config Config
}

var (
	errClusterNil              = errors.New("cluster cannot be nil")
	errSeedClusterNil          = errors.New("seed cluster cannot be nil")
	errSeedClusterRegionNil    = errors.New("seed cluster region must be loaded")
	errClusterVersionMissing   = errors.New("cluster version must be loaded before composing workload resources")
	errClusterPlanMissing      = errors.New("cluster plan must be loaded before composing workload resources")
	errClusterPortsUnallocated = errors.New("cluster ports must be allocated before composing workload resources")
)

// NewComposer returns a Composer with the provided configuration.
func NewComposer(domainTemplate, serviceCIDR, headscaleVersion, headscaleStorageSize string, apiIngressPort, konnectivityIngressPort int, headscaleDomainTemplate, headscaleAPIKeyManagerImage, headscaleTLSStoreName, headscaleTLSStoreNamespace string, headscaleImagePullSecrets []string) (*Composer, error) {
	parsedHeadscaleStorageSize, err := resource.ParseQuantity(headscaleStorageSize)
	if err != nil {
		return nil, fmt.Errorf("failed to parse Headscale storage size: %w", err)
	}

	cfg := Config{
		DomainTemplate:          domainTemplate,
		ServiceCIDR:             serviceCIDR,
		APIIngressPort:          apiIngressPort,
		KonnectivityIngressPort: konnectivityIngressPort,
	}
	cfg.Headscale.Version = headscaleVersion
	cfg.Headscale.StorageSize = parsedHeadscaleStorageSize
	cfg.Headscale.DomainTemplate = headscaleDomainTemplate
	cfg.Headscale.APIKeyManagerImage = headscaleAPIKeyManagerImage
	cfg.Headscale.TLSStoreName = headscaleTLSStoreName
	cfg.Headscale.TLSStoreNamespace = headscaleTLSStoreNamespace
	cfg.Headscale.ImagePullSecrets = headscaleImagePullSecrets

	return &Composer{config: cfg}, nil
}

// Compose generates the list of client objects that should be applied for the workload cluster.
// The seedCluster must have its Region relation loaded.
func (c *Composer) Compose(cluster *domain.Cluster, seedCluster *domain.SeedCluster) ([]client.Object, error) {
	if cluster == nil {
		return nil, errClusterNil
	}

	if seedCluster == nil {
		return nil, errSeedClusterNil
	}

	if seedCluster.Region == nil {
		return nil, errSeedClusterRegionNil
	}

	if cluster.ClusterVersion == nil {
		return nil, errClusterVersionMissing
	}

	if cluster.Plan == nil {
		return nil, errClusterPlanMissing
	}

	const maxPort = 65535
	if cluster.APIPort < 1 || cluster.APIPort > maxPort || cluster.KonnectivityPort < 1 || cluster.KonnectivityPort > maxPort {
		return nil, errClusterPortsUnallocated
	}

	clusterUUIDLowerCase := strings.ToLower(cluster.UUID.String())
	namespace := clusterUUIDLowerCase
	podCIDR := cluster.NodeCIDR
	replicas := cluster.Plan.Replicas

	version := cluster.ClusterVersion.Name
	// Render domain templates with seed slug and region slug
	externalAddress := fmt.Sprintf("%s.%s", clusterUUIDLowerCase, fmt.Sprintf(c.config.DomainTemplate, seedCluster.Slug, seedCluster.Region.Slug))
	headscaleIngressName := "headscale-http"
	headscaleHost := fmt.Sprintf("%s.%s", namespace, fmt.Sprintf(c.config.Headscale.DomainTemplate, seedCluster.Slug, seedCluster.Region.Slug))

	namespaceObj := c.buildNamespaceObject(namespace)
	clusterObj := c.buildClusterObject(cluster.Name, namespace, podCIDR)
	controlPlane := c.buildControlPlaneObject(cluster.Name, namespace, replicas, version, externalAddress, cluster.APIPort, cluster.KonnectivityPort)
	remoteCluster := c.buildRemoteClusterObject(cluster.Name, namespace)

	// Build Headscale resources
	// Build Headscale hostname from domain template
	headscale := c.buildHeadscaleObject(namespace, headscaleHost)
	headscaleUser := c.buildHeadscaleUserObject(namespace, cluster)
	headscaleIngress := c.buildHTTPIngressRoute(namespace, headscaleIngressName, headscaleHost, domain.HeadscaleInstanceName, "http")

	return []client.Object{namespaceObj, headscale, headscaleUser, remoteCluster, controlPlane, clusterObj, headscaleIngress}, nil
}

func (c *Composer) buildNamespaceObject(namespace string) *corev1.Namespace {
	return &corev1.Namespace{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "v1",
			Kind:       "Namespace",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name: namespace,
		},
	}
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

func (c *Composer) buildHTTPIngressRoute(namespace, name, host, serviceName, portName string) client.Object {
	return &traefikv1alpha1.IngressRoute{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "traefik.io/v1alpha1",
			Kind:       "IngressRoute",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: traefikv1alpha1.IngressRouteSpec{
			EntryPoints: []string{"websecure"},
			Routes: []traefikv1alpha1.Route{
				{
					Match: fmt.Sprintf("Host(`%s`)", host),
					Kind:  "Rule",
					Services: []traefikv1alpha1.Service{
						{
							LoadBalancerSpec: traefikv1alpha1.LoadBalancerSpec{
								Name: serviceName,
								Port: intstr.FromString(portName),
							},
						},
					},
				},
			},
			TLS: &traefikv1alpha1.TLS{
				Store: &traefikv1alpha1.TLSStoreRef{
					Name:      c.config.Headscale.TLSStoreName,
					Namespace: c.config.Headscale.TLSStoreNamespace,
				},
			},
		},
	}
}

func (c *Composer) buildHeadscaleObject(namespace string, headscaleHost string) client.Object {
	// Build server URL using the provided headscale host
	serverURL := "https://" + headscaleHost

	return &headscalev1beta1.Headscale{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "headscale.infrado.cloud/v1beta1",
			Kind:       "Headscale",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      domain.HeadscaleInstanceName,
			Namespace: namespace,
		},
		Spec: headscalev1beta1.HeadscaleSpec{
			Version:  c.config.Headscale.Version,
			Replicas: 1,
			Config: headscalev1beta1.HeadscaleConfig{
				ServerURL: serverURL,
				DNS: headscalev1beta1.DNSConfig{
					MagicDNS: ptr.To(false),
				},
				GRPCAllowInsecure: ptr.To(true),
			},
			PersistentVolumeClaim: headscalev1beta1.PersistentVolumeClaimConfig{
				Size: &c.config.Headscale.StorageSize,
			},
			APIKey: headscalev1beta1.APIKeyConfig{
				AutoManage:   ptr.To(true),
				ManagerImage: c.config.Headscale.APIKeyManagerImage,
			},
			ImagePullSecrets: c.config.Headscale.ImagePullSecrets,
		},
	}
}

func (c *Composer) buildHeadscaleUserObject(namespace string, cluster *domain.Cluster) client.Object {
	return &headscalev1beta1.HeadscaleUser{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "headscale.infrado.cloud/v1beta1",
			Kind:       "HeadscaleUser",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      domain.HeadscaleUsername,
			Namespace: namespace,
			Labels: map[string]string{
				"app.kubernetes.io/managed-by":         "infracore",
				"infracore.infrado.cloud/cluster-uuid": cluster.UUID.String(),
				"infracore.infrado.cloud/cluster-name": cluster.Name,
			},
		},
		Spec: headscalev1beta1.HeadscaleUserSpec{
			HeadscaleRef: domain.HeadscaleInstanceName,
			Username:     domain.HeadscaleUsername,
		},
	}
}
