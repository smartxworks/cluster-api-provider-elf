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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
)

const (
	// ClusterFinalizer allows ReconcileElfCluster to clean up ELF
	// resources associated with ElfCluster before removing it from the
	// API server.
	ClusterFinalizer = "elfcluster.infrastructure.cluster.x-k8s.io"

	// ElfClusterForceDeleteAnnotation means to skip the deletion of infrastructure resources in Tower (e.g. VM and labels)
	// when deleting an ElfCluster. This is useful when the Tower server or SMTX ELF cluster is disconnected.
	ElfClusterForceDeleteAnnotation = "cape.infrastructure.cluster.x-k8s.io/force-delete-cluster"
)

// ElfClusterSpec defines the desired state of ElfCluster.
type ElfClusterSpec struct {
	// Cluster is a unique identifier for a ELF cluster.
	Cluster string `json:"cluster,omitempty"`

	// StorageCluster defines the storage configuration used for VM disks.
	// If unset, the compute cluster's storage is used.
	// +optional
	StorageCluster StorageCluster `json:"storageCluster,omitempty,omitzero"`

	// ClusterType is the type of the ELF cluster.
	// If ClusterType is empty, it will be automatically set.
	// +kubebuilder:validation:Enum=Standard;Stretched
	// +optional
	ClusterType ElfClusterType `json:"clusterType,omitempty"`

	// Cloud is the Cloud connection configuration.
	Cloud Cloud `json:"cloud,omitempty"`

	// ControlPlaneEndpoint represents the endpoint used to communicate with the control plane.
	// +optional
	ControlPlaneEndpoint capiv1.APIEndpoint `json:"controlPlaneEndpoint,omitempty,omitzero"`

	// VMGracefulShutdown indicates the VMs in this ElfCluster should shutdown gracefully when deleting the VMs.
	// Default to false because sometimes the OS stuck when shutting down gracefully.
	// +optional
	VMGracefulShutdown bool `json:"vmGracefulShutdown,omitempty"`
}

// ElfClusterStatus defines the observed state of ElfCluster.
type ElfClusterStatus struct {
	// failureDomains is a list of failure domain objects synced from the infrastructure provider.
	// +optional
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=100
	FailureDomains []capiv1.FailureDomain `json:"failureDomains,omitempty"`

	// Conditions defines current service state of the ElfCluster.
	// +optional
	// +listType=map
	// +listMapKey=type
	// +kubebuilder:validation:MaxItems=32
	Conditions []metav1.Condition `json:"conditions,omitempty"`

	// Initialization reports when the infrastructure is fully provisioned.
	// +optional
	Initialization ElfClusterInitializationStatus `json:"initialization,omitempty,omitzero"`

	// Deprecated contains fields retained for v1beta1 down-conversion.
	// +optional
	Deprecated *ElfClusterDeprecatedStatus `json:"deprecated,omitempty,omitzero"`
}

// ElfClusterInitializationStatus reports observations of the ElfCluster initialization process.
// +kubebuilder:validation:MinProperties=1
type ElfClusterInitializationStatus struct {
	Provisioned *bool `json:"provisioned,omitempty"`
}

type ElfClusterDeprecatedStatus struct {
	V1Beta1 *ElfClusterV1Beta1DeprecatedStatus `json:"v1beta1,omitempty"`
}

type ElfClusterV1Beta1DeprecatedStatus struct {
	Conditions capiv1beta1.Conditions `json:"conditions,omitempty"`
}

//+kubebuilder:object:root=true
//+kubebuilder:storageversion
//+kubebuilder:subresource:status
//+kubebuilder:printcolumn:name="ControlPlaneEndpoint",type="string",JSONPath=".spec.controlPlaneEndpoint.host",description="API Endpoint"
//+kubebuilder:printcolumn:name="Paused",type="string",JSONPath=`.status.conditions[?(@.type=="Paused")].status`,description="Reconciliation paused",priority=10
//+kubebuilder:printcolumn:name="Provisioned",type="string",JSONPath=".status.initialization.provisioned",description="ElfCluster is provisioned"
//+kubebuilder:printcolumn:name="Age",type="date",JSONPath=".metadata.creationTimestamp",description="Time duration since creation of ElfCluster"

// ElfCluster is the Schema for the elfclusters API.
type ElfCluster struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ElfClusterSpec   `json:"spec,omitempty"`
	Status ElfClusterStatus `json:"status,omitempty"`
}

func (c *ElfCluster) IsStretched() bool {
	return c.Spec.ClusterType == ElfClusterTypeStretched
}

func (c *ElfCluster) GetConditions() []metav1.Condition {
	return c.Status.Conditions
}

func (c *ElfCluster) SetConditions(conditions []metav1.Condition) {
	c.Status.Conditions = conditions
}

func (c *ElfCluster) GetCloud() Cloud {
	return c.Spec.Cloud
}

func (c *ElfCluster) HasForceDeleteCluster() bool {
	if c.Annotations == nil {
		return false
	}
	_, ok := c.Annotations[ElfClusterForceDeleteAnnotation]
	return ok
}

//+kubebuilder:object:root=true

// ElfClusterList contains a list of ElfCluster.
type ElfClusterList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ElfCluster `json:"items"`
}
