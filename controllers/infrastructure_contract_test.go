/*
Copyright 2026.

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
	"fmt"
	"testing"

	"github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apitypes "k8s.io/apimachinery/pkg/types"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	"github.com/smartxworks/cluster-api-provider-elf/test/fake"
)

func TestElfMachineAddressLimit(t *testing.T) {
	g := gomega.NewWithT(t)
	m := fake.NewElfMachine(nil)
	m.Spec.Template = "ubuntu"
	m.Annotations[capiv1.PausedAnnotation] = ""
	g.Expect(testEnv.Create(t.Context(), m)).To(gomega.Succeed())
	t.Cleanup(func() { g.Expect(testEnv.Delete(ctx, m)).To(gomega.Succeed()) })
	for i := range 256 {
		m.Status.Addresses = append(m.Status.Addresses, capiv1.MachineAddress{Type: capiv1.MachineInternalIP, Address: fmt.Sprintf("2001:db8::%x", i)})
	}
	g.Expect(testEnv.Status().Update(t.Context(), m, client.DryRunAll)).To(gomega.Succeed())
	m.Status.Addresses = append(m.Status.Addresses, capiv1.MachineAddress{Type: capiv1.MachineInternalIP, Address: "2001:db8::100"})
	err := testEnv.Status().Update(t.Context(), m, client.DryRunAll)
	g.Expect(apierrors.IsInvalid(err)).To(gomega.BeTrue(), "expected 257 addresses to be rejected, got %v", err)
}

func TestFailureDomainLimits(t *testing.T) {
	t.Run("ElfCluster", func(t *testing.T) {
		g := gomega.NewWithT(t)
		cluster := createPausedElfCluster(t)

		domains := make([]capiv1.FailureDomain, 101)
		for i := range domains {
			domains[i].Name = fmt.Sprintf("zone-%d", i)
		}
		cluster.Status.FailureDomains = domains[:100]
		g.Expect(testEnv.Status().Update(t.Context(), cluster, client.DryRunAll)).To(gomega.Succeed())
		cluster.Status.FailureDomains = domains
		err := testEnv.Status().Update(t.Context(), cluster, client.DryRunAll)
		g.Expect(apierrors.IsInvalid(err)).To(gomega.BeTrue(), "expected 101 failure domains to be rejected, got %v", err)
	})

	domains := make([]capev1.CloudFailureDomain, 101)
	for i := range domains {
		domains[i].ComputeCluster = fmt.Sprintf("zone-%d", i)
	}
	machine := fake.NewElfMachine(nil)
	machine.Spec.Template = "ubuntu"
	machine.Spec.FailureDomains = domains[:100]
	oversizedMachine := machine.DeepCopy()
	oversizedMachine.Spec.FailureDomains = domains

	template := &capev1.ElfMachineTemplate{}
	template.Name = machine.Name
	template.Namespace = machine.Namespace
	template.Spec.Template.Spec = machine.Spec
	oversizedTemplate := template.DeepCopy()
	oversizedTemplate.Spec.Template.Spec.FailureDomains = domains

	for _, tt := range []struct {
		name      string
		valid     client.Object
		oversized client.Object
	}{
		{name: "ElfMachine", valid: machine, oversized: oversizedMachine},
		{name: "ElfMachineTemplate", valid: template, oversized: oversizedTemplate},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := gomega.NewWithT(t)
			g.Expect(testEnv.Create(t.Context(), tt.valid, client.DryRunAll)).To(gomega.Succeed())
			err := testEnv.Create(t.Context(), tt.oversized, client.DryRunAll)
			g.Expect(apierrors.IsInvalid(err)).To(gomega.BeTrue(), "expected 101 failure domains to be rejected, got %v", err)
		})
	}
}

func TestElfMachineTemplateRequiredFields(t *testing.T) {
	g := gomega.NewWithT(t)
	m := fake.NewElfMachine(nil)
	m.Spec.Template = "ubuntu"
	m.Spec.Network = capev1.NetworkSpec{}
	template := &capev1.ElfMachineTemplate{}
	template.Name = m.Name
	template.Namespace = m.Namespace
	template.Spec.Template.Spec = m.Spec
	g.Expect(testEnv.Create(t.Context(), template)).To(gomega.Succeed())
	t.Cleanup(func() { g.Expect(testEnv.Delete(ctx, template)).To(gomega.Succeed()) })
	for _, patch := range []string{`{"spec":null}`, `{"spec":{"template":null}}`, `{"spec":{"template":{"spec":null}}}`} {
		err := testEnv.Patch(t.Context(), template.DeepCopy(), client.RawPatch(apitypes.MergePatchType, []byte(patch)), client.DryRunAll)
		g.Expect(apierrors.IsInvalid(err)).To(gomega.BeTrue(), "expected %s to be rejected, got %v", patch, err)
	}
}
