/*
Copyright 2021.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controllers

import (
	goctx "context"
	"fmt"
	"reflect"

	"github.com/pkg/errors"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	kerrors "k8s.io/apimachinery/pkg/util/errors"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/klog/v2"
	"k8s.io/utils/ptr"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	capiutil "sigs.k8s.io/cluster-api/util"
	"sigs.k8s.io/cluster-api/util/finalizers"
	"sigs.k8s.io/cluster-api/util/patch"
	"sigs.k8s.io/cluster-api/util/paused"
	"sigs.k8s.io/cluster-api/util/predicates"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/builder"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	ctrlutil "sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	ctrlmgr "sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/predicate"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/config"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/context"
	towerresources "github.com/smartxworks/cluster-api-provider-elf/pkg/resources"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/service"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/util"
	capieutil "github.com/smartxworks/cluster-api-provider-elf/pkg/util/capi"
	capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"
	machineutil "github.com/smartxworks/cluster-api-provider-elf/pkg/util/machine"
)

//+kubebuilder:rbac:groups=core,resources=secrets,verbs=get;list;watch;create;patch
//+kubebuilder:rbac:groups=core,resources=configmaps,verbs=get;list;watch
//+kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=elfclusters,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=elfclusters/status,verbs=get;update;patch
//+kubebuilder:rbac:groups=infrastructure.cluster.x-k8s.io,resources=elfclusters/finalizers,verbs=update
//+kubebuilder:rbac:groups=cluster.x-k8s.io,resources=clusters;clusters/status,verbs=get;list;watch
//+kubebuilder:rbac:groups=apiextensions.k8s.io,resources=customresourcedefinitions,verbs=get;list;watch
//+kubebuilder:rbac:groups=apiextensions.k8s.io,resources=customresourcedefinitions;customresourcedefinitions/status,verbs=update;patch,resourceNames=elfclusters.infrastructure.cluster.x-k8s.io;elfmachines.infrastructure.cluster.x-k8s.io;elfmachinetemplates.infrastructure.cluster.x-k8s.io

// AddClusterControllerToManager adds the cluster controller to the provided
// manager.
func AddClusterControllerToManager(ctx goctx.Context, ctrlMgrCtx *context.ControllerManagerContext, mgr ctrlmgr.Manager, options controller.Options) error {
	var (
		clusterControlledType     = &capev1.ElfCluster{}
		clusterControlledTypeName = reflect.TypeOf(clusterControlledType).Elem().Name()
		clusterControlledTypeGVK  = capev1.GroupVersion.WithKind(clusterControlledTypeName)
	)

	reconciler := &ElfClusterReconciler{
		ControllerManagerContext: ctrlMgrCtx,
		NewVMService:             service.NewVMService,
	}
	predicateLog := ctrl.LoggerFrom(ctx).WithValues("controller", "elfcluster")

	return ctrl.NewControllerManagedBy(mgr).
		// Watch the controlled, infrastructure resource.
		For(clusterControlledType).
		// Watch the CAPI resource that owns this infrastructure resource.
		Watches(
			&capiv1.Cluster{},
			handler.EnqueueRequestsFromMapFunc(capiutil.ClusterToInfrastructureMapFunc(ctx, clusterControlledTypeGVK, mgr.GetClient(), &capev1.ElfCluster{})),
		).
		// Watch ElfMachineTemplate and only trigger cluster reconcile when failureDomains changes.
		Watches(
			&capev1.ElfMachineTemplate{},
			handler.EnqueueRequestsFromMapFunc(reconciler.elfMachineTemplateToCluster()),
			builder.WithPredicates(elfMachineTemplateFailureDomainsPredicate()),
		).
		WithEventFilter(predicates.ResourceNotPausedAndHasFilterLabel(mgr.GetScheme(), predicateLog, ctrlMgrCtx.WatchFilterValue)).
		WithOptions(options).
		Complete(reconciler)
}

// ElfClusterReconciler reconciles a ElfCluster object.
type ElfClusterReconciler struct {
	*context.ControllerManagerContext
	NewVMService service.NewVMServiceFunc
}

// Reconcile ensures the back-end state reflects the Kubernetes resource state intent.
func (r *ElfClusterReconciler) Reconcile(ctx goctx.Context, req ctrl.Request) (_ ctrl.Result, reterr error) {
	log := ctrl.LoggerFrom(ctx)

	// Get the ElfCluster resource for this request.
	var elfCluster capev1.ElfCluster
	if err := r.Client.Get(ctx, req.NamespacedName, &elfCluster); err != nil {
		if apierrors.IsNotFound(err) {
			log.Info("ElfCluster not found, won't reconcile", "key", req.NamespacedName)

			return reconcile.Result{}, nil
		}

		return reconcile.Result{}, err
	}

	// Fetch the CAPI Cluster.
	cluster, err := capieutil.GetOwnerCluster(ctx, r.Client, elfCluster.ObjectMeta)
	if err != nil {
		return reconcile.Result{}, err
	}
	if cluster != nil {
		log = log.WithValues("Cluster", klog.KObj(cluster))
		ctx = ctrl.LoggerInto(ctx, log)
	}

	finalizerAdded, err := finalizers.EnsureFinalizer(ctx, r.Client, &elfCluster, capev1.ClusterFinalizer)
	if err != nil {
		return reconcile.Result{}, err
	}
	if finalizerAdded {
		log.Info("Added finalizer to ElfCluster", "finalizer", capev1.ClusterFinalizer)

		return reconcile.Result{RequeueAfter: config.Cape.DefaultRequeueTimeout}, nil
	}

	if isPaused, requeue, err := paused.EnsurePausedCondition(ctx, r.Client, cluster, &elfCluster); err != nil || isPaused || requeue {
		return reconcile.Result{}, err
	}

	// Create the patch helper.
	patchHelper, err := patch.NewHelper(&elfCluster, r.Client)
	if err != nil {
		return reconcile.Result{}, errors.Wrapf(err, "failed to init patch helper")
	}

	// Create the cluster context for this request.
	clusterCtx := &context.ClusterContext{
		Cluster:     cluster,
		ElfCluster:  &elfCluster,
		PatchHelper: patchHelper,
	}

	// Always issue a patch when exiting this function so changes to the
	// resource are patched back to the API server.
	defer func() {
		if err := capeconditions.SetReadyCondition(&elfCluster,
			capeconditions.ForConditionTypes{
				capev1.ControlPlaneEndpointReadyCondition,
				capev1.TowerAvailableCondition,
			},
		); err != nil {
			reterr = kerrors.NewAggregate([]error{reterr, errors.Wrap(err, "failed to set Ready condition")})
		}

		if err := clusterCtx.Patch(ctx); err != nil {
			reterr = kerrors.NewAggregate([]error{reterr, err})

			clusterCtx.Logger.Error(err, "patch failed", "elfCluster", clusterCtx.String())
		}
	}()

	// Force deletion must work even when Tower is unreachable.
	if elfCluster.DeletionTimestamp.IsZero() || !elfCluster.HasForceDeleteCluster() {
		vmService, err := r.NewVMService(ctx, r.Client, elfCluster.GetCloud(), log)
		if err != nil {
			capeconditions.SetFalse(&elfCluster, capev1.TowerAvailableCondition,
				capev1.TowerUnreachableReason, err.Error())

			return reconcile.Result{}, err
		}
		capeconditions.SetTrue(&elfCluster, capev1.TowerAvailableCondition, capev1.TowerAvailableReason)

		clusterCtx.VMService = vmService
	}

	// Handle deleted clusters
	if !elfCluster.DeletionTimestamp.IsZero() {
		return r.reconcileDelete(ctx, clusterCtx)
	}

	if cluster == nil {
		log.Info("Waiting for Cluster Controller to set OwnerRef on ElfCluster")

		return reconcile.Result{}, nil
	}

	// Handle non-deleted clusters
	return r.reconcileNormal(ctx, clusterCtx)
}

func (r *ElfClusterReconciler) reconcileDelete(ctx goctx.Context, clusterCtx *context.ClusterContext) (reconcile.Result, error) {
	log := ctrl.LoggerFrom(ctx)
	log.Info("Reconciling ElfCluster delete")

	elfMachines, err := machineutil.GetElfMachinesInCluster(ctx, r.Client, clusterCtx.ElfCluster.Namespace, clusterCtx.ElfCluster.Name)
	if err != nil {
		return reconcile.Result{}, errors.Wrapf(err,
			"Unable to list ElfMachines part of ElfCluster %s", klog.KObj(clusterCtx.ElfCluster))
	}

	if len(elfMachines) > 0 {
		log.Info("Waiting for ElfMachines to be deleted", "count", len(elfMachines))

		return reconcile.Result{RequeueAfter: config.Cape.DefaultRequeueTimeout}, nil
	}

	// if cluster need to force delete, skipping infra resource deletion and remove the finalizer.
	if !clusterCtx.ElfCluster.HasForceDeleteCluster() {
		if ok, err := r.reconcileDeleteVMPlacementGroups(ctx, clusterCtx); err != nil {
			return reconcile.Result{}, errors.Wrapf(err, "failed to delete vm placement groups")
		} else if !ok {
			return reconcile.Result{RequeueAfter: config.Cape.DefaultRequeueTimeout}, nil
		}

		r.reconcileDeleteLabels(ctx, clusterCtx)
	}

	// Cluster is deleted so remove the finalizer.
	ctrlutil.RemoveFinalizer(clusterCtx.ElfCluster, capev1.ClusterFinalizer)

	return reconcile.Result{}, nil
}

func (r *ElfClusterReconciler) reconcileDeleteVMPlacementGroups(ctx goctx.Context, clusterCtx *context.ClusterContext) (bool, error) {
	log := ctrl.LoggerFrom(ctx)

	placementGroupPrefix := towerresources.GetVMPlacementGroupNamePrefix(clusterCtx.Cluster)
	if pgNames, err := clusterCtx.VMService.DeleteVMPlacementGroupsByNamePrefix(ctx, placementGroupPrefix); err != nil {
		return false, err
	} else if len(pgNames) > 0 {
		log.Info(fmt.Sprintf("Waiting for the placement groups with name prefix %s to be deleted", placementGroupPrefix), "count", len(pgNames))

		// Delete placement group caches.
		delPGCaches(pgNames)

		return false, nil
	} else {
		log.Info(fmt.Sprintf("The placement groups with name prefix %s are deleted successfully", placementGroupPrefix))
	}

	return true, nil
}

func (r *ElfClusterReconciler) reconcileDeleteLabels(ctx goctx.Context, clusterCtx *context.ClusterContext) {
	log := ctrl.LoggerFrom(ctx)

	if err := r.reconcileDeleteLabel(ctx, clusterCtx, towerresources.GetVMLabelClusterName(), clusterCtx.ElfCluster.Name, true); err != nil {
		log.Error(err, "failed to delete label", "key", towerresources.GetVMLabelClusterName(), "value", clusterCtx.ElfCluster.Name)
	}

	if err := r.reconcileDeleteLabel(ctx, clusterCtx, towerresources.GetVMLabelVIP(), clusterCtx.ElfCluster.Spec.ControlPlaneEndpoint.Host, false); err != nil {
		log.Error(err, "failed to delete label", "key", towerresources.GetVMLabelVIP(), "value", clusterCtx.ElfCluster.Spec.ControlPlaneEndpoint.Host)
	}

	if err := r.reconcileDeleteLabel(ctx, clusterCtx, towerresources.GetVMLabelNamespace(), clusterCtx.ElfCluster.Namespace, true); err != nil {
		log.Error(err, "failed to delete label", "key", towerresources.GetVMLabelNamespace(), "value", clusterCtx.ElfCluster.Namespace)
	}

	if err := r.reconcileDeleteLabel(ctx, clusterCtx, towerresources.GetVMLabelManaged(), "true", true); err != nil {
		log.Error(err, "failed to delete label", "key", towerresources.GetVMLabelManaged(), "value", "true")
	}
}

func (r *ElfClusterReconciler) reconcileDeleteLabel(ctx goctx.Context, clusterCtx *context.ClusterContext, key, value string, strict bool) error {
	log := ctrl.LoggerFrom(ctx)

	labelID, err := clusterCtx.VMService.DeleteLabel(key, value, strict)
	if err != nil {
		return err
	}
	if labelID != "" {
		log.Info(fmt.Sprintf("Label %s:%s deleted", key, value), "labelId", labelID)
	}

	return nil
}

// cleanOrphanLabels cleans unused labels for Tower every day.
// If an error is encountered during the cleanup process,
// it will not be retried and will be started again in the next reconcile.
func (r *ElfClusterReconciler) cleanOrphanLabels(ctx goctx.Context, clusterCtx *context.ClusterContext) {
	log := ctrl.LoggerFrom(ctx)

	// Locking ensures that only one coroutine cleans at the same time
	if ok := acquireLockForGCTowerLabels(clusterCtx.ElfCluster.Spec.Cloud.String()); ok {
		defer releaseLockForForGCTowerLabels(clusterCtx.ElfCluster.Spec.Cloud.String())
	} else {
		return
	}

	log.V(1).Info(fmt.Sprintf("Cleaning orphan labels in Tower %s created by CAPE", clusterCtx.ElfCluster.Spec.Cloud.String()))

	keys := []string{towerresources.GetVMLabelClusterName(), towerresources.GetVMLabelVIP(), towerresources.GetVMLabelNamespace()}
	labelIDs, err := clusterCtx.VMService.CleanUnusedLabels(keys)
	if err != nil {
		log.Error(err, "Warning: failed to clean orphan labels in Tower "+clusterCtx.ElfCluster.Spec.Cloud.String())

		return
	}

	recordGCTimeForTowerLabels(clusterCtx.ElfCluster.Spec.Cloud.String())

	log.V(1).Info(fmt.Sprintf("Labels of Tower %s are cleaned successfully", clusterCtx.ElfCluster.Spec.Cloud.String()), "labelCount", len(labelIDs))
}

func (r *ElfClusterReconciler) reconcileNormal(ctx goctx.Context, clusterCtx *context.ClusterContext) (reconcile.Result, error) {
	log := ctrl.LoggerFrom(ctx)
	log.Info("Reconciling ElfCluster")

	if ok := r.reconcileElfCluster(ctx, clusterCtx); !ok {
		return reconcile.Result{}, nil
	}

	// If the cluster already has ControlPlaneEndpoint set then there is nothing to do.
	if ok := r.reconcileControlPlaneEndpoint(ctx, clusterCtx); !ok {
		return reconcile.Result{}, nil
	}

	if ok, err := r.reconcileFailureDomains(ctx, clusterCtx); err != nil {
		return reconcile.Result{}, err
	} else if !ok {
		return reconcile.Result{RequeueAfter: config.Cape.DefaultRequeueTimeout}, nil
	}

	// Reconcile the ElfCluster resource's initialization state.
	clusterCtx.ElfCluster.Status.Initialization.Provisioned = ptr.To(true)

	// If the cluster is deleted, that's mean that the workload cluster is being deleted
	if !clusterCtx.Cluster.DeletionTimestamp.IsZero() {
		return reconcile.Result{}, nil
	}

	r.cleanOrphanLabels(ctx, clusterCtx)

	// Wait until the API server is online and accessible.
	if !r.isAPIServerOnline(ctx, clusterCtx) {
		return reconcile.Result{}, nil
	}

	return reconcile.Result{}, nil
}

// reconcileElfCluster reconciles the Elf cluster.
func (r *ElfClusterReconciler) reconcileElfCluster(ctx goctx.Context, clusterCtx *context.ClusterContext) bool {
	if clusterCtx.ElfCluster.Spec.ClusterType != "" {
		return true
	}

	log := ctrl.LoggerFrom(ctx)
	log.Info("Waiting for the clusterType to be set")

	return false
}

func (r *ElfClusterReconciler) reconcileControlPlaneEndpoint(ctx goctx.Context, clusterCtx *context.ClusterContext) bool {
	if !clusterCtx.ElfCluster.Spec.ControlPlaneEndpoint.IsZero() {
		capeconditions.SetTrue(clusterCtx.ElfCluster, capev1.ControlPlaneEndpointReadyCondition,
			capev1.ControlPlaneEndpointReadyReason)

		return true
	}

	log := ctrl.LoggerFrom(ctx)
	log.Info("The ControlPlaneEndpoint of ElfCluster is not set")
	capeconditions.SetFalse(clusterCtx.ElfCluster, capev1.ControlPlaneEndpointReadyCondition,
		capev1.WaitingForVIPReason, "")

	return false
}

func (r *ElfClusterReconciler) reconcileFailureDomains(ctx goctx.Context, clusterCtx *context.ClusterContext) (bool, error) {
	log := ctrl.LoggerFrom(ctx)

	kcp, err := machineutil.GetKCPForCluster(ctx, r.Client, client.ObjectKey{Namespace: clusterCtx.Cluster.Namespace, Name: clusterCtx.Cluster.Name})
	if err != nil {
		if apierrors.IsNotFound(err) {
			log.Info("Waiting for KubeadmControlPlane to be created")

			return false, nil
		}

		return false, err
	}

	elfMachineTemplateName := kcp.Spec.MachineTemplate.Spec.InfrastructureRef.Name
	var elfMachineTemplate capev1.ElfMachineTemplate
	if err := r.Client.Get(ctx, client.ObjectKey{Namespace: kcp.Namespace, Name: elfMachineTemplateName}, &elfMachineTemplate); err != nil {
		if apierrors.IsNotFound(err) {
			log.Info("Waiting for ElfMachineTemplate to be created", "name", elfMachineTemplateName)
			return false, nil
		}

		return false, err
	}

	names := sets.New[string]()
	for _, domain := range elfMachineTemplate.Spec.Template.Spec.FailureDomains {
		if domain.ComputeCluster != "" {
			names.Insert(domain.ComputeCluster)
		}
	}

	expectedFailureDomains := make([]capiv1.FailureDomain, 0, names.Len())
	for _, name := range sets.List(names) {
		expectedFailureDomains = append(expectedFailureDomains, capiv1.FailureDomain{Name: name, ControlPlane: ptr.To(true)})
	}

	actualFailureDomains := clusterCtx.ElfCluster.Status.FailureDomains
	if len(actualFailureDomains) == 0 {
		actualFailureDomains = []capiv1.FailureDomain{}
	}

	if !reflect.DeepEqual(expectedFailureDomains, actualFailureDomains) {
		clusterCtx.ElfCluster.Status.FailureDomains = expectedFailureDomains

		log.Info("FailureDomains updated", "failureDomains", expectedFailureDomains)
	}

	return true, nil
}

func (r *ElfClusterReconciler) isAPIServerOnline(ctx goctx.Context, clusterCtx *context.ClusterContext) bool {
	log := ctrl.LoggerFrom(ctx)

	if kubeClient, err := util.NewKubeClient(ctx, r.Client, clusterCtx.Cluster); err == nil {
		if _, err := kubeClient.CoreV1().Nodes().List(ctx, metav1.ListOptions{}); err == nil {
			// The target cluster is online. To make sure the correct control
			// plane endpoint information is logged, it is necessary to fetch
			// an up-to-date Cluster resource. If this fails, then set the
			// control plane endpoint information to the values from the
			// ElfCluster resource, as it must have the correct information
			// if the API server is online.
			cluster := &capiv1.Cluster{}
			clusterKey := client.ObjectKey{Namespace: clusterCtx.Cluster.Namespace, Name: clusterCtx.Cluster.Name}
			if err := r.Client.Get(ctx, clusterKey, cluster); err != nil {
				cluster = clusterCtx.Cluster.DeepCopy()
				cluster.Spec.ControlPlaneEndpoint.Host = clusterCtx.ElfCluster.Spec.ControlPlaneEndpoint.Host
				cluster.Spec.ControlPlaneEndpoint.Port = clusterCtx.ElfCluster.Spec.ControlPlaneEndpoint.Port

				log.Error(err, "failed to get updated cluster object while checking if API server is online")
			}

			log.Info(
				"API server is online",
				"controlPlaneEndpoint", cluster.Spec.ControlPlaneEndpoint.String())

			return true
		}
	}

	return false
}

// elfMachineTemplateToCluster returns a mapper function that maps an ElfMachineTemplate
// to its owning ElfCluster. ElfMachineTemplate has an ownerReference to its Cluster,
// and ElfCluster shares the same name and namespace as the Cluster.
func (r *ElfClusterReconciler) elfMachineTemplateToCluster() handler.MapFunc {
	return func(ctx goctx.Context, obj client.Object) []reconcile.Request {
		elfMachineTemplate, ok := obj.(*capev1.ElfMachineTemplate)
		if !ok {
			return nil
		}

		// Find the Cluster ownerReference on the ElfMachineTemplate.
		var clusterName string
		for _, ref := range elfMachineTemplate.OwnerReferences {
			if ref.Kind == "Cluster" {
				clusterName = ref.Name
				break
			}
		}
		if clusterName == "" {
			return nil
		}

		return []reconcile.Request{
			{
				NamespacedName: client.ObjectKey{
					Namespace: elfMachineTemplate.Namespace,
					Name:      clusterName,
				},
			},
		}
	}
}

// elfMachineTemplateFailureDomainsPredicate returns a predicate that only allows
// Update events on ElfMachineTemplate when the FailureDomains field changes.
func elfMachineTemplateFailureDomainsPredicate() predicate.Funcs {
	return predicate.Funcs{
		UpdateFunc: func(e event.UpdateEvent) bool {
			oldTemplate, ok := e.ObjectOld.(*capev1.ElfMachineTemplate)
			if !ok {
				return false
			}
			newTemplate, ok := e.ObjectNew.(*capev1.ElfMachineTemplate)
			if !ok {
				return false
			}
			return !reflect.DeepEqual(oldTemplate.Spec.Template.Spec.FailureDomains, newTemplate.Spec.Template.Spec.FailureDomains)
		},
		CreateFunc:  func(_ event.CreateEvent) bool { return false },
		DeleteFunc:  func(_ event.DeleteEvent) bool { return false },
		GenericFunc: func(_ event.GenericEvent) bool { return false },
	}
}
