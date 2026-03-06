package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

func SetDefaults(o *LobsterSpec) {
	if o.Image == "" {
		o.Image = "ghcr.io/openclaw/openclaw:latest"
	}
	if o.GatewayPort == 0 {
		o.GatewayPort = 18789
	}
	if o.BridgePort == 0 {
		o.BridgePort = 18790
	}
	if o.Storage.Size == "" {
		o.Storage.Size = "1Gi"
	}
	if o.Resources.Requests == nil {
		o.Resources.Requests = corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse("100m"),
			corev1.ResourceMemory: resource.MustParse("256Mi"),
		}
	}
}
