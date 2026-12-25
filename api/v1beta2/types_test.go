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

package v1beta2

import (
	"encoding/json"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apitypes "k8s.io/apimachinery/pkg/types"
	capierrors "sigs.k8s.io/cluster-api/api/deprecated/errors"

	capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"
)

func TestElfClusterSpecOmitsUnsetStorageCluster(t *testing.T) {
	data, err := json.Marshal(ElfClusterSpec{Cluster: "compute-a"})
	if err != nil {
		t.Fatal(err)
	}
	var encoded map[string]json.RawMessage
	if err := json.Unmarshal(data, &encoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := encoded["storageCluster"]; ok {
		t.Fatalf("storageCluster should be omitted, got %s", data)
	}
}

func TestCloudOnlySerializesSecretRef(t *testing.T) {
	cloud := Cloud{SecretRef: &corev1.SecretReference{
		Name:      "cloudtower",
		Namespace: "sks-system",
	}}

	data, err := json.Marshal(cloud)
	if err != nil {
		t.Fatal(err)
	}
	var encoded map[string]json.RawMessage
	if err := json.Unmarshal(data, &encoded); err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 1 {
		t.Fatalf("cloud should contain only secretRef, got %s", data)
	}
	if _, ok := encoded["secretRef"]; !ok {
		t.Fatalf("cloud should contain secretRef, got %s", data)
	}
	if got := cloud.SecretKey(); got != (apitypes.NamespacedName{Namespace: "sks-system", Name: "cloudtower"}) {
		t.Fatalf("unexpected secret key: %s", got)
	}
	if got := cloud.String(); got != "sks-system/cloudtower" {
		t.Fatalf("unexpected cloud string: %s", got)
	}
}

func TestElfMachineSpecOmitsZeroNetwork(t *testing.T) {
	data, err := json.Marshal(ElfMachineSpec{Template: "ubuntu"})
	if err != nil {
		t.Fatal(err)
	}

	var encoded map[string]json.RawMessage
	if err := json.Unmarshal(data, &encoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := encoded["network"]; ok {
		t.Fatalf("network should be omitted, got %s", data)
	}
}

func TestElfMachineInitializationUsesInfrastructureProvisioned(t *testing.T) {
	provisioned := true
	data, err := json.Marshal(ElfMachineStatus{Initialization: ElfMachineInitializationStatus{
		InfrastructureProvisioned: &provisioned,
	}})
	if err != nil {
		t.Fatal(err)
	}

	var encoded map[string]json.RawMessage
	if err := json.Unmarshal(data, &encoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := encoded["ready"]; ok {
		t.Fatalf("v1beta2 status should not contain ready, got %s", data)
	}
	var initialization map[string]json.RawMessage
	if err := json.Unmarshal(encoded["initialization"], &initialization); err != nil {
		t.Fatal(err)
	}
	if got := string(initialization["infrastructureProvisioned"]); got != "true" {
		t.Fatalf("expected infrastructureProvisioned=true, got %s in %s", got, data)
	}
}

func TestElfMachineIsFailedUsesFailedCondition(t *testing.T) {
	failureReason := capierrors.CreateMachineError
	machine := &ElfMachine{Status: ElfMachineStatus{
		Deprecated: &ElfMachineDeprecatedStatus{V1Beta1: &ElfMachineV1Beta1DeprecatedStatus{
			FailureReason:  &failureReason,
			FailureMessage: ptrToString("legacy failure"),
		}},
	}}
	if machine.IsFailed() {
		t.Fatal("deprecated failure fields must not make a v1beta2 machine failed")
	}

	capeconditions.SetFailure(machine, "ProvisioningFailed", "current failure")
	if !machine.IsFailed() {
		t.Fatal("Failed condition should make a v1beta2 machine failed")
	}
}

func ptrToString(value string) *string {
	return &value
}
