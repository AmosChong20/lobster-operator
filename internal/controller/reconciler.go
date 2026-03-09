package controller

import (
	"context"
	"fmt"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	openclawv1 "github.com/openclaw/lobster-operator/api/v1alpha1"
)

type LobsterReconciler struct {
	client.Client
	Scheme      *runtime.Scheme
	SkillHubURL string
}

func (r *LobsterReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var oc openclawv1.Lobster
	if err := r.Get(ctx, req.NamespacedName, &oc); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	openclawv1.SetDefaults(&oc.Spec)

	// PVC: create-only to avoid immutable field errors
	if err := r.reconcilePVC(ctx, &oc); err != nil {
		return ctrl.Result{}, r.updateStatus(ctx, &oc, false, fmt.Sprintf("PVC error: %v", err))
	}

	// Deployment
	dep := buildDeployment(&oc, oc.Spec.Skills, r.SkillHubURL)
	if err := controllerutil.SetControllerReference(&oc, dep, r.Scheme); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.serverSideApply(ctx, dep); err != nil {
		return ctrl.Result{}, r.updateStatus(ctx, &oc, false, fmt.Sprintf("Deployment error: %v", err))
	}

	// Service
	svc := buildService(&oc)
	if err := controllerutil.SetControllerReference(&oc, svc, r.Scheme); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.serverSideApply(ctx, svc); err != nil {
		return ctrl.Result{}, r.updateStatus(ctx, &oc, false, fmt.Sprintf("Service error: %v", err))
	}

	// Ingress: create/update if enabled, delete if disabled
	if err := r.reconcileIngress(ctx, &oc); err != nil {
		return ctrl.Result{}, r.updateStatus(ctx, &oc, false, fmt.Sprintf("Ingress error: %v", err))
	}

	// Check deployment readiness
	var currentDep appsv1.Deployment
	if err := r.Get(ctx, types.NamespacedName{Name: oc.Name, Namespace: oc.Namespace}, &currentDep); err != nil {
		return ctrl.Result{}, err
	}

	ready := currentDep.Status.AvailableReplicas > 0
	msg := "Waiting for deployment to become ready"
	if ready {
		msg = "Lobster is running"
	}

	if err := r.updateStatus(ctx, &oc, ready, msg); err != nil {
		logger.Error(err, "failed to update status")
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

func (r *LobsterReconciler) reconcilePVC(ctx context.Context, oc *openclawv1.Lobster) error {
	pvc := buildPVC(oc)
	if err := controllerutil.SetControllerReference(oc, pvc, r.Scheme); err != nil {
		return err
	}

	var existing corev1.PersistentVolumeClaim
	err := r.Get(ctx, types.NamespacedName{Name: pvc.Name, Namespace: pvc.Namespace}, &existing)
	if apierrors.IsNotFound(err) {
		return r.Create(ctx, pvc)
	}
	return err
}

func (r *LobsterReconciler) reconcileIngress(ctx context.Context, oc *openclawv1.Lobster) error {
	if oc.Spec.Ingress.Enabled {
		ing := buildIngress(oc)
		if err := controllerutil.SetControllerReference(oc, ing, r.Scheme); err != nil {
			return err
		}
		return r.serverSideApply(ctx, ing)
	}

	// Delete ingress if it exists and is disabled
	var existing networkingv1.Ingress
	err := r.Get(ctx, types.NamespacedName{Name: oc.Name, Namespace: oc.Namespace}, &existing)
	if apierrors.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return r.Delete(ctx, &existing)
}

func (r *LobsterReconciler) serverSideApply(ctx context.Context, obj client.Object) error {
	return r.Patch(ctx, obj, client.Apply, client.FieldOwner("lobster-operator"), client.ForceOwnership)
}

func (r *LobsterReconciler) updateStatus(ctx context.Context, oc *openclawv1.Lobster, ready bool, message string) error {
	oc.Status.Ready = ready
	oc.Status.Message = message
	if ready {
		oc.Status.GatewayUrl = gatewayURL(oc)
	}
	return r.Status().Update(ctx, oc)
}

func (r *LobsterReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&openclawv1.Lobster{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.Service{}).
		Owns(&corev1.PersistentVolumeClaim{}).
		Owns(&networkingv1.Ingress{}).
		Complete(r)
}
