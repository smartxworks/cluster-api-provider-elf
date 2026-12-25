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

package conditions_test

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"
)

func TestVMProvisioningRecovery(t *testing.T) {
	machine := &capev1.ElfMachine{}
	machine.Generation = 1
	const message = "cloning failed at 50%"
	capeconditions.SetFalse(machine, capev1.VMProvisionedCondition, capev1.CloningFailedReason, message)

	c := capeconditions.Get(machine, capev1.VMProvisionedCondition)
	if c == nil || c.Status != metav1.ConditionFalse || c.Reason != capev1.CloningFailedReason ||
		c.Message != message || c.ObservedGeneration != machine.Generation || c.LastTransitionTime.IsZero() {
		t.Fatalf("unexpected condition after failure: %+v", c)
	}

	machine.Generation++
	capeconditions.SetTrue(machine, capev1.VMProvisionedCondition, capev1.VMProvisionedReason)

	c = capeconditions.Get(machine, capev1.VMProvisionedCondition)
	if len(machine.Status.Conditions) != 1 || c == nil || c.Status != metav1.ConditionTrue ||
		c.Reason != capev1.VMProvisionedReason || c.Message != "" || c.ObservedGeneration != machine.Generation {
		t.Fatalf("unexpected conditions after recovery: %+v", machine.Status.Conditions)
	}
}

func TestReadyConditionWithOptionalUpdate(t *testing.T) {
	machine := &capev1.ElfMachine{}
	capeconditions.SetTrue(machine, capev1.VMProvisionedCondition, capev1.VMProvisionedReason)

	checkReady := func(status metav1.ConditionStatus, reason string) {
		t.Helper()
		err := capeconditions.SetReadyCondition(machine,
			capeconditions.ForConditionTypes{capev1.VMProvisionedCondition, capev1.ResourcesHotUpdatedCondition},
			capeconditions.IgnoreTypesIfMissing{capev1.ResourcesHotUpdatedCondition},
		)
		if err != nil {
			t.Fatal(err)
		}
		ready := capeconditions.Get(machine, capiv1.ReadyCondition)
		if ready == nil || ready.Status != status || ready.Reason != reason {
			t.Fatalf("expected Ready=%s with reason %s, got %+v", status, reason, ready)
		}
	}

	checkReady(metav1.ConditionTrue, capiv1.ReadyReason)

	capeconditions.SetUnknown(machine, capev1.ResourcesHotUpdatedCondition, "CheckingResources", "checking disk size")
	checkReady(metav1.ConditionUnknown, capiv1.ReadyUnknownReason)

	capeconditions.SetFalse(machine, capev1.ResourcesHotUpdatedCondition, capev1.ExpandingVMDiskReason, "")
	checkReady(metav1.ConditionFalse, capiv1.NotReadyReason)
}

func TestFailedConditionAffectsReadyCondition(t *testing.T) {
	machine := &capev1.ElfMachine{}
	capeconditions.SetTrue(machine, capev1.VMProvisionedCondition, capev1.VMProvisionedReason)
	capeconditions.SetFailure(machine, capev1.CloudInitConfigErrorReason, "cloud-init failed")

	if err := capeconditions.SetReadyCondition(machine,
		capeconditions.ForConditionTypes{capev1.VMProvisionedCondition, capev1.FailedCondition},
	); err != nil {
		t.Fatal(err)
	}
	ready := capeconditions.Get(machine, capiv1.ReadyCondition)
	if ready == nil || ready.Status != metav1.ConditionFalse || ready.Reason != capiv1.NotReadyReason {
		t.Fatalf("expected terminal failure to make Ready false, got %+v", ready)
	}
}
