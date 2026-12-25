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

package v1beta1

import (
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/sets"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capierrors "sigs.k8s.io/cluster-api/api/deprecated/errors"
	conditionsv1beta1 "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"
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
	ProviderID *string `json:"providerID,omitempty"`

	// FailureDomain is the failure domain unique identifier this Machine should be attached to, as defined in Cluster API.
	// For this infrastructure provider, the name is equivalent to the name of the ElfDeploymentZone.
	FailureDomain *string `json:"failureDomain,omitempty"`

	// FailureDomains is a list of failure domain objects.
	FailureDomains []CloudFailureDomain `json:"failureDomains,omitempty"`

	// HostNamePrefix is the prefix of the hostname for nodes in this machine.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=57
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9](?:[-A-Za-z0-9]*[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[-A-Za-z0-9]*[A-Za-z0-9])?)*$`
	// +optional
	HostNamePrefix string `json:"hostNamePrefix,omitempty"`

	// Template is the name or ID of the template used to clone new machines.
	Template string `json:"template"`

	// OSType is the operation system type of the virtual machine.
	// +kubebuilder:validation:Enum=LINUX;WINDOWS
	// +kubebuilder:default=LINUX
	// +optional
	OSType string `json:"osType,omitempty"`

	// Network is the network configuration for this machine's VM.
	// +optional
	Network NetworkSpec `json:"network,omitempty"`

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
	GPUDevices []GPUPassthroughDeviceSpec `json:"gpuDevices,omitempty"`

	// VGPUDevices is the list of virtual GPUs used by the virtual machine.
	// +optional
	VGPUDevices []VGPUDeviceSpec `json:"vgpuDevices,omitempty"`

	// +optional
	HA bool `json:"ha,omitempty"`

	// +kubebuilder:validation:Enum=LOW;MEDIUM;HIGH
	// Defaults to MEDIUM.
	// +optional
	HAPriority string `json:"haPriority,omitempty"`

	// +optional
	CloneMode CloneMode `json:"cloneMode,omitempty"`

	// Host is a unique identifier for a ELF host.
	// Required when cloneMode is FullClone.
	// Defaults to AUTO_SCHEDULE.
	// +optional
	Host string `json:"host,omitempty"`
}

// ElfMachineStatus defines the observed state of ElfMachine.
type ElfMachineStatus struct {
	// Ready is true when the provider resource is ready.
	// +optional
	Ready bool `json:"ready"`

	// Conditions defines current service state of the ElfMachine.
	// +optional
	Conditions capiv1beta1.Conditions `json:"conditions,omitempty"`

	// V1Beta2 contains fields introduced in the v1beta2 API.
	// +optional
	V1Beta2 *ElfMachineV1Beta2Status `json:"v1beta2,omitempty"`

	// Addresses contains the Elf instance associated addresses.
	Addresses []capiv1beta1.MachineAddress `json:"addresses,omitempty"`

	// Network returns the network status for each of the machine's configured
	// network interfaces.
	// +optional
	Network []NetworkStatus `json:"network,omitempty"`

	// GPUDevices returns the GPU devices status for each of the machine's configured
	// GPU devices.
	// +optional
	GPUDevices []GPUStatus `json:"gpuDevices,omitempty"`

	// Resources records the resources allocated for the machine.
	// +optional
	Resources ResourcesStatus `json:"resources,omitempty"`

	// FailureReason will be set in the event that there is a terminal problem
	// reconciling the Machine and will contain a succinct value suitable
	// for machine interpretation.
	//
	// This field should not be set for transitive errors that a controller
	// faces that are expected to be fixed automatically over
	// time (like service outages), but instead indicate that something is
	// fundamentally wrong with the Machine's spec or the configuration of
	// the controller, and that manual intervention is required. Examples
	// of terminal errors would be invalid combinations of settings in the
	// spec, values that are unsupported by the controller, or the
	// responsible controller itself being critically misconfigured.
	//
	// Any transient errors that occur during the reconciliation of Machines
	// can be added as events to the Machine object and/or logged in the
	// controller's output.
	// +optional
	FailureReason *capierrors.MachineStatusError `json:"failureReason,omitempty"`

	// FailureMessage will be set in the event that there is a terminal problem
	// reconciling the Machine and will contain a more verbose string suitable
	// for logging and human consumption.
	//
	// This field should not be set for transitive errors that a controller
	// faces that are expected to be fixed automatically over
	// time (like service outages), but instead indicate that something is
	// fundamentally wrong with the Machine's spec or the configuration of
	// the controller, and that manual intervention is required. Examples
	// of terminal errors would be invalid combinations of settings in the
	// spec, values that are unsupported by the controller, or the
	// responsible controller itself being critically misconfigured.
	//
	// Any transient errors that occur during the reconciliation of Machines
	// can be added as events to the Machine object and/or logged in the
	// controller's output.
	// +optional
	FailureMessage *string `json:"failureMessage,omitempty"`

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
	Zone ZoneStatus `json:"zone,omitempty"`

	// ComputeCluster is the status of the compute cluster.
	// +optional
	ComputeCluster ComputeClusterStatus `json:"computeCluster,omitempty"`

	// StorageCluster is the status of the storage cluster used by the VM.
	// +optional
	StorageCluster StorageClusterStatus `json:"storageCluster,omitempty"`

	// DataStore is the status of the datastore used by the VM.
	// +optional
	DataStore DataStoreStatus `json:"dataStore,omitempty"`
}

// ElfMachineV1Beta2Status contains fields introduced in the v1beta2 API.
type ElfMachineV1Beta2Status struct {
	// Conditions defines current service state of the ElfMachine.
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

//+kubebuilder:object:root=true
//+kubebuilder:subresource:status
//+kubebuilder:printcolumn:name="Ready",type="string",JSONPath=".status.ready",description="ElfMachine ready status"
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

func (m *ElfMachine) GetConditions() capiv1beta1.Conditions {
	return m.Status.Conditions
}

func (m *ElfMachine) SetConditions(conditions capiv1beta1.Conditions) {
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
	return m.Status.FailureReason != nil || m.Status.FailureMessage != nil
}

// IsHotUpdating returns whether the machine is being hot updated.
func (m *ElfMachine) IsHotUpdating() bool {
	if conditionsv1beta1.Has(m, ResourcesHotUpdatedCondition) &&
		conditionsv1beta1.IsFalse(m, ResourcesHotUpdatedCondition) {
		return true
	}

	return false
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

func init() {
	SchemeBuilder.Register(&ElfMachine{}, &ElfMachineList{})
}
