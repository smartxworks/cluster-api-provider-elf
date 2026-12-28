package v1beta2

import "sigs.k8s.io/controller-runtime/pkg/conversion"

// Hub marks v1beta2 as the conversion hub and storage representation.
func (*ElfCluster) Hub()             {}
func (*ElfMachine) Hub()             {}
func (*ElfMachineTemplate) Hub()     {}
func (*ElfClusterList) Hub()         {}
func (*ElfMachineList) Hub()         {}
func (*ElfMachineTemplateList) Hub() {}

var _ conversion.Hub = (*ElfCluster)(nil)
var _ conversion.Hub = (*ElfMachine)(nil)
var _ conversion.Hub = (*ElfMachineTemplate)(nil)
