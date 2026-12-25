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

package v1beta2

import capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"

// Conditions and condition Reasons for the ElfMachine object.

const (
	// VMProvisionedCondition documents the status of the provisioning of a VM.
	VMProvisionedCondition string = "VMProvisioned"

	// FailedCondition documents a terminal failure that requires user intervention.
	// This is a negative-polarity condition: True means a terminal failure is present.
	FailedCondition string = capeconditions.FailedConditionType

	// VMProvisionedReason indicates that the VM is provisioned.
	VMProvisionedReason = "VMProvisioned"

	// WaitingForClusterInfrastructureReason documents an ElfMachine waiting for the cluster
	// infrastructure to be ready before starting the provisioning process.
	WaitingForClusterInfrastructureReason = "WaitingForClusterInfrastructure"

	// WaitingForBootstrapDataReason documents an ElfMachine waiting for the bootstrap
	// script to be ready before starting the provisioning process.
	WaitingForBootstrapDataReason = "WaitingForBootstrapData"

	// WaitingForStaticIPAllocationReason documents an ElfMachine waiting for the allocation of
	// a static IP address.
	WaitingForStaticIPAllocationReason = "WaitingForStaticIPAllocation"

	// CloningReason documents ElfMachine currently executing the clone operation.
	CloningReason = "Cloning"

	// UpdatingReason documents ElfMachine currently executing the update operation.
	UpdatingReason = "Updating"

	// PoweringOnReason documents an ElfMachine currently executing the power on sequence.
	PoweringOnReason = "PoweringOn"

	// PowerOffReason documents an ElfMachine currently executing the power off sequence.
	PowerOffReason = "PoweringOff"

	// ShuttingDownReason documents an ElfMachine currently executing the shut down sequence.
	ShuttingDownReason = "ShuttingDown"

	// PoweringOnFailedReason documents an ElfMachine controller detecting
	// an error while powering on; those kind of errors are usually transient and failed provisioning
	// are automatically re-tried by the controller.
	PoweringOnFailedReason = "PoweringOnFailed"

	// PoweringOffFailedReason documents an ElfMachine controller detecting
	// an error while powering off; those kind of errors are usually transient and failed provisioning
	// are automatically re-tried by the controller.
	PoweringOffFailedReason = "PoweringOffFailed"

	// ShuttingDownFailedReason documents an ElfMachine controller detecting
	// an error while shutting down; those kind of errors are usually transient and failed provisioning
	// are automatically re-tried by the controller.
	ShuttingDownFailedReason = "ShuttingDownFailed"

	// CloningFailedReason documents an ElfMachine controller detecting
	// an error while provisioning; those kind of errors are usually transient and failed provisioning
	// are automatically re-tried by the controller.
	CloningFailedReason = "CloningFailed"

	// UpdatingFailedReason documents an ElfMachine controller detecting
	// an error while updating; those kind of errors are usually transient and failed provisioning
	// are automatically re-tried by the controller.
	UpdatingFailedReason = "UpdatingFailed"

	// DetachingGPUFailedReason documents an ElfMachine controller detecting
	// an error while detaching GPU devices; those kind of errors are usually transient and failed provisioning
	// are automatically re-tried by the controller.
	DetachingGPUFailedReason = "DetachingGPUFailed"

	// AttachingGPUFailedReason documents an ElfMachine controller detecting
	// an error while attaching GPU devices; those kind of errors are usually transient and failed provisioning
	// are automatically re-tried by the controller.
	AttachingGPUFailedReason = "AttachingGPUFailed"

	// TaskFailureReason documents an ElfMachine task failure; the reconcile look will automatically
	// retry the operation, but a user intervention might be required to fix the problem.
	TaskFailureReason = "TaskFailure"

	// MovedToRecycleBinReason documents that the VM was moved to the Tower recycle bin and is treated as deleted.
	MovedToRecycleBinReason = "MovedToRecycleBin"

	// RemovedFromInfrastructureReason documents that the VM was removed from the infrastructure.
	RemovedFromInfrastructureReason = "RemovedFromInfrastructure"

	// CloudInitConfigErrorReason documents a terminal cloud-init configuration error.
	CloudInitConfigErrorReason = "CloudInitConfigError"

	// WaitingForNetworkAddressesReason documents an ElfMachine waiting for the machine network
	// settings to be reported after machine being powered on.
	WaitingForNetworkAddressesReason = "WaitingForNetworkAddresses"

	// WaitingForNetworkMacAddressReason documents an ElfMachine waiting for the machine network
	// settings to be reported after machine being powered on.
	WaitingForNetworkMacAddressReason = "WaitingForNetworkMacAddress"

	// JoiningPlacementGroupReason documents an ElfMachine currently executing the join placement group operation.
	JoiningPlacementGroupReason = "JoiningPlacementGroup"

	// JoiningPlacementGroupFailedReason documents an ElfMachine controller detecting
	// an error while joining placement group; those kind of errors are usually transient and failed provisioning
	// are automatically re-tried by the controller.
	JoiningPlacementGroupFailedReason = "JoiningPlacementGroupFailed"

	// WaitingForPlacementGroupPolicySatisfiedReason documents an ElfMachine
	// waiting for placement group policy be satisfied for VM to joining placement group.
	WaitingForPlacementGroupPolicySatisfiedReason = "WaitingForPlacementGroupPolicySatisfied"

	// WaitingForELFClusterWithSufficientMemoryReason documents an ElfMachine
	// waiting for ELF cluster with sufficient memory to create or power on VM.
	WaitingForELFClusterWithSufficientMemoryReason = "WaitingForELFClusterWithSufficientMemory"

	// WaitingForELFClusterWithSufficientStorageReason documents an ElfMachine
	// waiting for ELF cluster with sufficient storage to create or power on VM.
	WaitingForELFClusterWithSufficientStorageReason = "WaitingForELFClusterWithSufficientStorage"

	// WaitingForAvailableHostRequiredByPlacementGroupReason documents an ElfMachine
	// waiting for an available host required by placement group to create VM.
	WaitingForAvailableHostRequiredByPlacementGroupReason = "WaitingForAvailableHostRequiredByPlacementGroup"

	// SelectingGPUFailedReason documents an ElfMachine controller detecting
	// an error while selecting GPU; those kind of errors are usually transient and failed updating
	// are automatically re-tried by the controller.
	SelectingGPUFailedReason = "SelectingGPUFailed"

	// WaitingForAvailableHostWithEnoughGPUsReason documents an ElfMachine
	// waiting for an available host with enough GPUs to create VM.
	WaitingForAvailableHostWithEnoughGPUsReason = "WaitingForAvailableHostWithEnoughGPUs"

	// ResourcesHotUpdatedCondition documents the status of the hot updating resources of a VM.
	ResourcesHotUpdatedCondition string = "ResourceHotUpdated"

	// ResourcesHotUpdatedReason indicates that the VM resource update is complete.
	ResourcesHotUpdatedReason = "ResourceHotUpdated"

	// ExpandingVMDiskReason documents ElfMachine currently executing the expand disk operation.
	ExpandingVMDiskReason = "ExpandingVMDisk"

	// ExpandingVMDiskFailedReason documents an ElfMachine controller detecting
	// an error while expanding disk; those kind of errors are usually transient and failed updating
	// are automatically re-tried by the controller.
	ExpandingVMDiskFailedReason = "ExpandingVMDiskFailed"

	// ExpandingRootPartitionReason documents ElfMachine currently executing the
	// adding new disk capacity to root directory operation.
	ExpandingRootPartitionReason = "ExpandingRootPartition"

	// ExpandingRootPartitionFailedReason documents an ElfMachine controller
	// detecting an error while adding new disk capacity to root directory; those kind of errors are
	// usually transient and failed updating are automatically re-tried by the controller.
	ExpandingRootPartitionFailedReason = "ExpandingRootPartitionFailed"

	// ExpandingVMComputeResourcesReason documents ElfMachine currently executing the
	// expand resources(CPU/memory) operation.
	ExpandingVMComputeResourcesReason = "ExpandingVMComputeResources"

	// ExpandingVMComputeResourcesFailedReason documents an ElfMachine controller detecting
	// an error while expanding resources(CPU/memory); those kind of errors are usually transient and
	// failed updating are automatically re-tried by the controller.
	ExpandingVMComputeResourcesFailedReason = "ExpandingVMComputeResourcesFailed"

	// RestartingKubeletReason documents ElfMachine currently executing the restart kubelet operation.
	RestartingKubeletReason = "RestartingKubelet"

	// RestartingKubeletFailedReason documents an ElfMachine controller detecting
	// an error while restarting kubelet; those kind of errors are usually transient and failed restarting
	// are automatically re-tried by the controller.
	RestartingKubeletFailedReason = "RestartingKubeletFailed"

	// WaitingForNodeCPUReadyReason documents ElfMachine waiting for
	// the guest kubelet to report the requested CPU capacity after hot expansion.
	WaitingForNodeCPUReadyReason = "WaitingForNodeCPUReady"

	// AddingVMNetworkDeviceReason documents ElfMachine currently executing the adding
	// a new network device operation.
	AddingVMNetworkDeviceReason = "AddingVMNetworkDevice"

	// AddingVMNetworkDeviceFailedReason documents an ElfMachine controller detecting
	// an error while adding a new network device; those kind of errors are usually transient and failed updating
	// are automatically re-tried by the controller.
	AddingVMNetworkDeviceFailedReason = "AddingVMNetworkDeviceFailed"

	// SettingVMNetworkDeviceConfigReason documents ElfMachine currently executing the
	// setting VM network device configuration operation.
	SettingVMNetworkDeviceConfigReason = "SettingVMNetworkDeviceConfig"

	// SettingVMNetworkDeviceConfigFailedReason documents an ElfMachine controller
	// detecting an error while setting VM network device configuration; those kind of errors are usually
	// transient and failed updating are automatically re-tried by the controller.
	SettingVMNetworkDeviceConfigFailedReason = "SettingVMNetworkDeviceConfigFailed"
)

// Conditions and Reasons related to make connections to a Tower. Can currently be used by ElfCluster and ElfMachine

const (
	// TowerAvailableCondition documents the connectivity with tower.
	TowerAvailableCondition string = "TowerAvailable"

	// TowerAvailableReason indicates that the controller can connect to Tower.
	TowerAvailableReason = "TowerAvailable"

	// TowerUnreachableReason documents a controller detecting
	// issues with tower reachability.
	TowerUnreachableReason = "TowerUnreachable"
)

// Conditions and condition Reasons for the ElfCluster object.

const (
	// ControlPlaneEndpointReadyCondition documents the status of control plane endpoint.
	ControlPlaneEndpointReadyCondition string = "ControlPlaneEndpointReady"

	// ControlPlaneEndpointReadyReason indicates that the control plane endpoint has a host and port.
	ControlPlaneEndpointReadyReason = "ControlPlaneEndpointReady"

	// WaitingForVIPReason documents the control plane endpoint of ElfCluster
	// waiting for an IP Address and port.
	WaitingForVIPReason = "WaitingForVIP"
)
