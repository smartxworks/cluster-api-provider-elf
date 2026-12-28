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
	"time"

	"github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	apitypes "k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlutil "sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	"github.com/smartxworks/cluster-api-provider-elf/test/fake"
)

func TestInfrastructurePauseEvents(t *testing.T) {
	g := gomega.NewWithT(t)
	elfCluster, cluster, elfMachine, machine, _ := fake.NewClusterAndMachineObjects()
	elfMachine.Spec.Template = "ubuntu"
	machine.Spec.Version = "v1.36.0"
	machine.Spec.Bootstrap.DataSecretName = ptr.To("bootstrap")
	createPauseTestObject(t, cluster)
	createPauseTestObject(t, machine)
	g.Expect(ctrlutil.SetControllerReference(cluster, elfCluster, testEnv.Scheme())).To(gomega.Succeed())
	g.Expect(ctrlutil.SetControllerReference(machine, elfMachine, testEnv.Scheme())).To(gomega.Succeed())
	elfCluster.Annotations = map[string]string{capiv1.PausedAnnotation: ""}
	elfMachine.Annotations[capiv1.PausedAnnotation] = ""
	createPauseTestObject(t, elfCluster)
	createPauseTestObject(t, elfMachine)

	waitForPause := func(status metav1.ConditionStatus) {
		t.Helper()
		g.Eventually(func(g gomega.Gomega) {
			g.Expect(testEnv.GetAPIReader().Get(t.Context(), client.ObjectKeyFromObject(elfCluster), elfCluster)).To(gomega.Succeed())
			g.Expect(testEnv.GetAPIReader().Get(t.Context(), client.ObjectKeyFromObject(elfMachine), elfMachine)).To(gomega.Succeed())
			g.Expect(meta.IsStatusConditionPresentAndEqual(elfCluster.Status.Conditions, capiv1.PausedCondition, status)).To(gomega.BeTrue(), "ElfCluster expected Paused=%s, got %v", status, elfCluster.Status.Conditions)
			g.Expect(meta.IsStatusConditionPresentAndEqual(elfMachine.Status.Conditions, capiv1.PausedCondition, status)).To(gomega.BeTrue(), "ElfMachine expected Paused=%s, got %v", status, elfMachine.Status.Conditions)
		}, 10*time.Second, 100*time.Millisecond).Should(gomega.Succeed())
	}
	waitForPause(metav1.ConditionTrue)
	for _, obj := range []client.Object{elfCluster, elfMachine} {
		patch := client.MergeFrom(obj.DeepCopyObject().(client.Object))
		delete(obj.GetAnnotations(), capiv1.PausedAnnotation)
		g.Expect(testEnv.Patch(t.Context(), obj, patch)).To(gomega.Succeed())
	}
	waitForPause(metav1.ConditionFalse)
	for _, paused := range []bool{true, false} {
		patch := client.MergeFrom(cluster.DeepCopy())
		cluster.Spec.Paused = ptr.To(paused)
		g.Expect(testEnv.Patch(t.Context(), cluster, patch)).To(gomega.Succeed())
		if paused {
			waitForPause(metav1.ConditionTrue)
		} else {
			waitForPause(metav1.ConditionFalse)
		}
	}
}

func createPauseTestObject(t *testing.T, obj client.Object) {
	t.Helper()
	g := gomega.NewWithT(t)
	g.Expect(testEnv.Create(t.Context(), obj)).To(gomega.Succeed())
	t.Cleanup(func() {
		g.Expect(testEnv.Delete(ctx, obj)).To(gomega.Succeed())
		if len(obj.GetFinalizers()) == 0 {
			return
		}
		err := testEnv.Patch(ctx, obj, client.RawPatch(apitypes.MergePatchType, []byte(`{"metadata":{"finalizers":null}}`)))
		g.Expect(client.IgnoreNotFound(err)).To(gomega.Succeed())
	})
}

func createPausedElfCluster(t *testing.T) *capev1.ElfCluster {
	t.Helper()
	cluster, _ := fake.NewClusterObjects()
	cluster.Annotations = map[string]string{capiv1.PausedAnnotation: ""}
	createPauseTestObject(t, cluster)
	key := client.ObjectKeyFromObject(cluster)
	gomega.NewWithT(t).Eventually(func(g gomega.Gomega) {
		g.Expect(testEnv.GetAPIReader().Get(t.Context(), key, cluster)).To(gomega.Succeed())
		g.Expect(meta.IsStatusConditionTrue(cluster.Status.Conditions, capiv1.PausedCondition)).To(gomega.BeTrue())
	}, 10*time.Second, 100*time.Millisecond).Should(gomega.Succeed())
	return cluster
}
