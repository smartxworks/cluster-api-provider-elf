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

import (
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	capierrors "sigs.k8s.io/cluster-api/api/deprecated/errors"

	capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"
)

const (
	// MachineFinalizer allows ReconcileElfMachine to clean up ELF
	// resources associated with ElfMachine before removing it from the
	// API Server.
	MachineFinalizer = "elfmachine.infrastructure.cluster.x-k8s.io"

	// MachineStaticIPFinalizer allows ReconcileElfMachine to clean up static ip
	// resources associated with ElfMachine before removing it from the
	// API Server.
	MachineStaticIPFinalizer = "elfmachinestaticip.infrastructure.cluster.x-k8s.io"

	// VMDisconnectionTimestampAnnotation is the annotation identifying the VM of ElfMachine disconnection time.
	VMDisconnectionTimestampAnnotation = "cape.infrastructure.cluster.x-k8s.io/vm-disconnection-timestamp"

	// VMFirstBootTimestampAnnotation is the annotation identifying the VM of ElfMachine first power on time.
	VMFirstBootTimestampAnnotation = "cape.infrastructure.cluster.x-k8s.io/vm-first-boot-timestamp"
)

// ElfMachineSpec defines the desired state of ElfMachine.
type ElfMachineSpec struct {
	// ProviderID is the virtual machine's UUID formatted as
	// elf://f0f6f65d-0786-4170-9ab9-d02187a61ad6
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	ProviderID string `json:"providerID,omitempty"`

	// FailureDomains is a list of failure domain objects.
	// +optional
	// +listType=atomic
	// +kubebuilder:validation:MaxItems=100
	FailureDomains []CloudFailureDomain `json:"failureDomains,omitempty"`

	// HostNamePrefix is the prefix of the hostname for nodes in this machine.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=57
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9](?:[-A-Za-z0-9]*[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[-A-Za-z0-9]*[A-Za-z0-9])?)*$`
	// +optional
	HostNamePrefix string `json:"hostNamePrefix,omitempty"`

	// Template is the name or ID of the template used to clone new machines.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	Template string `json:"template"`

	// OSType is the operation system type of the virtual machine.
	// +kubebuilder:validation:Enum=LINUX;WINDOWS
	// +kubebuilder:default=LINUX
	// +optional
	OSType string `json:"osType,omitempty"`

	// Network is the network configuration for this machine's VM.
	// +optional
	Network NetworkSpec `json:"network,omitempty,omitzero"`

	// NumCPUs is the number of virtual processors in a VM.
	// Defaults to the analogue property value in the template from which this
	// machine is cloned.
	// +optional
	NumCPUs int32 `json:"numCPUS,omitempty"`

	// NumCoresPerSocket is the number of cores among which to distribute CPUs
	// in this VM.
	// +optional
	NumCoresPerSocket int32 `json:"numCoresPerSocket,omitempty"`

	// +optional
	MemoryMiB int64 `json:"memoryMiB,omitempty"`

	// +optional
	DiskGiB int32 `json:"diskGiB,omitempty"`

	// GPUDevices is the list of physical GPUs used by the virtual machine.
	// +optional
	// +listType=atomic
	GPUDevices []GPUPassthroughDeviceSpec `json:"gpuDevices,omitempty"`

	// VGPUDevices is the list of virtual GPUs used by the virtual machine.
	// +optional
	// +listType=atomic
	VGPUDevices []VGPUDeviceSpec `json:"vgpuDevices,omitempty"`

	// +optional
	HA bool `json:"ha,omitempty"`

	// +kubebuilder:validation:Enum=LOW;MEDIUM;HIGH
	// Defaults to MEDIUM.
	// +optional
	HAPriority string `json:"haPriority,omitempty"`

	// +optional
	// +kubebuilder:default=FastClone
	// +kubebuilder:validation:Enum=FullClone;FastClone
	CloneMode CloneMode `json:"cloneMode,omitempty"`

	// Host is a unique identifier for a ELF host.
	// Required when cloneMode is FullClone.
	// Defaults to AUTO_SCHEDULE.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	Host string `json:"host,omitempty"`
}

// ElfMachineStatus defines the observed state of ElfMachine.
type ElfMachineStatus struct {
	// Conditions defines current service state of the ElfMachine.
	// +optional
	// +listType=map
	// +listMapKey=type
	// +kubebuilder:validation:MaxItems=32
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	Initialization ElfMachineInitializationStatus `json:"initialization,omitempty,omitzero"`

	// FailureDomain is the failure domain where the VM has been placed.
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=256
	FailureDomain string `json:"failureDomain,omitempty"`

	Deprecated *ElfMachineDeprecatedStatus `json:"deprecated,omitempty,omitzero"`

	// Addresses contains the Elf instance associated addresses.
	// +optional
	Addresses capiv1.MachineAddresses `json:"addresses,omitempty"`

	// Network returns the network status for each of the machine's configured
	// network interfaces.
	// +optional
	// +listType=atomic
	Network []NetworkStatus `json:"network,omitempty"`

	// GPUDevices returns the GPU devices status for each of the machine's configured
	// GPU devices.
	// +optional
	// +listType=atomic
	GPUDevices []GPUStatus `json:"gpuDevices,omitempty"`

	// Resources records the resources allocated for the machine.
	// +optional
	Resources ResourcesStatus `json:"resources,omitempty,omitzero"`

	// VMRef is used to lookup the VM.
	// This value is set automatically at runtime and should not be set or
	// modified by users.
	// +optional
	VMRef string `json:"vmRef,omitempty"`

	// TaskRef is a managed object reference to a Task related to the machine.
	// This value is set automatically at runtime and should not be set or
	// modified by users.
	// +optional
	TaskRef string `json:"taskRef,omitempty"`

	// HostServerRef is the Tower ID of host server where the virtual machine runs on.
	// This value is set automatically at runtime and should not be set or
	// modified by users.
	// +optional
	HostServerRef string `json:"hostServerRef,omitempty"`

	// HostServerName is the name of host server where the virtual machine runs on.
	// This value is set automatically at runtime and should not be set or
	// modified by users.
	// +optional
	HostServerName string `json:"hostServerName,omitempty"`

	// PlacementGroupRef is the reference to the Tower PlacementGroup which this ElfMachine belongs to.
	// This value is set automatically at runtime and should not be set or
	// modified by users.
	// +optional
	PlacementGroupRef string `json:"placementGroupRef,omitempty"`

	// Zone is the status of the zone.
	// +optional
	Zone ZoneStatus `json:"zone,omitempty,omitzero"`

	// ComputeCluster is the status of the compute cluster.
	// +optional
	ComputeCluster ComputeClusterStatus `json:"computeCluster,omitempty,omitzero"`

	// StorageCluster is the status of the storage cluster used by the VM.
	// +optional
	StorageCluster StorageClusterStatus `json:"storageCluster,omitempty,omitzero"`

	// DataStore is the status of the datastore used by the VM.
	// +optional
	DataStore DataStoreStatus `json:"dataStore,omitempty,omitzero"`
}

// ElfMachineInitializationStatus reports observations of the ElfMachine initialization process.
// +kubebuilder:validation:MinProperties=1
type ElfMachineInitializationStatus struct {
	// Provisioned is true when the infrastructure provider reports that the machine infrastructure is fully provisioned.
	// This field is part of the Cluster API contract and is used to orchestrate initial machine provisioning.
	// +optional
	Provisioned *bool `json:"provisioned,omitempty"`
}

// ElfMachineDeprecatedStatus groups all the status fields that are deprecated and will be removed in a future version.
// See https://github.com/kubernetes-sigs/cluster-api/blob/main/docs/proposals/20240916-improve-status-in-CAPI-resources.md for more context.
type ElfMachineDeprecatedStatus struct {
	// v1beta1 groups all the status fields that are deprecated and will be removed when support for v1beta1 will be dropped.
	//
	// Deprecated: This field is deprecated and is going to be removed when support for v1beta1 will be dropped. Please see https://github.com/kubernetes-sigs/cluster-api/blob/main/docs/proposals/20240916-improve-status-in-CAPI-resources.md for more details.
	//
	// +optional
	V1Beta1 *ElfMachineV1Beta1DeprecatedStatus `json:"v1beta1,omitempty"`
}

// ElfMachineV1Beta1DeprecatedStatus groups all the status fields that are deprecated and will be removed when support for v1beta1 will be dropped.
// See https://github.com/kubernetes-sigs/cluster-api/blob/main/docs/proposals/20240916-improve-status-in-CAPI-resources.md for more context.
type ElfMachineV1Beta1DeprecatedStatus struct {
	// conditions defines current service state of the ElfMachine.
	//
	// Deprecated: This field is deprecated and is going to be removed when support for v1beta1 will be dropped. Please see https://github.com/kubernetes-sigs/cluster-api/blob/main/docs/proposals/20240916-improve-status-in-CAPI-resources.md for more details.
	//
	// +optional
	Conditions capiv1beta1.Conditions `json:"conditions,omitempty"`
	// failureReason will be set in the event that there is a terminal problem reconciling the Machine and will contain a succinct value suitable for machine interpretation.
	//
	// Deprecated: This field is deprecated and is going to be removed when support for v1beta1 will be dropped. Please see https://github.com/kubernetes-sigs/cluster-api/blob/main/docs/proposals/20240916-improve-status-in-CAPI-resources.md for more details.
	//
	// +optional
	FailureReason *capierrors.MachineStatusError `json:"failureReason,omitempty"`
	// failureMessage will be set in the event that there is a terminal problem reconciling the Machine and will contain a more verbose string suitable for logging and human consumption.
	//
	// Deprecated: This field is deprecated and is going to be removed when support for v1beta1 will be dropped. Please see https://github.com/kubernetes-sigs/cluster-api/blob/main/docs/proposals/20240916-improve-status-in-CAPI-resources.md for more details.
	//
	// +optional
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=10240
	FailureMessage *string `json:"failureMessage,omitempty"` //nolint:kubeapilinter // field will be removed when v1beta1 is removed
}

//+kubebuilder:object:root=true
//+kubebuilder:storageversion
//+kubebuilder:subresource:status
//+kubebuilder:printcolumn:name="Ready",type="string",JSONPath=`.status.conditions[?(@.type=="Ready")].status`,description="Current ElfMachine readiness"
//+kubebuilder:printcolumn:name="ProviderID",type="string",JSONPath=".spec.providerID",description="ElfMachine instance ID"
//+kubebuilder:printcolumn:name="IP",type="string",JSONPath=".status.addresses[?(@.address!=\"240.255.0.1\")].address",description="IP addresses of the virtual machine"
//+kubebuilder:printcolumn:name="HOST",type="string",JSONPath=".status.hostServerName",description="Name of host server where the virtual machine runs on"
//+kubebuilder:printcolumn:name="COMPUTECLUSTER",type="string",JSONPath=".status.computeCluster.name",description="Name of compute cluster where the virtual machine runs on"
//+kubebuilder:printcolumn:name="PLACEMENTGROUP",type="string",JSONPath=".status.placementGroupRef",description="ID of Tower placement group which this ElfMachine belongs to"
//+kubebuilder:printcolumn:name="Machine",type="string",JSONPath=".metadata.ownerReferences[?(@.kind==\"Machine\")].name",description="Machine object which owns with this ElfMachine"
//+kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp",description="Time duration since creation of ElfMachine"

// ElfMachine is the Schema for the elfmachines API.
type ElfMachine struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ElfMachineSpec   `json:"spec,omitempty"`
	Status ElfMachineStatus `json:"status,omitempty"`
}

func (m *ElfMachine) GetConditions() []metav1.Condition {
	return m.Status.Conditions
}

func (m *ElfMachine) SetConditions(conditions []metav1.Condition) {
	m.Status.Conditions = conditions
}

func (m *ElfMachine) SetVM(uuid string) {
	m.Status.TaskRef = ""
	m.Status.VMRef = uuid
}

func (m *ElfMachine) HasVM() bool {
	return m.Status.VMRef != ""
}

func (m *ElfMachine) HasTask() bool {
	return m.Status.TaskRef != ""
}

func (m *ElfMachine) SetTask(taskID string) {
	m.Status.TaskRef = taskID
}

func (m *ElfMachine) IsFailed() bool {
	return capeconditions.IsTrue(m, FailedCondition)
}

// IsHotUpdating returns whether the machine is being hot updated.
func (m *ElfMachine) IsHotUpdating() bool {
	return capeconditions.IsFalse(m, ResourcesHotUpdatedCondition)
}

// IsResourcesUpToDate returns whether the machine resources are up to date.
func (m *ElfMachine) IsResourcesUpToDate() bool {
	specMemory := *resource.NewQuantity(m.Spec.MemoryMiB*1024*1024, resource.BinarySI)
	return m.Spec.DiskGiB == m.Status.Resources.Disk &&
		m.Spec.NumCPUs == m.Status.Resources.CPUCores &&
		specMemory.Equal(m.Status.Resources.Memory)
}

func (m *ElfMachine) SetVMDisconnectionTimestamp(timestamp *metav1.Time) {
	if m.Annotations == nil {
		m.Annotations = make(map[string]string)
	}

	if timestamp == nil {
		delete(m.Annotations, VMDisconnectionTimestampAnnotation)
	} else {
		m.Annotations[VMDisconnectionTimestampAnnotation] = timestamp.Format(time.RFC3339)
	}
}

func (m *ElfMachine) GetVMDisconnectionTimestamp() *metav1.Time {
	if m.Annotations == nil {
		return nil
	}

	if _, ok := m.Annotations[VMDisconnectionTimestampAnnotation]; ok {
		timestampAnnotation := m.Annotations[VMDisconnectionTimestampAnnotation]
		timestamp, err := time.Parse(time.RFC3339, timestampAnnotation)
		if err != nil {
			return nil
		}

		disconnectionTimestamp := metav1.NewTime(timestamp)

		return &disconnectionTimestamp
	}

	return nil
}

func (m *ElfMachine) SetVMFirstBootTimestamp(timestamp *metav1.Time) {
	annotations := m.GetAnnotations()
	if annotations == nil {
		annotations = map[string]string{}
	}
	m.Annotations[VMFirstBootTimestampAnnotation] = timestamp.Format(time.RFC3339)
	m.SetAnnotations(annotations)
}

func (m *ElfMachine) GetVMFirstBootTimestamp() *metav1.Time {
	if m.Annotations == nil {
		return nil
	}

	if _, ok := m.Annotations[VMFirstBootTimestampAnnotation]; ok {
		timestampAnnotation := m.Annotations[VMFirstBootTimestampAnnotation]
		timestamp, err := time.Parse(time.RFC3339, timestampAnnotation)
		if err != nil {
			return nil
		}

		firstBootTimestamp := metav1.NewTime(timestamp)

		return &firstBootTimestamp
	}

	return nil
}

func (m *ElfMachine) RequiresGPUDevices() bool {
	return m.RequiresPassThroughGPUDevices() || m.RequiresVGPUDevices()
}

func (m *ElfMachine) RequiresPassThroughGPUDevices() bool {
	return len(m.Spec.GPUDevices) > 0
}

func (m *ElfMachine) RequiresVGPUDevices() bool {
	return len(m.Spec.VGPUDevices) > 0
}

// GetNetworkDevicesRequiringIP returns a slice of NetworkDeviceSpec which requires DHCP IP or static IP.
func (m *ElfMachine) GetNetworkDevicesRequiringIP() []NetworkDeviceSpec {
	networkDevices := []NetworkDeviceSpec{}

	for index := range m.Spec.Network.Devices {
		if m.Spec.Network.Devices[index].NetworkType == NetworkTypeNone {
			continue
		}

		networkDevices = append(networkDevices, m.Spec.Network.Devices[index])
	}

	return networkDevices
}

// GetNetworkDevicesRequiringDHCP returns a slice of NetworkDeviceSpec which requires DHCP IP.
func (m *ElfMachine) GetNetworkDevicesRequiringDHCP() []NetworkDeviceSpec {
	networkDevices := []NetworkDeviceSpec{}

	for index := range m.Spec.Network.Devices {
		if m.Spec.Network.Devices[index].NetworkType == NetworkTypeIPV4DHCP {
			networkDevices = append(networkDevices, m.Spec.Network.Devices[index])
		}
	}

	return networkDevices
}

// IsMachineStaticIP returns true if the IP is the static IP for the Machine.
func (m *ElfMachine) IsMachineStaticIP(ip string) bool {
	for index := range m.Spec.Network.Devices {
		if m.Spec.Network.Devices[index].NetworkType != NetworkTypeIPV4 {
			continue
		}

		for _, staticIP := range m.Spec.Network.Devices[index].IPAddrs {
			if ip == staticIP {
				return true
			}
		}
	}

	return false
}

// GetLimitedNameservers returns a limited number of nameservers.
func (m *ElfMachine) GetLimitedNameservers(limit int) []string {
	var nameservers []string
	if len(m.Spec.Network.Nameservers) > 0 {
		nameservers = append(nameservers, m.Spec.Network.Nameservers...)
	}

	defaultRouteDeviceIndex := m.Spec.Network.GetDefaultRouteDeviceIndex()
	if defaultRouteDeviceIndex < len(m.Spec.Network.Devices) && len(m.Spec.Network.Devices[defaultRouteDeviceIndex].Nameservers) > 0 {
		nameservers = append(nameservers, m.Spec.Network.Devices[defaultRouteDeviceIndex].Nameservers...)
	}
	for i := range m.Spec.Network.Devices {
		if i != defaultRouteDeviceIndex && len(m.Spec.Network.Devices[i].Nameservers) > 0 {
			nameservers = append(nameservers, m.Spec.Network.Devices[i].Nameservers...)
		}
	}

	limitedNameservers := []string{}
	nameserverSet := sets.NewString()
	for i := range nameservers {
		nameserver := nameservers[i]
		if nameserverSet.Has(nameserver) {
			continue
		}

		limitedNameservers = append(limitedNameservers, nameserver)
		nameserverSet.Insert(nameserver)
	}

	count := limit
	if count > len(limitedNameservers) {
		count = len(limitedNameservers)
	}

	return limitedNameservers[:count]
}

//+kubebuilder:object:root=true

// ElfMachineList contains a list of ElfMachine.
type ElfMachineList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ElfMachine `json:"items"`
}
