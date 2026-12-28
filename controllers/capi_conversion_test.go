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
	"testing"

	"github.com/onsi/gomega"
	"k8s.io/utils/ptr"
	controlplanev1beta1 "sigs.k8s.io/cluster-api/api/controlplane/kubeadm/v1beta1"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	capev1beta1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta1"
	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	"github.com/smartxworks/cluster-api-provider-elf/test/fake"
)

func TestCAPIV1Beta1Conversion(t *testing.T) {
	t.Run("Cluster preserves infrastructure references across versions", func(t *testing.T) {
		g := gomega.NewWithT(t)
		_, cluster := fake.NewClusterObjects()
		cluster.Spec.Paused = ptr.To(true)
		g.Expect(testEnv.Create(t.Context(), cluster)).To(gomega.Succeed())
		t.Cleanup(func() {
			g.Expect(testEnv.Delete(ctx, cluster)).To(gomega.Succeed())
		})

		legacy := &capiv1beta1.Cluster{}
		g.Expect(testEnv.GetAPIReader().Get(t.Context(), client.ObjectKeyFromObject(cluster), legacy)).To(gomega.Succeed())
		g.Expect(legacy.Spec.InfrastructureRef).NotTo(gomega.BeNil())
		g.Expect(legacy.Spec.InfrastructureRef.APIVersion).To(gomega.Equal(capev1.GroupVersion.String()))
		g.Expect(legacy.Spec.InfrastructureRef.Name).To(gomega.Equal(cluster.Spec.InfrastructureRef.Name))

		patch := client.MergeFrom(legacy.DeepCopy())
		legacy.Spec.ControlPlaneEndpoint = capiv1beta1.APIEndpoint{Host: "192.0.2.1", Port: 6443}
		g.Expect(testEnv.Patch(t.Context(), legacy, patch)).To(gomega.Succeed())
		g.Expect(testEnv.GetAPIReader().Get(t.Context(), client.ObjectKeyFromObject(cluster), cluster)).To(gomega.Succeed())
		g.Expect(cluster.Spec.ControlPlaneEndpoint.Host).To(gomega.Equal("192.0.2.1"))
		g.Expect(cluster.Spec.InfrastructureRef.APIGroup).To(gomega.Equal(capev1beta1.GroupVersion.Group))
	})

	t.Run("KubeadmControlPlane preserves template references across versions", func(t *testing.T) {
		g := gomega.NewWithT(t)
		kcp := fake.NewKCP()
		kcp.Spec.Version = "v1.36.0"
		kcp.Spec.Replicas = ptr.To[int32](1)
		kcp.Spec.MachineTemplate.Spec.InfrastructureRef = capiv1.ContractVersionedObjectReference{
			APIGroup: capev1beta1.GroupVersion.Group,
			Kind:     "ElfMachineTemplate",
			Name:     "conversion-test-template",
		}
		g.Expect(testEnv.Create(t.Context(), kcp)).To(gomega.Succeed())
		t.Cleanup(func() {
			g.Expect(testEnv.Delete(ctx, kcp)).To(gomega.Succeed())
		})

		legacy := &controlplanev1beta1.KubeadmControlPlane{}
		g.Expect(testEnv.GetAPIReader().Get(t.Context(), client.ObjectKeyFromObject(kcp), legacy)).To(gomega.Succeed())
		g.Expect(legacy.Spec.MachineTemplate.InfrastructureRef.APIVersion).To(gomega.Equal(capev1.GroupVersion.String()))
		g.Expect(legacy.Spec.MachineTemplate.InfrastructureRef.Name).To(gomega.Equal(kcp.Spec.MachineTemplate.Spec.InfrastructureRef.Name))

		patch := client.MergeFrom(legacy.DeepCopy())
		legacy.Spec.Replicas = ptr.To[int32](3)
		g.Expect(testEnv.Patch(t.Context(), legacy, patch)).To(gomega.Succeed())
		g.Expect(testEnv.GetAPIReader().Get(t.Context(), client.ObjectKeyFromObject(kcp), kcp)).To(gomega.Succeed())
		g.Expect(kcp.Spec.Replicas).To(gomega.HaveValue(gomega.Equal(int32(3))))
		g.Expect(kcp.Spec.MachineTemplate.Spec.InfrastructureRef.APIGroup).To(gomega.Equal(capev1beta1.GroupVersion.Group))
	})
}

func TestElfClusterV1Beta1StatusUpdate(t *testing.T) {
	g := gomega.NewWithT(t)
	cluster, _ := fake.NewClusterObjects()
	cluster.Annotations = map[string]string{capiv1.PausedAnnotation: ""}
	g.Expect(testEnv.Create(t.Context(), cluster)).To(gomega.Succeed())
	t.Cleanup(func() {
		g.Expect(testEnv.Delete(ctx, cluster)).To(gomega.Succeed())
	})

	key := client.ObjectKeyFromObject(cluster)
	legacy := &capev1beta1.ElfCluster{}
	g.Expect(testEnv.GetAPIReader().Get(t.Context(), key, legacy)).To(gomega.Succeed())
	legacy.Status.Ready = true
	g.Expect(testEnv.Status().Update(t.Context(), legacy)).To(gomega.Succeed())

	current := &capev1.ElfCluster{}
	g.Expect(testEnv.GetAPIReader().Get(t.Context(), key, current)).To(gomega.Succeed())
	g.Expect(current.Status.Initialization.Provisioned).To(gomega.HaveValue(gomega.BeTrue()))
}
