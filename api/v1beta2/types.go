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
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	apitypes "k8s.io/apimachinery/pkg/types"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

// CloneMode is the type of clone operation used to clone a VM from a template.
type CloneMode string

const (
	// FullClone indicates a VM will have no relationship to the source of the
	// clone operation once the operation is complete. This is the safest clone
	// mode, but it is not the fastest.
	FullClone CloneMode = "FullClone"

	// FastClone means resulting VMs will be dependent upon the snapshot of
	// the source VM/template from which the VM was cloned. This is the fastest
	// clone mode.
	FastClone CloneMode = "FastClone"
)

// NetworkType is the VM network type.
type NetworkType string

// Network types.
const (
	NetworkTypeNone     NetworkType = "NONE"
	NetworkTypeIPV4     NetworkType = "IPV4"
	NetworkTypeIPV4DHCP NetworkType = "IPV4_DHCP"
)

// ElfClusterType is the type of the ELF cluster.
type ElfClusterType string

// ElfCluster types.
const (
	ElfClusterTypeStretched ElfClusterType = "Stretched"
	ElfClusterTypeStandard  ElfClusterType = "Standard"
)

func (t ElfClusterType) ToLower() string {
	return strings.ToLower(string(t))
}

// ElfClusterZoneType is the type of the zone.
type ElfClusterZoneType string

// ElfClusterZone types.
const (
	ElfClusterZoneTypePreferred ElfClusterZoneType = "Preferred"
	ElfClusterZoneTypeSecondary ElfClusterZoneType = "Secondary"
)

func (z ElfClusterZoneType) ToLower() string {
	return strings.ToLower(string(z))
}

// StorageCluster defines the target storage for VM disks.
// Exactly one of DatastoreID or StorageClusterID must be specified.
// +kubebuilder:validation:XValidation:rule="has(self.datastoreId) != has(self.storageClusterId)",message="exactly one of datastoreId or storageClusterId must be specified"
type StorageCluster struct {
	// DatastoreID is the ID of a VCFS datastore used for VM disks.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	// +optional
	DatastoreID string `json:"datastoreId,omitempty"`

	// StorageClusterID is the ID of a clustered storage resource used for VM disks.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	// +optional
	StorageClusterID string `json:"storageClusterId,omitempty"`
}

// Cloud defines the CloudTower connection used by an ElfCluster.
//
// The connection details are stored in the referenced Secret. Keeping the
// reference as the only API field prevents credentials from being duplicated
// in the infrastructure resource.
type Cloud struct {
	// SecretRef is the reference to the secret containing the CloudTower information.
	SecretRef *corev1.SecretReference `json:"secretRef,omitempty"`
}

func (c *Cloud) String() string {
	if c.SecretRef != nil {
		return fmt.Sprintf("%s/%s", c.SecretRef.Namespace, c.SecretRef.Name)
	}

	return ""
}

func (c *Cloud) SecretKey() apitypes.NamespacedName {
	if c.SecretRef == nil {
		return apitypes.NamespacedName{}
	}

	return apitypes.NamespacedName{Namespace: c.SecretRef.Namespace, Name: c.SecretRef.Name}
}

// TowerClientConfig is the connection information loaded from a CloudTower
// Secret. It is kept as an internal client configuration type; Cloud exposes
// only SecretRef in the v1beta2 API.
type TowerClientConfig struct {
	// Server is address of the tower server.
	Server string `json:"server,omitempty"`

	// Username is the name used to log into the tower server.
	Username string `json:"username,omitempty"`

	// Password is the password used to access the tower server.
	Password string `json:"password,omitempty"`

	// AuthMode is the authentication mode of tower server.
	// +kubebuilder:validation:Enum=LOCAL;LDAP
	AuthMode string `json:"authMode,omitempty"`

	// SkipTLSVerify indicates whether to skip verification for the SSL certificate of the tower server.
	SkipTLSVerify bool `json:"skipTLSVerify,omitempty"`
}

// ElfMachineTemplateResource describes the data needed to create an ElfMachine from a template.
type ElfMachineTemplateResource struct {
	// ObjectMeta contains metadata applied to machines created from this template.
	// +optional
	ObjectMeta capiv1.ObjectMeta `json:"metadata,omitempty,omitzero"`

	// Spec is the specification of the desired behavior of the machine.
	Spec ElfMachineSpec `json:"spec"`
}

// NetworkStatus provides information about one of a VM's networks.
type NetworkStatus struct {
	// Connected is a flag that indicates whether this network is currently
	// connected to the VM.
	Connected bool `json:"connected,omitempty"`

	// IPAddrs is one or more IP addresses reported by vm-tools.
	// +optional
	// +listType=atomic
	IPAddrs []string `json:"ipAddrs,omitempty"`

	// MACAddr is the MAC address of the network device.
	MACAddr string `json:"macAddr"`

	// Gateway is the gateway of the network device.
	Gateway string `json:"gateway,omitempty"`

	// SubnetMask is the subnet mask of the network device.
	SubnetMask string `json:"subnetMask,omitempty"`

	// NetworkName is the name of the network.
	// +optional
	NetworkName string `json:"networkName,omitempty"`
}

// NetworkSpec defines the virtual machine's network configuration.
type NetworkSpec struct {
	// Devices is the list of network devices used by the virtual machine.
	// +optional
	// +listType=atomic
	Devices []NetworkDeviceSpec `json:"devices,omitempty"`

	// Nameservers is a list of IPv4 and/or IPv6 addresses used as DNS
	// nameservers.
	// Please note that Linux allows only three nameservers (https://linux.die.net/man/5/resolv.conf).
	// +optional
	// +listType=atomic
	Nameservers []string `json:"nameservers,omitempty"`

	// PreferredAPIServeCIDR is the preferred CIDR for the Kubernetes API
	// server endpoint on this machine
	PreferredAPIServerCIDR string `json:"preferredAPIServerCidr,omitempty"`
}

func (n *NetworkSpec) RequiresStaticIPs() bool {
	for i := range len(n.Devices) {
		if n.Devices[i].NetworkType == NetworkTypeIPV4 && len(n.Devices[i].IPAddrs) == 0 {
			return true
		}
	}

	return false
}

func (n *NetworkSpec) GetDefaultRouteDeviceIndex() int {
	for i := range len(n.Devices) {
		if n.Devices[i].DefaultRoute {
			return i
		}
	}

	return 0
}

// NetworkDeviceSpec defines the network configuration for a virtual machine's
// network device.
type NetworkDeviceSpec struct {
	// +kubebuilder:validation:Enum=NONE;IPV4;IPV4_DHCP
	NetworkType NetworkType `json:"networkType"`

	// Vlan is the virtual LAN used by the virtual machine.
	Vlan string `json:"vlan,omitempty"`

	// IPAddrs is a list of one or more IPv4 and/or IPv6 addresses to assign
	// to this device.
	// Required when DHCP4 and DHCP6 are both false.
	// +optional
	// +listType=atomic
	IPAddrs []string `json:"ipAddrs,omitempty"`

	// Netmask is the subnet mask used by this device.
	// Required when DHCP4 is false.
	// +optional
	Netmask string `json:"netmask,omitempty"`

	// MACAddr is the MAC address used by this device.
	// It is generally a good idea to omit this field and allow a MAC address
	// to be generated.
	// +optional
	MACAddr string `json:"macAddr,omitempty"`

	// Required when DHCP4 is false.
	// +optional
	// +listType=atomic
	Routes []NetworkDeviceRouteSpec `json:"routes,omitempty"`

	// AddressesFromPools is a list of IPAddressPools that should be assigned
	// to IPAddressClaims.
	// +optional
	// +listType=atomic
	AddressesFromPools []corev1.TypedLocalObjectReference `json:"addressesFromPools,omitempty"`

	// DefaultRoute indicates whether this network device should be used for
	// the virtual machine's default route.
	// When true, the gateway from this device will be used as the default route.
	// Only one device should typically be set to true.
	// +optional
	DefaultRoute bool `json:"defaultRoute,omitempty"`

	// Nameservers is a list of IPv4 and/or IPv6 addresses used as DNS
	// nameservers.
	// Please note that Linux allows only three nameservers (https://linux.die.net/man/5/resolv.conf).
	// +optional
	// +listType=atomic
	Nameservers []string `json:"nameservers,omitempty"`
}

func (d *NetworkDeviceSpec) HasNetworkType() bool {
	return d.NetworkType != "" && d.NetworkType != NetworkTypeNone
}

// NetworkDeviceRouteSpec defines the network configuration for a virtual machine's
// network device route.
type NetworkDeviceRouteSpec struct {
	// Gateway is the IPv4 gateway used by this route.
	Gateway string `json:"gateway,omitempty"`

	// Netmask is the subnet mask used by this route.
	Netmask string `json:"netmask,omitempty"`

	// Network is the route network address.
	Network string `json:"network,omitempty"`
}

// GPUPassthroughDeviceSpec defines virtual machine's GPU configuration.
type GPUPassthroughDeviceSpec struct {
	// Model is the model name of a physical GPU, e.g. 'A16'.
	// +kubebuilder:validation:MinLength=1
	Model string `json:"model,omitempty"`

	// Count is the number of GPU. Defaults to 1.
	// +optional
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=1
	Count int32 `json:"count,omitempty"`
}

// VGPUDeviceSpec defines virtual machine's VGPU configuration.
type VGPUDeviceSpec struct {
	// Type is the type name of a virtual GPU, e.g. 'NVIDIA A16-16A'.
	// +kubebuilder:validation:Required
	// +kubebuilder:validation:MinLength=1
	Type string `json:"type,omitempty"`

	// Count is the number of vGPU. Defaults to 1.
	// +optional
	// +kubebuilder:default=1
	// +kubebuilder:validation:Minimum=1
	Count int32 `json:"count,omitempty"`
}

// GPUStatus provides information about one of a VM's GPU device.
type GPUStatus struct {
	GPUID string `json:"gpuId,omitempty"`
	Name  string `json:"name,omitempty"`
}

// ResourcesStatus records the resources allocated to the virtual machine.
type ResourcesStatus struct {
	Disk int32 `json:"disk,omitempty"`
	// CPUCores is the total number of CPU cores allocated for the virtual machine.
	CPUCores int32 `json:"cpu,omitempty"`
	// Memory is the total number of memory in MiB allocated for the virtual machine.
	Memory resource.Quantity `json:"memory,omitempty"`
}

// ZoneStatus is the status of a zone.
type ZoneStatus struct {
	// ZoneID is the ID of the zone.
	ZoneID string `json:"zoneId,omitempty"`

	// Type is the type of the zone.
	// +kubebuilder:validation:Enum=Preferred;Secondary
	Type ElfClusterZoneType `json:"type,omitempty"`
}

// String returns a string representation of this ZoneStatus.
func (z *ZoneStatus) String() string {
	return fmt.Sprintf("%s:%s", z.ZoneID, z.Type)
}

func (z *ZoneStatus) Equal(other *ZoneStatus) bool {
	return z.ZoneID == other.ZoneID && z.Type == other.Type
}

// IsZero returns true if both ZoneID and Type are zero values.
func (z *ZoneStatus) IsZero() bool {
	return z.ZoneID == "" && z.Type == ""
}

// ComputeClusterStatus is the status of a compute cluster.
type ComputeClusterStatus struct {
	// ClusterID is the ID of the compute cluster.
	ClusterID string `json:"clusterId,omitempty"`

	// Name is the name of the compute cluster.
	Name string `json:"name,omitempty"`
}

// StorageClusterStatus is the status of a storage cluster.
type StorageClusterStatus struct {
	// ClusterID is the ID of the storage cluster.
	ClusterID string `json:"clusterId,omitempty"`

	// Name is the name of the storage cluster.
	Name string `json:"name,omitempty"`
}

// String returns a string representation of this StorageClusterStatus.
func (sc *StorageClusterStatus) String() string {
	return fmt.Sprintf("%s:%s", sc.ClusterID, sc.Name)
}

func (sc *StorageClusterStatus) Equal(other *StorageClusterStatus) bool {
	return sc.ClusterID == other.ClusterID && sc.Name == other.Name
}

// DataStoreStatus is the status of a datastore.
type DataStoreStatus struct {
	// DataStoreID is the ID of the datastore.
	DataStoreID string `json:"dataStoreId,omitempty"`

	// Name is the name of the datastore.
	Name string `json:"name,omitempty"`
}

// String returns a string representation of this DataStoreStatus.
func (ds *DataStoreStatus) String() string {
	return fmt.Sprintf("%s:%s", ds.DataStoreID, ds.Name)
}

func (ds *DataStoreStatus) Equal(other *DataStoreStatus) bool {
	return ds.DataStoreID == other.DataStoreID && ds.Name == other.Name
}

// String returns a string representation of this ComputeClusterStatus.
func (cc *ComputeClusterStatus) String() string {
	return fmt.Sprintf("%s:%s", cc.ClusterID, cc.Name)
}

func (cc *ComputeClusterStatus) Equal(other *ComputeClusterStatus) bool {
	return cc.ClusterID == other.ClusterID && cc.Name == other.Name
}

//+kubebuilder:object:generate=false

// PatchStringValue is for patching resources.
type PatchStringValue struct {
	Op    string      `json:"op"`
	Path  string      `json:"path"`
	Value interface{} `json:"value"`
}

// CloudFailureDomain contains data to identify and configure a failure domain.
type CloudFailureDomain struct {
	// computeCluster as the failure domain
	// +kubebuilder:validation:MinLength=1
	ComputeCluster string `json:"computeCluster,omitempty"`

	// Network is the network configuration.
	// +optional
	Network NetworkSpec `json:"network,omitempty"`

	// HostNamePrefix is the prefix of the hostname for nodes in this failure domain.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=57
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9](?:[-A-Za-z0-9]*[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[-A-Za-z0-9]*[A-Za-z0-9])?)*$`
	// +optional
	HostNamePrefix string `json:"hostNamePrefix,omitempty"`
}
