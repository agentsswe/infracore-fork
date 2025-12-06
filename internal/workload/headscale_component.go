package workload

import (
	"fmt"

	headscalev1beta1 "github.com/infradohq/headscale-operator/api/v1beta1"
	"github.com/infradohq/infracore/internal/config"
	"github.com/infradohq/infracore/internal/domain"
	traefikv1alpha1 "github.com/traefik/traefik/v3/pkg/provider/kubernetes/crd/traefikio/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/client-go/kubernetes"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type headscaleComponent struct {
	cfg           *config.Config
	runtimeClient kubernetes.Interface
}

func newHeadscaleComponent(cfg *config.Config, runtimeClient kubernetes.Interface) ComponentComposer {
	return &headscaleComponent{
		cfg:           cfg,
		runtimeClient: runtimeClient,
	}
}

func (c *headscaleComponent) Compose(cluster *domain.Cluster, seedCluster *domain.SeedCluster) ([]client.Object, error) {
	namespace := cluster.GetNamespace()
	headscaleHost := domain.GetHeadscaleHost(cluster, seedCluster, c.cfg.Kubernetes.Workload.Headscale.DomainTemplate)

	headscale := c.buildHeadscale(namespace, headscaleHost)
	user := c.buildHeadscaleUser(namespace, cluster)
	ingress := c.buildIngress(namespace, headscaleHost)

	objs := []client.Object{headscale, user, ingress}

	return objs, nil
}

func (c *headscaleComponent) buildHeadscale(namespace, host string) client.Object {
	serverURL := "https://" + host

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
			Version:  c.cfg.Kubernetes.Workload.Headscale.Version,
			Replicas: 1,
			Config: headscalev1beta1.HeadscaleConfig{
				ServerURL: serverURL,
				DNS: headscalev1beta1.DNSConfig{
					MagicDNS: ptr.To(false),
				},
				GRPCAllowInsecure: ptr.To(true),
			},
			PersistentVolumeClaim: headscalev1beta1.PersistentVolumeClaimConfig{
				Size: &c.cfg.Kubernetes.Workload.Headscale.StorageSizeQty,
			},
			APIKey: headscalev1beta1.APIKeyConfig{
				AutoManage:   ptr.To(true),
				ManagerImage: c.cfg.Kubernetes.Workload.Headscale.APIKeyManagerImage,
			},
		},
	}
}

func (c *headscaleComponent) buildHeadscaleUser(namespace string, cluster *domain.Cluster) client.Object {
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

func (c *headscaleComponent) buildIngress(namespace, host string) client.Object {
	return &traefikv1alpha1.IngressRoute{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "traefik.io/v1alpha1",
			Kind:       "IngressRoute",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      "headscale",
			Namespace: namespace,
		},
		Spec: traefikv1alpha1.IngressRouteSpec{
			EntryPoints: []string{"websecure"},
			Routes: []traefikv1alpha1.Route{
				{
					Match: fmt.Sprintf("Host(`%s`) && HeadersRegexp(`Content-Type`, `^application/grpc`)", host),
					Kind:  "Rule",
					Services: []traefikv1alpha1.Service{
						{
							LoadBalancerSpec: traefikv1alpha1.LoadBalancerSpec{
								Name:   domain.HeadscaleInstanceName,
								Port:   intstr.FromString("grpc"),
								Scheme: "h2c",
							},
						},
					},
				},
				{
					Match: fmt.Sprintf("Host(`%s`)", host),
					Kind:  "Rule",
					Services: []traefikv1alpha1.Service{
						{
							LoadBalancerSpec: traefikv1alpha1.LoadBalancerSpec{
								Name: domain.HeadscaleInstanceName,
								Port: intstr.FromString("http"),
							},
						},
					},
				},
			},
			TLS: &traefikv1alpha1.TLS{
				Store: &traefikv1alpha1.TLSStoreRef{
					Name:      c.cfg.Kubernetes.Workload.Headscale.TLSStoreName,
					Namespace: c.cfg.Kubernetes.Workload.Headscale.TLSStoreNamespace,
				},
			},
		},
	}
}
