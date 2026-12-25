package v1beta1

import (
	"encoding/json"
	"sort"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/controller-runtime/pkg/conversion"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
)

func convertJSON(src, dst interface{}, drop ...string) error {
	var dstGVK schema.GroupVersionKind
	if dstObject, ok := dst.(runtime.Object); ok {
		dstGVK = dstObject.GetObjectKind().GroupVersionKind()
	}

	b, err := json.Marshal(src)
	if err != nil {
		return err
	}
	if len(drop) > 0 {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(b, &raw); err != nil {
			return err
		}
		for _, key := range drop {
			delete(raw, key)
		}
		b, err = json.Marshal(raw)
		if err != nil {
			return err
		}
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return err
	}
	if dstObject, ok := dst.(runtime.Object); ok && !dstGVK.Empty() {
		dstObject.GetObjectKind().SetGroupVersionKind(dstGVK)
	}
	return nil
}

func (src *ElfCluster) ConvertTo(dstRaw conversion.Hub) error {
	dst := dstRaw.(*capev1.ElfCluster)
	if err := convertJSON(src, dst, "status", "spec"); err != nil {
		return err
	}
	var cloud capev1.Cloud
	if err := convertJSON(src.Spec.Tower, &cloud); err != nil {
		return err
	}
	dst.Spec = capev1.ElfClusterSpec{Cluster: src.Spec.Cluster, StorageCluster: capev1.StorageCluster(src.Spec.StorageCluster), ClusterType: capev1.ElfClusterType(src.Spec.ClusterType), Cloud: cloud, VMGracefulShutdown: src.Spec.VMGracefulShutdown}
	dst.Spec.ControlPlaneEndpoint = capiv1.APIEndpoint{Host: src.Spec.ControlPlaneEndpoint.Host, Port: src.Spec.ControlPlaneEndpoint.Port}
	if src.Status.Conditions != nil {
		dst.Status.Deprecated = &capev1.ElfClusterDeprecatedStatus{
			V1Beta1: &capev1.ElfClusterV1Beta1DeprecatedStatus{Conditions: src.Status.Conditions},
		}
	}
	restored := &capev1.ElfCluster{}
	ok, err := utilconversion.UnmarshalData(dst, restored)
	if err != nil {
		return err
	}
	capiv1.Convert_bool_To_Pointer_bool(src.Status.Ready, ok, restored.Status.Initialization.Provisioned, &dst.Status.Initialization.Provisioned)
	if src.Status.V1Beta2 != nil {
		dst.Status.Conditions = src.Status.V1Beta2.Conditions
	} else if ok {
		dst.Status.Conditions = restored.Status.Conditions
	}
	for _, name := range sortedFailureDomains(src.Status.FailureDomains) {
		fd := src.Status.FailureDomains[name]
		controlPlane := fd.ControlPlane
		dst.Status.FailureDomains = append(dst.Status.FailureDomains, capiv1.FailureDomain{Name: name, ControlPlane: &controlPlane, Attributes: fd.Attributes})
	}
	return nil
}

func (dst *ElfCluster) ConvertFrom(srcRaw conversion.Hub) error {
	src := srcRaw.(*capev1.ElfCluster)
	if err := convertJSON(src, dst, "status", "spec"); err != nil {
		return err
	}
	var tower Tower
	if err := convertJSON(src.Spec.Cloud, &tower); err != nil {
		return err
	}
	dst.Spec = ElfClusterSpec{Cluster: src.Spec.Cluster, StorageCluster: StorageCluster(src.Spec.StorageCluster), ClusterType: ElfClusterType(src.Spec.ClusterType), Tower: tower, VMGracefulShutdown: src.Spec.VMGracefulShutdown, ControlPlaneEndpoint: capiv1beta1.APIEndpoint{Host: src.Spec.ControlPlaneEndpoint.Host, Port: src.Spec.ControlPlaneEndpoint.Port}}
	if src.Status.Deprecated != nil && src.Status.Deprecated.V1Beta1 != nil {
		dst.Status.Conditions = src.Status.Deprecated.V1Beta1.Conditions
	}
	if src.Status.Conditions != nil {
		dst.Status.V1Beta2 = &ElfClusterV1Beta2Status{Conditions: src.Status.Conditions}
	}
	if src.Status.Initialization.Provisioned != nil {
		dst.Status.Ready = *src.Status.Initialization.Provisioned
	}
	for _, fd := range src.Status.FailureDomains {
		if dst.Status.FailureDomains == nil {
			dst.Status.FailureDomains = make(capiv1beta1.FailureDomains)
		}
		dst.Status.FailureDomains[fd.Name] = capiv1beta1.FailureDomainSpec{ControlPlane: fd.ControlPlane != nil && *fd.ControlPlane, Attributes: fd.Attributes}
	}
	return utilconversion.MarshalData(src, dst)
}

func (src *ElfMachine) ConvertTo(dstRaw conversion.Hub) error {
	dst := dstRaw.(*capev1.ElfMachine)
	if err := convertJSON(src, dst, "status", "spec"); err != nil {
		return err
	}
	dst.Spec = capev1.ElfMachineSpec{ProviderID: valueOrEmpty(src.Spec.ProviderID), FailureDomain: valueOrEmpty(src.Spec.FailureDomain)}
	b, err := json.Marshal(src.Spec)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &dst.Spec); err != nil {
		return err
	}
	dst.Spec.ProviderID, dst.Spec.FailureDomain = valueOrEmpty(src.Spec.ProviderID), valueOrEmpty(src.Spec.FailureDomain)
	b, err = json.Marshal(src.Status)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &dst.Status); err != nil {
		return err
	}
	dst.Status.Conditions = nil
	if src.Status.Conditions != nil || src.Status.FailureReason != nil || src.Status.FailureMessage != nil {
		dst.Status.Deprecated = &capev1.ElfMachineDeprecatedStatus{V1Beta1: &capev1.ElfMachineV1Beta1DeprecatedStatus{
			Conditions:     src.Status.Conditions,
			FailureReason:  src.Status.FailureReason,
			FailureMessage: src.Status.FailureMessage,
		}}
	}
	restored := &capev1.ElfMachine{}
	ok, err := utilconversion.UnmarshalData(dst, restored)
	if err != nil {
		return err
	}
	capiv1.Convert_bool_To_Pointer_bool(src.Status.Ready, ok, restored.Status.Initialization.InfrastructureProvisioned, &dst.Status.Initialization.InfrastructureProvisioned)
	dst.Status.FailureDomain = restored.Status.FailureDomain
	if src.Status.V1Beta2 != nil {
		dst.Status.Conditions = src.Status.V1Beta2.Conditions
	} else if ok {
		dst.Status.Conditions = restored.Status.Conditions
	}
	return nil
}

func (dst *ElfMachine) ConvertFrom(srcRaw conversion.Hub) error {
	src := srcRaw.(*capev1.ElfMachine)
	if err := convertJSON(src, dst, "status", "spec"); err != nil {
		return err
	}
	b, err := json.Marshal(src.Spec)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &dst.Spec); err != nil {
		return err
	}
	dst.Spec.ProviderID = stringPtr(src.Spec.ProviderID)
	dst.Spec.FailureDomain = stringPtr(src.Spec.FailureDomain)
	b, err = json.Marshal(src.Status)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &dst.Status); err != nil {
		return err
	}
	if src.Status.Deprecated != nil && src.Status.Deprecated.V1Beta1 != nil {
		dst.Status.Conditions = src.Status.Deprecated.V1Beta1.Conditions
		dst.Status.FailureReason = src.Status.Deprecated.V1Beta1.FailureReason
		dst.Status.FailureMessage = src.Status.Deprecated.V1Beta1.FailureMessage
	}
	if src.Status.Conditions != nil {
		dst.Status.V1Beta2 = &ElfMachineV1Beta2Status{Conditions: src.Status.Conditions}
	}
	if src.Status.Initialization.InfrastructureProvisioned != nil {
		dst.Status.Ready = *src.Status.Initialization.InfrastructureProvisioned
	}
	return utilconversion.MarshalData(src, dst)
}

func valueOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
func stringPtr(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func sortedFailureDomains(domains capiv1beta1.FailureDomains) []string {
	keys := make([]string, 0, len(domains))
	for key := range domains {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (src *ElfMachineTemplate) ConvertTo(dstRaw conversion.Hub) error {
	dst := dstRaw.(*capev1.ElfMachineTemplate)
	if err := convertJSON(src, dst); err != nil {
		return err
	}
	restored := &capev1.ElfMachineTemplate{}
	if _, err := utilconversion.UnmarshalData(dst, restored); err != nil {
		return err
	}
	dst.Spec.Template.ObjectMeta = restored.Spec.Template.ObjectMeta
	return nil
}

func (dst *ElfMachineTemplate) ConvertFrom(srcRaw conversion.Hub) error {
	src := srcRaw.(*capev1.ElfMachineTemplate)
	if err := convertJSON(src, dst); err != nil {
		return err
	}
	metadata := src.Spec.Template.ObjectMeta
	if len(metadata.Labels) == 0 && len(metadata.Annotations) == 0 {
		return nil
	}
	preserved := &capev1.ElfMachineTemplate{}
	preserved.Spec.Template.ObjectMeta = metadata
	return utilconversion.MarshalData(preserved, dst)
}

func (src *ElfClusterList) ConvertTo(dstRaw conversion.Hub) error {
	dst := dstRaw.(*capev1.ElfClusterList)
	src.ListMeta.DeepCopyInto(&dst.ListMeta)
	dst.Items = make([]capev1.ElfCluster, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&dst.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *ElfClusterList) ConvertFrom(srcRaw conversion.Hub) error {
	src := srcRaw.(*capev1.ElfClusterList)
	src.ListMeta.DeepCopyInto(&dst.ListMeta)
	dst.Items = make([]ElfCluster, len(src.Items))
	for i := range src.Items {
		if err := dst.Items[i].ConvertFrom(&src.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *ElfMachineList) ConvertTo(dstRaw conversion.Hub) error {
	dst := dstRaw.(*capev1.ElfMachineList)
	src.ListMeta.DeepCopyInto(&dst.ListMeta)
	dst.Items = make([]capev1.ElfMachine, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&dst.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *ElfMachineList) ConvertFrom(srcRaw conversion.Hub) error {
	src := srcRaw.(*capev1.ElfMachineList)
	src.ListMeta.DeepCopyInto(&dst.ListMeta)
	dst.Items = make([]ElfMachine, len(src.Items))
	for i := range src.Items {
		if err := dst.Items[i].ConvertFrom(&src.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (src *ElfMachineTemplateList) ConvertTo(dstRaw conversion.Hub) error {
	dst := dstRaw.(*capev1.ElfMachineTemplateList)
	src.ListMeta.DeepCopyInto(&dst.ListMeta)
	dst.Items = make([]capev1.ElfMachineTemplate, len(src.Items))
	for i := range src.Items {
		if err := src.Items[i].ConvertTo(&dst.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

func (dst *ElfMachineTemplateList) ConvertFrom(srcRaw conversion.Hub) error {
	src := srcRaw.(*capev1.ElfMachineTemplateList)
	src.ListMeta.DeepCopyInto(&dst.ListMeta)
	dst.Items = make([]ElfMachineTemplate, len(src.Items))
	for i := range src.Items {
		if err := dst.Items[i].ConvertFrom(&src.Items[i]); err != nil {
			return err
		}
	}
	return nil
}

var _ conversion.Convertible = (*ElfCluster)(nil)
var _ conversion.Convertible = (*ElfMachine)(nil)
var _ conversion.Convertible = (*ElfMachineTemplate)(nil)
