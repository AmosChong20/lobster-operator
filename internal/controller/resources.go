package controller

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	openclawv1 "github.com/openclaw/lobster-operator/api/v1alpha1"
)

func skillsHash(skills []string) string {
	if len(skills) == 0 {
		return ""
	}
	sorted := make([]string, len(skills))
	copy(sorted, skills)
	sort.Strings(sorted)
	h := sha256.Sum256([]byte(strings.Join(sorted, ",")))
	return fmt.Sprintf("%x", h[:])[:12]
}

func labels(o *openclawv1.Lobster) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       "lobster",
		"app.kubernetes.io/instance":   o.Name,
		"app.kubernetes.io/managed-by": "lobster-operator",
	}
}

func buildPVC(o *openclawv1.Lobster) *corev1.PersistentVolumeClaim {
	pvc := &corev1.PersistentVolumeClaim{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "v1",
			Kind:       "PersistentVolumeClaim",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      o.Name,
			Namespace: o.Namespace,
			Labels:    labels(o),
		},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources: corev1.VolumeResourceRequirements{
				Requests: corev1.ResourceList{
					corev1.ResourceStorage: resource.MustParse(o.Spec.Storage.Size),
				},
			},
		},
	}
	if o.Spec.Storage.StorageClassName != nil {
		pvc.Spec.StorageClassName = o.Spec.Storage.StorageClassName
	}
	return pvc
}

func buildAllowedOrigins(o *openclawv1.Lobster) string {
	origins := []string{fmt.Sprintf("http://localhost:%d", o.Spec.GatewayPort)}
	if o.Spec.Ingress.Enabled && o.Spec.Ingress.Host != "" {
		scheme := "http"
		if o.Spec.Ingress.TLS {
			scheme = "https"
		}
		origins = append(origins, fmt.Sprintf("%s://%s", scheme, o.Spec.Ingress.Host))
	}
	// JSON array format
	result := `[`
	for i, origin := range origins {
		if i > 0 {
			result += ","
		}
		result += fmt.Sprintf(`"%s"`, origin)
	}
	result += `]`
	return result
}

func buildDeployment(o *openclawv1.Lobster, skills []string, hubURL string) *appsv1.Deployment {
	replicas := int32(1)
	if o.Spec.Paused {
		replicas = 0
	}
	runAsUser := int64(1000)
	runAsGroup := int64(1000)
	fsGroup := int64(1000)

	gatewayArgs := []string{
		"node", "openclaw.mjs", "gateway",
		"--allow-unconfigured",
		"--bind", "lan",
		"--port", strconv.Itoa(int(o.Spec.GatewayPort)),
	}
	if o.Spec.Auth != "" {
		gatewayArgs = append(gatewayArgs, "--auth", o.Spec.Auth)
		if o.Spec.Auth == "token" {
			gatewayArgs = append(gatewayArgs, "--token", "$(OPENCLAW_GATEWAY_TOKEN)")
		}
	}

	podAnnotations := map[string]string{}
	if h := skillsHash(skills); h != "" {
		podAnnotations["openclaw.ai/skills-hash"] = h
	}

	return &appsv1.Deployment{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "apps/v1",
			Kind:       "Deployment",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      o.Name,
			Namespace: o.Namespace,
			Labels:    labels(o),
		},
		Spec: appsv1.DeploymentSpec{
			Replicas: &replicas,
			Selector: &metav1.LabelSelector{
				MatchLabels: labels(o),
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels:      labels(o),
					Annotations: podAnnotations,
				},
				Spec: corev1.PodSpec{
					SecurityContext: &corev1.PodSecurityContext{
						RunAsUser:  &runAsUser,
						RunAsGroup: &runAsGroup,
						FSGroup:    &fsGroup,
					},
					InitContainers: []corev1.Container{
						buildInitContainer(o, skills, hubURL),
					},
					Containers: []corev1.Container{
						{
							Name:            "lobster",
							Image:           o.Spec.Image,
							ImagePullPolicy: o.Spec.ImagePullPolicy,
							Args:            gatewayArgs,
							Ports: []corev1.ContainerPort{
								{Name: "gateway", ContainerPort: o.Spec.GatewayPort, Protocol: corev1.ProtocolTCP},
								{Name: "bridge", ContainerPort: o.Spec.BridgePort, Protocol: corev1.ProtocolTCP},
							},
							EnvFrom: []corev1.EnvFromSource{
								{SecretRef: &corev1.SecretEnvSource{
									LocalObjectReference: corev1.LocalObjectReference{Name: o.Spec.SecretName},
								}},
							},
							Resources: o.Spec.Resources,
							VolumeMounts: []corev1.VolumeMount{
								{Name: "data", MountPath: "/home/node/.openclaw"},
							},
							LivenessProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									HTTPGet: &corev1.HTTPGetAction{
										Path: "/healthz",
										Port: intstr.FromString("gateway"),
									},
								},
								InitialDelaySeconds: 10,
								PeriodSeconds:       30,
							},
							ReadinessProbe: &corev1.Probe{
								ProbeHandler: corev1.ProbeHandler{
									HTTPGet: &corev1.HTTPGetAction{
										Path: "/readyz",
										Port: intstr.FromString("gateway"),
									},
								},
								InitialDelaySeconds: 5,
								PeriodSeconds:       10,
							},
						},
					},
					Volumes: []corev1.Volume{
						{
							Name: "data",
							VolumeSource: corev1.VolumeSource{
								PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
									ClaimName: o.Name,
								},
							},
						},
					},
					NodeSelector: o.Spec.NodeSelector,
					Tolerations:  o.Spec.Tolerations,
				},
			},
		},
	}
}

func buildInitContainer(o *openclawv1.Lobster, skills []string, hubURL string) corev1.Container {
	script := fmt.Sprintf(
		`node openclaw.mjs config set gateway.controlUi.allowedOrigins '%s'`,
		buildAllowedOrigins(o),
	)

	var env []corev1.EnvVar

	if len(skills) > 0 {
		skillListJSON, _ := json.Marshal(skills)

		env = []corev1.EnvVar{
			{Name: "SKILL_HUB_URL", Value: hubURL},
			{Name: "SKILL_LIST", Value: string(skillListJSON)},
		}

		script += `
rm -rf /home/node/.openclaw/skills
mkdir -p /home/node/.openclaw/skills
curl -sf -X POST "$SKILL_HUB_URL/api/v1/skills/_bulk/archive" \
  -H "Content-Type: application/json" \
  -d "{\"skills\": $SKILL_LIST}" \
  | tar xz -C /home/node/.openclaw/skills
`
	}

	return corev1.Container{
		Name:            "init-config",
		Image:           o.Spec.Image,
		ImagePullPolicy: o.Spec.ImagePullPolicy,
		Command:         []string{"sh", "-c"},
		Args:            []string{script},
		Env:             env,
		VolumeMounts: []corev1.VolumeMount{
			{Name: "data", MountPath: "/home/node/.openclaw"},
		},
	}
}

func buildService(o *openclawv1.Lobster) *corev1.Service {
	return &corev1.Service{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "v1",
			Kind:       "Service",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      o.Name,
			Namespace: o.Namespace,
			Labels:    labels(o),
		},
		Spec: corev1.ServiceSpec{
			Type:     corev1.ServiceTypeClusterIP,
			Selector: labels(o),
			Ports: []corev1.ServicePort{
				{Name: "gateway", Port: o.Spec.GatewayPort, TargetPort: intstr.FromString("gateway"), Protocol: corev1.ProtocolTCP},
				{Name: "bridge", Port: o.Spec.BridgePort, TargetPort: intstr.FromString("bridge"), Protocol: corev1.ProtocolTCP},
			},
		},
	}
}

func buildIngress(o *openclawv1.Lobster) *networkingv1.Ingress {
	pathType := networkingv1.PathTypePrefix
	ing := &networkingv1.Ingress{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "networking.k8s.io/v1",
			Kind:       "Ingress",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      o.Name,
			Namespace: o.Namespace,
			Labels:    labels(o),
		},
		Spec: networkingv1.IngressSpec{
			Rules: []networkingv1.IngressRule{
				{
					Host: o.Spec.Ingress.Host,
					IngressRuleValue: networkingv1.IngressRuleValue{
						HTTP: &networkingv1.HTTPIngressRuleValue{
							Paths: []networkingv1.HTTPIngressPath{
								{
									Path:     "/",
									PathType: &pathType,
									Backend: networkingv1.IngressBackend{
										Service: &networkingv1.IngressServiceBackend{
											Name: o.Name,
											Port: networkingv1.ServiceBackendPort{
												Name: "gateway",
											},
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}
	if o.Spec.Ingress.IngressClassName != nil {
		ing.Spec.IngressClassName = o.Spec.Ingress.IngressClassName
	}
	if o.Spec.Ingress.TLS {
		ing.Spec.TLS = []networkingv1.IngressTLS{
			{
				Hosts:      []string{o.Spec.Ingress.Host},
				SecretName: o.Spec.Ingress.TLSSecretName,
			},
		}
	}
	return ing
}

func gatewayURL(o *openclawv1.Lobster) string {
	return fmt.Sprintf("http://%s.%s.svc:%d", o.Name, o.Namespace, o.Spec.GatewayPort)
}
