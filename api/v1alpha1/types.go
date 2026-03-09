package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:printcolumn:name="Ready",type="boolean",JSONPath=".status.ready"
// +kubebuilder:printcolumn:name="Gateway URL",type="string",JSONPath=".status.gatewayUrl"
// +kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp"

type Lobster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   LobsterSpec   `json:"spec,omitempty"`
	Status LobsterStatus `json:"status,omitempty"`
}

type LobsterSpec struct {
	// +optional
	Image string `json:"image,omitempty"`
	// +optional
	ImagePullPolicy corev1.PullPolicy `json:"imagePullPolicy,omitempty"`
	// +optional
	GatewayPort int32 `json:"gatewayPort,omitempty"`
	// +optional
	BridgePort int32 `json:"bridgePort,omitempty"`
	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`
	// +kubebuilder:validation:Required
	SecretName string `json:"secretName"`
	// +optional
	Storage StorageSpec `json:"storage,omitempty"`
	// +optional
	Ingress IngressSpec `json:"ingress,omitempty"`
	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`
	// +optional
	Tolerations []corev1.Toleration `json:"tolerations,omitempty"`
	// +optional
	Auth string `json:"auth,omitempty"`
	// +optional
	Paused bool `json:"paused,omitempty"`
	// +optional
	Skills []string `json:"skills,omitempty"`
}

type StorageSpec struct {
	// +optional
	Size string `json:"size,omitempty"`
	// +optional
	StorageClassName *string `json:"storageClassName,omitempty"`
}

type IngressSpec struct {
	// +optional
	Enabled bool `json:"enabled,omitempty"`
	// +optional
	Host string `json:"host,omitempty"`
	// +optional
	TLS bool `json:"tls,omitempty"`
	// +optional
	TLSSecretName string `json:"tlsSecretName,omitempty"`
	// +optional
	IngressClassName *string `json:"ingressClassName,omitempty"`
}

type LobsterStatus struct {
	// +optional
	Ready bool `json:"ready,omitempty"`
	// +optional
	GatewayUrl string `json:"gatewayUrl,omitempty"`
	// +optional
	Message string `json:"message,omitempty"`
}

// +kubebuilder:object:root=true

type LobsterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Lobster `json:"items"`
}
