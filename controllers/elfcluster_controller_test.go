/*
Copyright 2022.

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
	"bytes"
	goctx "context"
	"fmt"
	"time"

	"github.com/go-logr/logr"
	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	"github.com/smartxworks/cloudtower-go-sdk/v2/models"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2"
	"k8s.io/utils/ptr"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	capiutil "sigs.k8s.io/cluster-api/util"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlutil "sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/event"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/context"
	towerresources "github.com/smartxworks/cluster-api-provider-elf/pkg/resources"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/service"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/service/mock_services"
	capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"
	"github.com/smartxworks/cluster-api-provider-elf/test/fake"
)

const (
	Timeout = time.Second * 30
)

var _ = Describe("ElfClusterReconciler", func() {
	var (
		elfCluster       *capev1.ElfCluster
		cluster          *capiv1.Cluster
		logBuffer        *bytes.Buffer
		mockCtrl         *gomock.Controller
		mockVMService    *mock_services.MockVMService
		mockNewVMService service.NewVMServiceFunc
	)

	ctx := goctx.Background()

	BeforeEach(func() {
		logBuffer = new(bytes.Buffer)
		klog.SetOutput(logBuffer)

		elfCluster, cluster = fake.NewClusterObjects()
		// mock
		mockCtrl = gomock.NewController(GinkgoT())
		mockVMService = mock_services.NewMockVMService(mockCtrl)
		mockNewVMService = func(_ goctx.Context, _ client.Client, _ capev1.Cloud, _ logr.Logger) (service.VMService, error) {
			return mockVMService, nil
		}
	})

	AfterEach(func() {
		mockCtrl.Finish()
	})

	Context("Reconcile an ElfCluster", func() {
		It("should not reconcile when ElfCluster not found", func() {
			ctrlMgrCtx := fake.NewControllerManagerContext()
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: capiutil.ObjectKey(elfCluster)})
			Expect(err).ToNot(HaveOccurred())
			Expect(result.RequeueAfter).To(BeZero())
			Expect(logBuffer.String()).To(ContainSubstring("ElfCluster not found, won't reconcile"))
		})

		It("should not error and not requeue the request without cluster", func() {
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: capiutil.ObjectKey(elfCluster)})
			Expect(err).ToNot(HaveOccurred())
			Expect(result.RequeueAfter).To(BeZero())
			Expect(logBuffer.String()).To(ContainSubstring("Waiting for Cluster Controller to set OwnerRef on ElfCluster"))
		})

		It("should not error and not requeue the request when Cluster is paused", func() {
			cluster.Spec.Paused = ptr.To(true)

			ctrlMgrCtx := fake.NewControllerManagerContext(cluster, elfCluster)
			fake.InitClusterOwnerReferences(ctx, ctrlMgrCtx, elfCluster, cluster)

			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: capiutil.ObjectKey(elfCluster)})
			Expect(err).ToNot(HaveOccurred())
			Expect(result.RequeueAfter).To(BeZero())
			Expect(reconciler.Client.Get(ctx, capiutil.ObjectKey(elfCluster), elfCluster)).To(Succeed())
			expectConditions(elfCluster, []conditionAssertion{{capiv1.PausedCondition, metav1.ConditionTrue, capiv1.PausedReason}})
		})

		It("should add finalizer to the elfcluster", func() {
			elfCluster.Spec.ControlPlaneEndpoint.Host = "127.0.0.1"
			elfCluster.Spec.ControlPlaneEndpoint.Port = 6443
			emt := fake.NewElfMachineTemplate()
			kcp := fake.NewKCP()
			kcp.Labels = map[string]string{capiv1.ClusterNameLabel: cluster.Name}
			kcp.Spec.MachineTemplate.Spec.InfrastructureRef.Name = emt.Name
			ctrlMgrCtx := fake.NewControllerManagerContext(cluster, elfCluster, kcp, emt)
			fake.InitClusterOwnerReferences(ctx, ctrlMgrCtx, elfCluster, cluster)

			keys := []string{towerresources.GetVMLabelClusterName(), towerresources.GetVMLabelVIP(), towerresources.GetVMLabelNamespace()}
			mockVMService.EXPECT().CleanUnusedLabels(keys).Return(nil, nil)

			elfClusterKey := capiutil.ObjectKey(elfCluster)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			_, _ = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: elfClusterKey})
			Expect(reconciler.Client.Get(ctx, elfClusterKey, elfCluster)).To(Succeed())
			Expect(elfCluster.Status.Initialization.Provisioned).To(HaveValue(BeTrue()))
			Expect(elfCluster.Finalizers).To(ContainElement(capev1.ClusterFinalizer))
			expectConditions(elfCluster, []conditionAssertion{
				{conditionType: capiv1.ReadyCondition, status: metav1.ConditionTrue, reason: capiv1.ReadyReason},
				{conditionType: capev1.ControlPlaneEndpointReadyCondition, status: metav1.ConditionTrue, reason: capev1.ControlPlaneEndpointReadyReason},
				{conditionType: capev1.TowerAvailableCondition, status: metav1.ConditionTrue, reason: capev1.TowerAvailableReason},
			})
		})

		DescribeTable("should wait for a complete ControlPlaneEndpoint", func(endpoint capiv1.APIEndpoint) {
			elfCluster.Spec.ControlPlaneEndpoint = endpoint
			ctrlMgrCtx := fake.NewControllerManagerContext(cluster, elfCluster)
			fake.InitClusterOwnerReferences(ctx, ctrlMgrCtx, elfCluster, cluster)

			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: capiutil.ObjectKey(elfCluster)})
			Expect(err).ToNot(HaveOccurred())
			Expect(result).To(BeZero())
			Expect(reconciler.Client.Get(ctx, capiutil.ObjectKey(elfCluster), elfCluster)).To(Succeed())
			expectConditions(elfCluster, []conditionAssertion{
				{capiv1.ReadyCondition, metav1.ConditionFalse, capiv1.NotReadyReason},
				{capev1.ControlPlaneEndpointReadyCondition, metav1.ConditionFalse, capev1.WaitingForVIPReason},
				{conditionType: capev1.TowerAvailableCondition, status: metav1.ConditionTrue, reason: capev1.TowerAvailableReason},
			})
			Expect(capeconditions.GetMessage(elfCluster, capiv1.ReadyCondition)).To(ContainSubstring(capev1.WaitingForVIPReason))
		},
			Entry("without host or port", capiv1.APIEndpoint{}),
			Entry("without a port", capiv1.APIEndpoint{Host: "127.0.0.1"}),
			Entry("without a host", capiv1.APIEndpoint{Port: 6443}),
		)
	})

	Context("Delete a ElfCluster", func() {
		BeforeEach(func() {
			ctrlutil.AddFinalizer(elfCluster, capev1.ClusterFinalizer)
			elfCluster.DeletionTimestamp = &metav1.Time{Time: time.Now().UTC()}
		})

		It("should not remove elfcluster finalizer when has elfmachines", func() {
			elfMachine, machine := fake.NewMachineObjects(elfCluster, cluster)
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster, cluster, elfMachine, machine)
			fake.InitOwnerReferences(ctx, ctrlMgrCtx, elfCluster, cluster, elfMachine, machine)

			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			elfClusterKey := capiutil.ObjectKey(elfCluster)
			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: elfClusterKey})
			Expect(logBuffer.String()).To(ContainSubstring("Waiting for ElfMachines to be deleted"))
			Expect(result.RequeueAfter).NotTo(BeZero())
			Expect(err).ShouldNot(HaveOccurred())
			Expect(reconciler.Client.Get(ctx, elfClusterKey, elfCluster)).To(Succeed())
			Expect(elfCluster.Finalizers).To(ContainElement(capev1.ClusterFinalizer))
		})

		It("should delete labels and remove elfcluster finalizer", func() {
			task := fake.NewTowerTask("")
			ctrlMgrCtx := fake.NewControllerManagerContext(cluster, elfCluster)
			fake.InitClusterOwnerReferences(ctx, ctrlMgrCtx, elfCluster, cluster)

			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			elfClusterKey := capiutil.ObjectKey(elfCluster)

			mockVMService.EXPECT().DeleteVMPlacementGroupsByNamePrefix(gomock.Any(), towerresources.GetVMPlacementGroupNamePrefix(cluster)).Return(nil, errors.New("some error"))

			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: elfClusterKey})
			Expect(result).To(BeZero())
			Expect(err).To(HaveOccurred())

			task.Status = models.NewTaskStatus(models.TaskStatusSUCCESSED)
			logBuffer.Reset()
			pg := fake.NewVMPlacementGroup(nil)
			setPGCache(pg)
			placementGroupPrefix := towerresources.GetVMPlacementGroupNamePrefix(cluster)
			mockVMService.EXPECT().DeleteVMPlacementGroupsByNamePrefix(gomock.Any(), placementGroupPrefix).Return([]string{*pg.Name}, nil)
			result, err = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: elfClusterKey})
			Expect(result).NotTo(BeZero())
			Expect(err).NotTo(HaveOccurred())
			Expect(logBuffer.String()).To(ContainSubstring(fmt.Sprintf("Waiting for the placement groups with name prefix %s to be deleted", placementGroupPrefix)))
			Expect(getPGFromCache(*pg.Name)).To(BeNil())

			logBuffer.Reset()
			mockVMService.EXPECT().DeleteVMPlacementGroupsByNamePrefix(gomock.Any(), placementGroupPrefix).Return(nil, nil)
			mockVMService.EXPECT().DeleteLabel(towerresources.GetVMLabelClusterName(), elfCluster.Name, true).Return("labelid", nil)
			mockVMService.EXPECT().DeleteLabel(towerresources.GetVMLabelVIP(), elfCluster.Spec.ControlPlaneEndpoint.Host, false).Return("labelid", nil)
			mockVMService.EXPECT().DeleteLabel(towerresources.GetVMLabelNamespace(), elfCluster.Namespace, true).Return("", nil)
			mockVMService.EXPECT().DeleteLabel(towerresources.GetVMLabelManaged(), "true", true).Return("", nil)
			result, err = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: elfClusterKey})
			Expect(result).To(BeZero())
			Expect(err).NotTo(HaveOccurred())
			Expect(logBuffer.String()).To(ContainSubstring(fmt.Sprintf("The placement groups with name prefix %s are deleted successfully", placementGroupPrefix)))
			Expect(logBuffer.String()).To(ContainSubstring(fmt.Sprintf("Label %s:%s deleted", towerresources.GetVMLabelClusterName(), elfCluster.Name)))
			Expect(apierrors.IsNotFound(reconciler.Client.Get(ctx, elfClusterKey, elfCluster))).To(BeTrue())
		})

		It("should delete failed when tower is out of service", func() {
			mockNewVMService = func(_ goctx.Context, _ client.Client, _ capev1.Cloud, _ logr.Logger) (service.VMService, error) {
				return mockVMService, errors.New("get vm service failed")
			}
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster, cluster)
			fake.InitClusterOwnerReferences(ctx, ctrlMgrCtx, elfCluster, cluster)

			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			elfClusterKey := capiutil.ObjectKey(elfCluster)
			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: elfClusterKey})
			Expect(result).To(BeZero())
			Expect(err).To(HaveOccurred())
			Expect(reconciler.Client.Get(ctx, elfClusterKey, elfCluster)).To(Succeed())
			Expect(elfCluster.Finalizers).To(ContainElement(capev1.ClusterFinalizer))
			expectConditions(elfCluster, []conditionAssertion{
				{capev1.TowerAvailableCondition, metav1.ConditionFalse, capev1.TowerUnreachableReason},
				{capiv1.ReadyCondition, metav1.ConditionFalse, capiv1.NotReadyReason},
			})
		})

		It("should force delete when tower is out of service and cluster need to force delete", func() {
			mockNewVMService = func(_ goctx.Context, _ client.Client, _ capev1.Cloud, _ logr.Logger) (service.VMService, error) {
				return mockVMService, errors.New("get vm service failed")
			}
			elfCluster.Annotations = map[string]string{
				capev1.ElfClusterForceDeleteAnnotation: "",
			}
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster, cluster)
			fake.InitClusterOwnerReferences(ctx, ctrlMgrCtx, elfCluster, cluster)

			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			elfClusterKey := capiutil.ObjectKey(elfCluster)
			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: elfClusterKey})
			Expect(result).To(BeZero())
			Expect(err).ToNot(HaveOccurred())
			Expect(logBuffer.String()).To(ContainSubstring(""))
			Expect(apierrors.IsNotFound(reconciler.Client.Get(ctx, elfClusterKey, elfCluster))).To(BeTrue())
		})
	})

	Context("CleanUnusedLabels", func() {
		BeforeEach(func() {
			resetMemoryCache()
		})

		It("should clean labels for Tower", func() {
			elfCluster.Spec.ControlPlaneEndpoint.Host = "127.0.0.1"
			elfCluster.Spec.ControlPlaneEndpoint.Port = 6443
			ctrlMgrCtx := fake.NewControllerManagerContext(cluster, elfCluster)
			fake.InitClusterOwnerReferences(ctx, ctrlMgrCtx, elfCluster, cluster)
			clusterCtx := &context.ClusterContext{
				Cluster:    cluster,
				ElfCluster: elfCluster,
				Logger:     ctrllog.Log,
				VMService:  mockVMService,
			}

			logBuffer.Reset()
			keys := []string{towerresources.GetVMLabelClusterName(), towerresources.GetVMLabelVIP(), towerresources.GetVMLabelNamespace()}
			mockVMService.EXPECT().CleanUnusedLabels(keys).Return(nil, unexpectedError)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			reconciler.cleanOrphanLabels(ctx, clusterCtx)
			Expect(logBuffer.String()).To(ContainSubstring("Warning: failed to clean orphan labels in Tower " + elfCluster.Spec.Cloud.String()))

			logBuffer.Reset()
			mockVMService.EXPECT().CleanUnusedLabels(keys).Return(nil, nil)
			reconciler.cleanOrphanLabels(ctx, clusterCtx)
			Expect(logBuffer.String()).To(ContainSubstring(fmt.Sprintf("Labels of Tower %s are cleaned successfully", elfCluster.Spec.Cloud.String())))

			logBuffer.Reset()
			reconciler.cleanOrphanLabels(ctx, clusterCtx)
			Expect(logBuffer.String()).NotTo(ContainSubstring(fmt.Sprintf("Cleaning orphan labels in Tower %s created by CAPE", elfCluster.Spec.Cloud.String())))
		})
	})

	Context("elfMachineTemplateFailureDomainsPredicate", func() {
		It("should return false for Create, Delete and Generic events", func() {
			p := elfMachineTemplateFailureDomainsPredicate()
			emt := fake.NewElfMachineTemplate()
			Expect(p.CreateFunc(event.CreateEvent{Object: emt})).To(BeFalse())
			Expect(p.DeleteFunc(event.DeleteEvent{Object: emt})).To(BeFalse())
			Expect(p.GenericFunc(event.GenericEvent{Object: emt})).To(BeFalse())
		})

		It("should return false for Update event when FailureDomains not changed", func() {
			p := elfMachineTemplateFailureDomainsPredicate()
			oldEmt := fake.NewElfMachineTemplate()
			newEmt := oldEmt.DeepCopy()
			Expect(p.UpdateFunc(event.UpdateEvent{ObjectOld: oldEmt, ObjectNew: newEmt})).To(BeFalse())
		})

		It("should return true for Update event when FailureDomains changed", func() {
			p := elfMachineTemplateFailureDomainsPredicate()
			oldEmt := fake.NewElfMachineTemplate()
			newEmt := oldEmt.DeepCopy()
			newEmt.Spec.Template.Spec.FailureDomains = []capev1.CloudFailureDomain{
				{ComputeCluster: "cluster1"},
			}
			Expect(p.UpdateFunc(event.UpdateEvent{ObjectOld: oldEmt, ObjectNew: newEmt})).To(BeTrue())
		})
	})

	Context("elfMachineTemplateToCluster", func() {
		It("should return empty when ElfMachineTemplate has no Cluster ownerRef", func() {
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster, cluster)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			emt := fake.NewElfMachineTemplate()
			requests := reconciler.elfMachineTemplateToCluster()(ctx, emt)
			Expect(requests).To(BeEmpty())
		})

		It("should return the ElfCluster reconcile request when Cluster ownerRef found", func() {
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster, cluster)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			emt := fake.NewElfMachineTemplate()
			emt.OwnerReferences = []metav1.OwnerReference{
				{Kind: "Cluster", Name: cluster.Name, APIVersion: capiv1beta1.GroupVersion.String()},
			}
			requests := reconciler.elfMachineTemplateToCluster()(ctx, emt)
			Expect(requests).To(HaveLen(1))
			Expect(requests[0].NamespacedName.Name).To(Equal(cluster.Name))
			Expect(requests[0].NamespacedName.Namespace).To(Equal(emt.Namespace))
		})
	})

	Context("reconcileFailureDomains", func() {
		It("should return false when KCP not found", func() {
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster, cluster)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			clusterCtx := &context.ClusterContext{
				Cluster:    cluster,
				ElfCluster: elfCluster,
				Logger:     ctrllog.Log,
			}
			ok, err := reconciler.reconcileFailureDomains(ctx, clusterCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(ok).To(BeFalse())
			Expect(logBuffer.String()).To(ContainSubstring("Waiting for KubeadmControlPlane to be created"))
		})

		It("should return false when ElfMachineTemplate not found", func() {
			kcp := fake.NewKCP()
			kcp.Labels = map[string]string{capiv1.ClusterNameLabel: cluster.Name}
			kcp.Spec.MachineTemplate.Spec.InfrastructureRef.Name = "non-existent-emt"
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster, cluster, kcp)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			clusterCtx := &context.ClusterContext{
				Cluster:    cluster,
				ElfCluster: elfCluster,
				Logger:     ctrllog.Log,
			}
			ok, err := reconciler.reconcileFailureDomains(ctx, clusterCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(ok).To(BeFalse())
			Expect(logBuffer.String()).To(ContainSubstring("Waiting for ElfMachineTemplate to be created"))
		})

		It("should publish unique failure domains in name order", func() {
			emt := fake.NewElfMachineTemplate()
			emt.Spec.Template.Spec.FailureDomains = []capev1.CloudFailureDomain{
				{ComputeCluster: "cluster2"},
				{ComputeCluster: "cluster1"},
				{ComputeCluster: "cluster2"},
			}
			kcp := fake.NewKCP()
			kcp.Labels = map[string]string{capiv1.ClusterNameLabel: cluster.Name}
			kcp.Spec.MachineTemplate.Spec.InfrastructureRef.Name = emt.Name
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster, cluster, kcp, emt)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			clusterCtx := &context.ClusterContext{
				Cluster:    cluster,
				ElfCluster: elfCluster,
				Logger:     ctrllog.Log,
			}
			ok, err := reconciler.reconcileFailureDomains(ctx, clusterCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(ok).To(BeTrue())
			Expect(elfCluster.Status.FailureDomains).To(HaveLen(2))
			Expect(elfCluster.Status.FailureDomains[0].Name).To(Equal("cluster1"))
			Expect(elfCluster.Status.FailureDomains[1].Name).To(Equal("cluster2"))
			Expect(logBuffer.String()).To(ContainSubstring("FailureDomains updated"))
		})

		It("should skip FailureDomain entries with empty ComputeCluster", func() {
			emt := fake.NewElfMachineTemplate()
			emt.Spec.Template.Spec.FailureDomains = []capev1.CloudFailureDomain{
				{ComputeCluster: "cluster1"},
				{ComputeCluster: ""},
			}
			kcp := fake.NewKCP()
			kcp.Labels = map[string]string{capiv1.ClusterNameLabel: cluster.Name}
			kcp.Spec.MachineTemplate.Spec.InfrastructureRef.Name = emt.Name
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster, cluster, kcp, emt)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			clusterCtx := &context.ClusterContext{
				Cluster:    cluster,
				ElfCluster: elfCluster,
				Logger:     ctrllog.Log,
			}
			ok, err := reconciler.reconcileFailureDomains(ctx, clusterCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(ok).To(BeTrue())
			Expect(elfCluster.Status.FailureDomains).To(HaveLen(1))
			Expect(elfCluster.Status.FailureDomains[0].Name).To(Equal("cluster1"))
		})

		It("should not log when FailureDomains not changed", func() {
			emt := fake.NewElfMachineTemplate()
			emt.Spec.Template.Spec.FailureDomains = []capev1.CloudFailureDomain{
				{ComputeCluster: "cluster1"},
			}
			controlPlane := true
			elfCluster.Status.FailureDomains = []capiv1.FailureDomain{{Name: "cluster1", ControlPlane: &controlPlane}}
			kcp := fake.NewKCP()
			kcp.Labels = map[string]string{capiv1.ClusterNameLabel: cluster.Name}
			kcp.Spec.MachineTemplate.Spec.InfrastructureRef.Name = emt.Name
			ctrlMgrCtx := fake.NewControllerManagerContext(elfCluster, cluster, kcp, emt)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			clusterCtx := &context.ClusterContext{
				Cluster:    cluster,
				ElfCluster: elfCluster,
				Logger:     ctrllog.Log,
			}
			logBuffer.Reset()
			ok, err := reconciler.reconcileFailureDomains(ctx, clusterCtx)
			Expect(err).NotTo(HaveOccurred())
			Expect(ok).To(BeTrue())
			Expect(logBuffer.String()).NotTo(ContainSubstring("FailureDomains updated"))
		})
	})

	Context("reconcileElfCluster", func() {
		It("should return true when clusterType is stretched", func() {
			elfCluster.Spec.ClusterType = capev1.ElfClusterTypeStretched
			ctrlMgrCtx := fake.NewControllerManagerContext(cluster, elfCluster)
			fake.InitClusterOwnerReferences(ctx, ctrlMgrCtx, elfCluster, cluster)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			ok := reconciler.reconcileElfCluster(ctx, &context.ClusterContext{
				Cluster:    cluster,
				ElfCluster: elfCluster,
				Logger:     ctrllog.Log,
				VMService:  mockVMService,
			})
			Expect(ok).To(BeTrue())
		})

		It("should return false when clusterType is not set", func() {
			elfCluster.Spec.ClusterType = ""
			ctrlMgrCtx := fake.NewControllerManagerContext(cluster, elfCluster)
			fake.InitClusterOwnerReferences(ctx, ctrlMgrCtx, elfCluster, cluster)
			reconciler := &ElfClusterReconciler{ControllerManagerContext: ctrlMgrCtx, NewVMService: mockNewVMService}
			ok := reconciler.reconcileElfCluster(ctx, &context.ClusterContext{
				Cluster:    cluster,
				ElfCluster: elfCluster,
				Logger:     ctrllog.Log,
				VMService:  mockVMService,
			})
			Expect(ok).To(BeFalse())
		})
	})
})
