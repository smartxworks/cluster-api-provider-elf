/*
Copyright 2024.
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
	"strings"
	"time"

	"github.com/pkg/errors"
	"github.com/smartxworks/cloudtower-go-sdk/v2/models"
	agentv1 "github.com/smartxworks/host-config-agent-api/api/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	capiremote "sigs.k8s.io/cluster-api/controllers/remote"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/context"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/hostagent"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/service"
	capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"
)

func (r *ElfMachineReconciler) reconcileVMResources(ctx goctx.Context, machineCtx *context.MachineContext, vm *models.VM) (bool, error) {
	if ok, err := r.reconcileVMCPUAndMemory(ctx, machineCtx, vm); err != nil || !ok {
		return ok, err
	}

	if ok, err := r.restartKubelet(ctx, machineCtx); err != nil || !ok {
		return ok, err
	}

	if ok, err := r.reconcileNodeCPU(ctx, machineCtx); err != nil || !ok {
		return ok, err
	}

	if ok, err := r.reconcieVMVolume(ctx, machineCtx, vm, capev1.ResourcesHotUpdatedCondition); err != nil || !ok {
		return ok, err
	}

	if ok, err := r.expandVMRootPartition(ctx, machineCtx); err != nil || !ok {
		return ok, err
	}

	if ok, err := r.reconcieVMNetworkDevices(ctx, machineCtx, vm); err != nil || !ok {
		return ok, err
	}

	if capeconditions.IsFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition) {
		capeconditions.SetTrue(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.ResourcesHotUpdatedReason)
	}

	return true, nil
}

// reconcieVMVolume ensures that the vm disk size is as expected.
//
// The conditionType param: VMProvisionedCondition/ResourcesHotUpdatedCondition.
func (r *ElfMachineReconciler) reconcieVMVolume(ctx goctx.Context, machineCtx *context.MachineContext, vm *models.VM, conditionType string) (bool, error) {
	// If the capacity is 0, it means that the disk size has not changed and returns directly.
	if machineCtx.ElfMachine.Spec.DiskGiB == 0 {
		return true, nil
	}

	log := ctrl.LoggerFrom(ctx)

	vmDiskIDs := make([]string, len(vm.VMDisks))
	for i := range len(vm.VMDisks) {
		vmDiskIDs[i] = *vm.VMDisks[i].ID
	}

	vmDisks, err := machineCtx.VMService.GetVMDisks(vmDiskIDs)
	if err != nil {
		return false, errors.Wrapf(err, "failed to get disks for vm %s/%s", *vm.ID, *vm.Name)
	} else if len(vmDisks) == 0 {
		return false, errors.Errorf("no disks found for vm %s/%s", *vm.ID, *vm.Name)
	}
	systemDisk := service.GetVMSystemDisk(vmDisks)

	vmVolume, err := machineCtx.VMService.GetVMVolume(*systemDisk.VMVolume.ID)
	if err != nil {
		return false, err
	}

	diskSize := service.ByteToGiB(*vmVolume.Size)
	machineCtx.ElfMachine.Status.Resources.Disk = diskSize

	if machineCtx.ElfMachine.Spec.DiskGiB > diskSize {
		return false, r.resizeVMVolume(ctx, machineCtx, vmVolume, *service.TowerDisk(machineCtx.ElfMachine.Spec.DiskGiB), conditionType)
	} else if machineCtx.ElfMachine.Spec.DiskGiB < diskSize {
		log.V(3).Info(fmt.Sprintf("Current disk capacity is larger than expected, skipping expand vm volume %s/%s", *vmVolume.ID, *vmVolume.Name), "currentSize", diskSize, "expectedSize", machineCtx.ElfMachine.Spec.DiskGiB)
	}

	return true, nil
}

// resizeVMVolume sets the volume to the specified size.
func (r *ElfMachineReconciler) resizeVMVolume(ctx goctx.Context, machineCtx *context.MachineContext, vmVolume *models.VMVolume, diskSize int64, conditionType string) error {
	log := ctrl.LoggerFrom(ctx)

	reason := capeconditions.GetReason(machineCtx.ElfMachine, conditionType)
	if reason == "" ||
		(reason != capev1.ExpandingVMDiskReason && reason != capev1.ExpandingVMDiskFailedReason) {
		capeconditions.SetFalse(machineCtx.ElfMachine, conditionType, capev1.ExpandingVMDiskReason, "")

		// Save the conditionType first, and then expand the disk capacity.
		// This prevents the disk expansion from succeeding but failing to save the
		// conditionType, causing ElfMachine to not record the conditionType.
		return nil
	}

	if insufficient, message := isELFClusterStorageInsufficient(machineCtx); insufficient {
		if canRetry := canRetryStorageAllocation(machineCtx); !canRetry {
			capeconditions.SetFalse(machineCtx.ElfMachine, conditionType,
				capev1.ExpandingVMDiskReason, "Waiting for the ELF cluster with sufficient storage")
			log.V(1).Info(message + ", skip updating VM volume size")
			return nil
		}

		log.V(1).Info(message + " and the retry silence period passes, will try to update the VM volume size")
	}

	if service.IsTowerResourcePerformingAnOperation(vmVolume.EntityAsyncStatus) {
		log.Info("Waiting for vm volume task done", "volume", fmt.Sprintf("%s/%s", *vmVolume.ID, *vmVolume.Name))

		return nil
	}

	withTaskVMVolume, err := machineCtx.VMService.ResizeVMVolume(*vmVolume.ID, diskSize)
	if err != nil {
		capeconditions.SetFalse(machineCtx.ElfMachine, conditionType,
			capev1.ExpandingVMDiskFailedReason, err.Error())

		return errors.Wrapf(err, "failed to trigger expand size from %d to %d for vm volume %s/%s", *vmVolume.Size, diskSize, *vmVolume.ID, *vmVolume.Name)
	}

	machineCtx.ElfMachine.SetTask(*withTaskVMVolume.TaskID)

	log.Info(fmt.Sprintf("Waiting for the vm volume %s/%s to be expanded", *vmVolume.ID, *vmVolume.Name), "taskRef", machineCtx.ElfMachine.Status.TaskRef, "oldSize", *vmVolume.Size, "newSize", diskSize)

	return nil
}

// expandVMRootPartition adds new disk capacity to root partition.
func (r *ElfMachineReconciler) expandVMRootPartition(ctx goctx.Context, machineCtx *context.MachineContext) (bool, error) {
	reason := capeconditions.GetReason(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition)
	if reason == "" {
		return true, nil
	} else if reason != capev1.ExpandingVMDiskReason &&
		reason != capev1.ExpandingVMDiskFailedReason &&
		reason != capev1.ExpandingRootPartitionReason &&
		reason != capev1.ExpandingRootPartitionFailedReason {
		return true, nil
	}

	if reason != capev1.ExpandingRootPartitionFailedReason {
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.ExpandingRootPartitionReason, "")
	}

	return r.reconcileHostJob(ctx, machineCtx, hostagent.HostAgentJobTypeExpandRootPartition, nil)
}

// reconcileVMCPUAndMemory ensures that the vm CPU and memory are as expected.
func (r *ElfMachineReconciler) reconcileVMCPUAndMemory(ctx goctx.Context, machineCtx *context.MachineContext, vm *models.VM) (bool, error) {
	machineCtx.ElfMachine.Status.Resources.CPUCores = *vm.Vcpu
	machineCtx.ElfMachine.Status.Resources.Memory = *resource.NewQuantity(service.ByteToMiB(*vm.Memory)*1024*1024, resource.BinarySI)

	if machineCtx.ElfMachine.Spec.NumCPUs <= *vm.Vcpu &&
		machineCtx.ElfMachine.Spec.MemoryMiB <= service.ByteToMiB(*vm.Memory) {
		return true, nil
	}

	reason := capeconditions.GetReason(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition)
	if reason == "" ||
		(reason != capev1.ExpandingVMComputeResourcesReason && reason != capev1.ExpandingVMComputeResourcesFailedReason) {
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.ExpandingVMComputeResourcesReason, "")

		// Save the condition first, and then expand the resources capacity.
		// This prevents the resources expansion from succeeding but failing to save the
		// condition, causing ElfMachine to not record the condition.
		return false, nil
	}

	log := ctrl.LoggerFrom(ctx)

	if insufficient, message := isELFClusterMemoryInsufficient(machineCtx); insufficient {
		if canRetry := canRetryMemoryAllocation(machineCtx); !canRetry {
			capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
				capev1.ExpandingVMComputeResourcesReason, "Waiting for the ELF cluster with sufficient memory")
			log.V(1).Info(message + ", skip updating VM CPU and memory")
			return false, nil
		}

		log.V(1).Info(message + " and the retry silence period passes, will try to update the VM CPU and memory")
	}

	if ok := acquireTicketForUpdatingVM(machineCtx.ElfMachine.Name); !ok {
		log.V(1).Info(fmt.Sprintf("The VM operation reaches rate limit, skip updating VM %s CPU and memory", machineCtx.ElfMachine.Status.VMRef))

		return false, nil
	}

	withTaskVM, err := machineCtx.VMService.UpdateVM(vm, machineCtx.ElfMachine)
	if err != nil {
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.ExpandingVMComputeResourcesFailedReason, err.Error())

		return false, errors.Wrapf(err, "failed to trigger update CPU and memory for VM %s", *vm.Name)
	}

	machineCtx.ElfMachine.SetTask(*withTaskVM.TaskID)

	log.Info("Waiting for the VM to be updated CPU and memory", "vmRef", machineCtx.ElfMachine.Status.VMRef, "taskRef", machineCtx.ElfMachine.Status.TaskRef)

	return false, nil
}

func (r *ElfMachineReconciler) restartKubelet(ctx goctx.Context, machineCtx *context.MachineContext) (bool, error) {
	reason := capeconditions.GetReason(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition)
	if reason == "" {
		return true, nil
	} else if reason != capev1.ExpandingVMComputeResourcesReason &&
		reason != capev1.ExpandingVMComputeResourcesFailedReason &&
		reason != capev1.RestartingKubeletReason &&
		reason != capev1.RestartingKubeletFailedReason {
		return true, nil
	}

	if reason != capev1.RestartingKubeletFailedReason {
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.RestartingKubeletReason, "")
	}

	return r.reconcileHostJob(ctx, machineCtx, hostagent.HostAgentJobTypeRestartKubelet, nil)
}

// reconcileNodeCPU verifies guest CPU capacity after the hot update and kubelet restart.
func (r *ElfMachineReconciler) reconcileNodeCPU(ctx goctx.Context, machineCtx *context.MachineContext) (bool, error) {
	elfMachine := machineCtx.ElfMachine
	reason := capeconditions.GetReason(elfMachine, capev1.ResourcesHotUpdatedCondition)
	if elfMachine.Spec.NumCPUs == 0 ||
		(reason != capev1.RestartingKubeletReason && reason != capev1.WaitingForNodeCPUReadyReason) {
		return true, nil
	}

	if !machineCtx.Machine.Status.NodeRef.IsDefined() {
		capeconditions.SetFalse(elfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.WaitingForNodeCPUReadyReason, "Waiting for NodeRef to check CPU capacity")
		return false, nil
	}

	kubeClient, err := capiremote.NewClusterClient(ctx, "", r.Client, client.ObjectKeyFromObject(machineCtx.Cluster))
	if err != nil {
		capeconditions.SetFalse(elfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.WaitingForNodeCPUReadyReason,
			"Failed to create workload cluster client to check Node CPU: "+err.Error())
		return false, err
	}

	node := &corev1.Node{}
	if err := kubeClient.Get(ctx, client.ObjectKey{Name: machineCtx.Machine.Status.NodeRef.Name}, node); err != nil {
		capeconditions.SetFalse(elfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.WaitingForNodeCPUReadyReason,
			fmt.Sprintf("Failed to get Node %s to check CPU capacity: %s", machineCtx.Machine.Status.NodeRef.Name, err.Error()))
		return false, err
	}

	// Tower reports the VM configuration; only the guest kubelet can confirm that
	// the added CPUs are actually available inside the VM.
	cpu, ok := node.Status.Capacity[corev1.ResourceCPU]
	if !ok || cpu.CmpInt64(int64(elfMachine.Spec.NumCPUs)) < 0 {
		observedCPU := "<missing>"
		if ok {
			observedCPU = cpu.String()
		}
		capeconditions.SetFalse(elfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.WaitingForNodeCPUReadyReason,
			fmt.Sprintf("Node CPU is below ElfMachine: expected %d, observed %s", elfMachine.Spec.NumCPUs, observedCPU))
		ctrl.LoggerFrom(ctx).V(2).Info("Waiting for Node CPU capacity after hot expansion", "node", node.Name,
			"expectedCPU", elfMachine.Spec.NumCPUs, "observedCPU", observedCPU)
		return false, nil
	}

	return true, nil
}

func (r *ElfMachineReconciler) reconcileHostJob(ctx goctx.Context, machineCtx *context.MachineContext, jobType hostagent.HostAgentJobType, macTypes []hostagent.MacType) (bool, error) {
	log := ctrl.LoggerFrom(ctx)

	// Agent needs to wait for the node exists before it can run and execute commands.
	if !machineCtx.Machine.Status.NodeRef.IsDefined() {
		log.Info("Waiting for node exists for host agent job", "jobType", jobType)

		return false, nil
	}
	nodeName := machineCtx.Machine.Status.NodeRef.Name

	failReason := ""
	switch jobType {
	case hostagent.HostAgentJobTypeExpandRootPartition:
		failReason = capev1.ExpandingRootPartitionFailedReason
	case hostagent.HostAgentJobTypeRestartKubelet:
		failReason = capev1.RestartingKubeletFailedReason
	case hostagent.HostAgentJobTypeSetNetworkDeviceConfig:
		failReason = capev1.SettingVMNetworkDeviceConfigFailedReason
	}

	kubeClient, err := capiremote.NewClusterClient(ctx, "", r.Client, client.ObjectKey{Namespace: machineCtx.Cluster.Namespace, Name: machineCtx.Cluster.Name})
	if err != nil {
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			failReason, "failed to create kubeClient: "+err.Error())
		return false, err
	}

	agentJob, err := hostagent.GetHostJob(ctx, kubeClient, machineCtx.ElfMachine.Namespace, hostagent.GetJobName(machineCtx.ElfMachine, jobType, macTypes))
	if err != nil && !apierrors.IsNotFound(err) {
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			failReason, "failed to get HostOperationJob: "+err.Error())
		return false, err
	}

	if agentJob == nil {
		agentJob, err = hostagent.GenerateJob(ctx, r.Client, machineCtx.ElfMachine, jobType, macTypes, nodeName)
		if err != nil {
			capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
				failReason, "failed to generate host agent job: "+err.Error())
			return false, err
		}

		if err = kubeClient.Create(ctx, agentJob); err != nil {
			capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
				failReason, err.Error())
			return false, err
		}

		log.Info("Waiting for job to complete", "hostAgentJob", agentJob.Name, "macTypes", macTypes)

		return false, nil
	}

	switch agentJob.Status.Phase {
	case agentv1.PhaseSucceeded:
		log.Info("HostJob succeeded", "hostAgentJob", agentJob.Name)
	case agentv1.PhaseFailed:
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			failReason, agentJob.Status.FailureMessage)
		log.Info("HostJob failed, will try again after three minutes", "hostAgentJob", agentJob.Name, "failureMessage", agentJob.Status.FailureMessage)

		lastExecutionTime := agentJob.Status.LastExecutionTime
		if lastExecutionTime == nil {
			lastExecutionTime = &agentJob.CreationTimestamp
		}
		// Three minutes after the job fails, delete the job and try again.
		if time.Now().After(lastExecutionTime.Add(3 * time.Minute)) {
			if err := kubeClient.Delete(ctx, agentJob); err != nil {
				return false, errors.Wrapf(err, "failed to delete hostJob %s/%s for retry", agentJob.Namespace, agentJob.Name)
			}
		}

		return false, nil
	default:
		log.Info("Waiting for HostJob done", "hostAgentJob", agentJob.Name, "jobStatus", agentJob.Status.Phase)

		return false, nil
	}

	return true, nil
}

func (r *ElfMachineReconciler) reconcieVMNetworkDevices(ctx goctx.Context, machineCtx *context.MachineContext, vm *models.VM) (bool, error) {
	log := ctrl.LoggerFrom(ctx)

	vmNics, err := machineCtx.VMService.GetVMNics(*vm.ID)
	if err != nil {
		return false, err
	}

	if len(vmNics) == 0 {
		err := errors.Errorf("no network devices found for VM %s", service.GetTowerString(vm.Name))
		r.Recorder.Eventf(machineCtx.ElfMachine, nil, corev1.EventTypeWarning, "VMNetworkDevicesNotFound", "ReconcileVMNetworkDevices", "%s", err.Error())
		log.Error(err, "failed to get VM network devices.")

		return false, nil
	}

	if ok, err := r.reconcileVMNics(ctx, machineCtx, vm, vmNics); err != nil || !ok {
		return ok, err
	}

	if ok, err := r.setVMNetworkDeviceConfig(ctx, machineCtx, vmNics); err != nil || !ok {
		return ok, err
	}

	reason := capeconditions.GetReason(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition)
	if reason == "" {
		return true, nil
	} else if reason != capev1.AddingVMNetworkDeviceReason &&
		reason != capev1.AddingVMNetworkDeviceFailedReason &&
		reason != capev1.SettingVMNetworkDeviceConfigFailedReason &&
		reason != capev1.SettingVMNetworkDeviceConfigReason &&
		reason != capev1.WaitingForNetworkAddressesReason &&
		reason != capev1.WaitingForNetworkMacAddressReason {
		return true, nil
	}

	network := machineCtx.ElfMachine.Spec.Network
	for i := range network.Devices {
		if network.Devices[i].NetworkType == capev1.NetworkTypeNone {
			continue
		}

		if service.GetTowerString(vmNics[i].IPAddress) == "" {
			message := fmt.Sprintf("waiting for the vm network device %d ready", i)
			capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
				capev1.WaitingForNetworkAddressesReason, message)
			log.V(1).Info(message)

			return false, nil
		}
	}

	return true, nil
}

// reconcileVMNics ensures that the vm nics are as expected.
func (r *ElfMachineReconciler) reconcileVMNics(ctx goctx.Context, machineCtx *context.MachineContext, vm *models.VM, vmNics []*models.VMNic) (bool, error) {
	devices := machineCtx.ElfMachine.Spec.Network.Devices
	if len(devices) <= len(vmNics) {
		return true, nil
	}

	log := ctrl.LoggerFrom(ctx)

	if len(machineCtx.ElfMachine.Status.Network) != len(vmNics) {
		machineCtx.ElfMachine.Status.Network = []capev1.NetworkStatus{}
		for i := range vmNics {
			machineCtx.ElfMachine.Status.Network = append(machineCtx.ElfMachine.Status.Network, capev1.NetworkStatus{
				IPAddrs:    []string{service.GetTowerString(vmNics[i].IPAddress)},
				MACAddr:    service.GetTowerString(vmNics[i].MacAddress),
				Gateway:    service.GetTowerString(vmNics[i].Gateway),
				SubnetMask: service.GetTowerString(vmNics[i].SubnetMask),
			})
		}

		log.V(1).Info("Set network status for adding new nics", "network", machineCtx.ElfMachine.Status.Network)
	}

	reason := capeconditions.GetReason(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition)
	if reason == "" ||
		(reason != capev1.AddingVMNetworkDeviceReason && reason != capev1.AddingVMNetworkDeviceFailedReason) {
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.AddingVMNetworkDeviceReason, "")
		log.V(1).Info(fmt.Sprintf("Set %s with %s", capev1.ResourcesHotUpdatedCondition, capev1.AddingVMNetworkDeviceReason))

		return false, nil
	}

	var newNics []*models.VMNicParams
	for i := len(vmNics); i < len(devices); i++ {
		device := devices[i]

		vlan, err := machineCtx.VMService.GetVlan(device.Vlan)
		if err != nil {
			return false, err
		}

		nic := &models.VMNicParams{
			Model:         models.NewVMNicModel(models.VMNicModelVIRTIO),
			Enabled:       service.TowerBool(true),
			Mirror:        service.TowerBool(false),
			ConnectVlanID: vlan.ID,
			MacAddress:    service.TowerString(device.MACAddr),
			SubnetMask:    service.TowerString(device.Netmask),
		}

		if len(device.IPAddrs) > 0 {
			nic.IPAddress = service.TowerString(device.IPAddrs[0])
		}

		newNics = append(newNics, nic)
	}

	withTaskVM, err := machineCtx.VMService.AddVMNics(*vm.ID, newNics)
	if err != nil {
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.AddingVMNetworkDeviceFailedReason, err.Error())

		return false, errors.Wrapf(err, "failed to trigger add new nics to vm")
	}

	if reason == capev1.AddingVMNetworkDeviceFailedReason {
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.AddingVMNetworkDeviceReason, "")
	}

	machineCtx.ElfMachine.SetTask(*withTaskVM.TaskID)

	log.Info("Waiting for the vm to be added new nics", "taskRef", machineCtx.ElfMachine.Status.TaskRef, "oldNics", len(vmNics), "newNics", len(newNics))

	return false, nil
}

// setVMNetworkDeviceConfig sets the vm network nics configuration.
func (r *ElfMachineReconciler) setVMNetworkDeviceConfig(ctx goctx.Context, machineCtx *context.MachineContext, vmNics []*models.VMNic) (bool, error) {
	reason := capeconditions.GetReason(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition)
	if reason == "" {
		return true, nil
	} else if reason != capev1.AddingVMNetworkDeviceReason &&
		reason != capev1.AddingVMNetworkDeviceFailedReason &&
		reason != capev1.SettingVMNetworkDeviceConfigReason &&
		reason != capev1.SettingVMNetworkDeviceConfigFailedReason &&
		reason != capev1.WaitingForNetworkMacAddressReason {
		return true, nil
	}

	log := ctrl.LoggerFrom(ctx)

	// Calculate the number of network nics to configure.
	// Skip the first nic(management network).
	deviceCount := len(machineCtx.ElfMachine.Spec.Network.Devices) - 1
	networkCount := len(machineCtx.ElfMachine.Status.Network)
	if networkCount > 0 {
		networkCount -= 1
	}
	toConfigNicCount := deviceCount - networkCount
	vmNicCount := len(vmNics) - 1

	if toConfigNicCount <= 0 {
		log.V(1).Info("No vm nics needs to be set network configuration.", "expectedDevices", machineCtx.ElfMachine.Spec.Network.Devices, "currentDevices", machineCtx.ElfMachine.Status.Network)
		return true, nil
	} else if deviceCount != vmNicCount {
		message := "The expected number of network devices is not equal to the number of vm nics"
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.SettingVMNetworkDeviceConfigFailedReason, message)
		log.V(1).Info(message, "expectedDevices", machineCtx.ElfMachine.Spec.Network.Devices, "currentNics", formatNics(vmNics))

		return false, nil
	}

	var macTypes []hostagent.MacType
	nics := vmNics[1:]
	devices := machineCtx.ElfMachine.Spec.Network.Devices[1:]
	for i := len(nics) - toConfigNicCount; i >= 0 && i < len(nics); i++ {
		if service.GetTowerString(nics[i].MacAddress) == "" {
			message := fmt.Sprintf("Waiting for the vm network device %d mac address", i+1)
			capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
				capev1.WaitingForNetworkMacAddressReason, message)
			log.V(1).Info(message)

			return false, nil
		}

		macTypes = append(macTypes, hostagent.MacType{
			Mac:  service.GetTowerString(nics[i].MacAddress),
			Type: string(devices[i].NetworkType),
		})
	}

	if reason != capev1.SettingVMNetworkDeviceConfigFailedReason {
		capeconditions.SetFalse(machineCtx.ElfMachine, capev1.ResourcesHotUpdatedCondition,
			capev1.SettingVMNetworkDeviceConfigReason, "")
	}

	return r.reconcileHostJob(ctx, machineCtx, hostagent.HostAgentJobTypeSetNetworkDeviceConfig, macTypes)
}

func formatNics(nics []*models.VMNic) string {
	if len(nics) == 0 {
		return "[]"
	}

	formattedNics := make([]string, 0, len(nics))
	for _, nic := range nics {
		vlanID := ""
		if nic.Vlan != nil {
			vlanID = service.GetTowerString(nic.Vlan.ID)
		}
		formattedNics = append(formattedNics, fmt.Sprintf("{id:%s,order:%d,vlan:%s,macAddress:%s}", service.GetTowerString(nic.ID), service.GetTowerInt32(nic.Order), vlanID, service.GetTowerString(nic.MacAddress)))
	}

	return fmt.Sprintf("[%s]", strings.Join(formattedNics, ","))
}
