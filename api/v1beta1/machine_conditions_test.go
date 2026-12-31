package v1beta1

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capierrors "sigs.k8s.io/cluster-api/api/deprecated/errors"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	conditionsv1beta1 "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	capeerrors "github.com/smartxworks/cluster-api-provider-elf/pkg/errors"
	capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"
)

func TestMachineConversionRestoresMissingConditions(t *testing.T) {
	created, updated := metav1.Unix(100, 0), metav1.Unix(200, 0)
	legacy := &ElfMachine{ObjectMeta: metav1.ObjectMeta{CreationTimestamp: created}, Status: ElfMachineStatus{
		FailureMessage: strptr("VM removed"),
		Conditions: capiv1beta1.Conditions{{
			Type: ResourcesHotUpdatedCondition, Status: corev1.ConditionFalse,
			Reason: RestartingKubeletReason, Message: "in progress", LastTransitionTime: updated,
		}},
	}}
	failure := metav1.Condition{
		Type: capev1.FailedCondition, Status: metav1.ConditionTrue, Reason: capeconditions.NoReasonReported,
		Message: "VM removed", LastTransitionTime: created,
	}
	updating := metav1.Condition{
		Type: capev1.ResourcesHotUpdatedCondition, Status: metav1.ConditionFalse, Reason: RestartingKubeletReason,
		Message: "in progress", LastTransitionTime: updated,
	}
	recovered := metav1.Condition{Type: capev1.FailedCondition, Status: metav1.ConditionFalse, Reason: "Recovered", LastTransitionTime: updated}
	complete := metav1.Condition{Type: capev1.ResourcesHotUpdatedCondition, Status: metav1.ConditionTrue, Reason: capev1.ResourcesHotUpdatedReason, LastTransitionTime: updated}

	for _, tt := range []struct {
		name                    string
		current                 []metav1.Condition
		wantFailure, wantUpdate metav1.Condition
	}{
		{"legacy only", nil, failure, updating},
		{"failure cleared", []metav1.Condition{recovered}, recovered, updating},
		{"update complete", []metav1.Condition{complete}, failure, complete},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := legacy.DeepCopy()
			if tt.current != nil {
				src.Status.V1Beta2 = &ElfMachineV1Beta2Status{Conditions: tt.current}
			}
			dst := &capev1.ElfMachine{}
			if err := src.ConvertTo(dst); err != nil {
				t.Fatal(err)
			}
			if len(dst.Status.Conditions) != 2 {
				t.Fatalf("expected one condition per type, got %v", dst.Status.Conditions)
			}
			for _, want := range []metav1.Condition{tt.wantFailure, tt.wantUpdate} {
				if got := capeconditions.Get(dst, want.Type); got == nil || *got != want {
					t.Errorf("got %v, want %v", got, want)
				}
			}
		})
	}
}

func TestMachineConversionKeepsClearedConditionsAbsent(t *testing.T) {
	modern := &capev1.ElfMachine{}
	modern.Status.Deprecated = &capev1.ElfMachineDeprecatedStatus{V1Beta1: &capev1.ElfMachineV1Beta1DeprecatedStatus{
		FailureMessage: strptr("old failure"),
		Conditions:     capiv1beta1.Conditions{{Type: ResourcesHotUpdatedCondition, Status: corev1.ConditionFalse}},
	}}
	for _, name := range []string{"current legacy view", "legacy view returned before the conversion fix"} {
		t.Run(name, func(t *testing.T) {
			legacy := &ElfMachine{}
			if name == "current legacy view" {
				if err := legacy.ConvertFrom(modern); err != nil {
					t.Fatal(err)
				}
			} else {
				legacy.Status.FailureMessage = modern.Status.Deprecated.V1Beta1.FailureMessage
				legacy.Status.Conditions = modern.Status.Deprecated.V1Beta1.Conditions
				if err := utilconversion.MarshalData(modern, legacy); err != nil {
					t.Fatal(err)
				}
			}
			got := &capev1.ElfMachine{}
			if err := legacy.ConvertTo(got); err != nil {
				t.Fatal(err)
			}
			if len(got.Status.Conditions) != 0 {
				t.Fatalf("round trip restored cleared conditions: %v", got.Status.Conditions)
			}
		})
	}
}

func TestMachineConversionPicksUpLegacyStatusWrites(t *testing.T) {
	legacy := &ElfMachine{}
	if err := legacy.ConvertFrom(&capev1.ElfMachine{}); err != nil {
		t.Fatal(err)
	}
	reason := capeerrors.MovedToRecycleBinError
	legacy.Status.FailureReason = &reason
	legacy.Status.Conditions = capiv1beta1.Conditions{{
		Type: ResourcesHotUpdatedCondition, Status: corev1.ConditionFalse,
		Reason: ExpandingVMDiskReason, LastTransitionTime: metav1.Now(),
	}}
	current := &capev1.ElfMachine{}
	if err := legacy.ConvertTo(current); err != nil {
		t.Fatal(err)
	}
	if !current.IsFailed() || capeconditions.GetReason(current, capev1.FailedCondition) != capev1.MovedToRecycleBinReason {
		t.Errorf("lost terminal failure: %+v", current.Status.Conditions)
	}
	if !current.IsHotUpdating() || capeconditions.GetReason(current, capev1.ResourcesHotUpdatedCondition) != capev1.ExpandingVMDiskReason {
		t.Errorf("lost disk expansion progress: %+v", current.Status.Conditions)
	}
}

func TestMachineConversionPreservesOrNormalizesLegacyFailureMessage(t *testing.T) {
	unicodeRune := string(rune(0x754c))
	for _, tt := range []struct {
		name       string
		message    string
		wantStored string
	}{
		{name: "empty message is omitted", message: ""},
		{name: "message within limit", message: strings.Repeat("x", 10240), wantStored: strings.Repeat("x", 10240)},
		{name: "message is truncated by rune", message: strings.Repeat(unicodeRune, 10241), wantStored: strings.Repeat(unicodeRune, 10240)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			legacy := &ElfMachine{Status: ElfMachineStatus{FailureMessage: strptr(tt.message)}}
			modern := &capev1.ElfMachine{}
			if err := legacy.ConvertTo(modern); err != nil {
				t.Fatal(err)
			}
			var got string
			if modern.Status.Deprecated != nil && modern.Status.Deprecated.V1Beta1 != nil && modern.Status.Deprecated.V1Beta1.FailureMessage != nil {
				got = *modern.Status.Deprecated.V1Beta1.FailureMessage
			}
			if got != tt.wantStored {
				t.Fatalf("stored failure message has length %d, want %d", len([]rune(got)), len([]rune(tt.wantStored)))
			}
			if condition := capeconditions.Get(modern, capev1.FailedCondition); condition == nil || condition.Message != tt.message {
				t.Fatalf("failed condition did not preserve the source message")
			}
		})
	}
}

func TestMachineConversionRestoresOrphanedDeprecatedFailureFields(t *testing.T) {
	reason := capierrors.CreateMachineError
	message := "old failure"
	modern := &capev1.ElfMachine{Status: capev1.ElfMachineStatus{Deprecated: &capev1.ElfMachineDeprecatedStatus{
		V1Beta1: &capev1.ElfMachineV1Beta1DeprecatedStatus{FailureReason: &reason, FailureMessage: &message},
	}}}
	legacy := &ElfMachine{}
	if err := legacy.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	if legacy.Status.FailureReason == nil || *legacy.Status.FailureReason != reason {
		t.Fatalf("lost deprecated failure reason: %v", legacy.Status.FailureReason)
	}
	if legacy.Status.FailureMessage == nil || *legacy.Status.FailureMessage != message {
		t.Fatalf("lost deprecated failure message: %v", legacy.Status.FailureMessage)
	}
}

func TestMachineConversionProjectsCurrentLegacyStatus(t *testing.T) {
	transitioned := metav1.Unix(200, 0)
	oldFailureReason := capierrors.CreateMachineError
	failed := metav1.Condition{
		Type: capev1.FailedCondition, Status: metav1.ConditionTrue, Reason: capev1.MovedToRecycleBinReason,
		Message: "VM moved to recycle bin", LastTransitionTime: transitioned, ObservedGeneration: 4,
	}
	updating := metav1.Condition{
		Type: capev1.ResourcesHotUpdatedCondition, Status: metav1.ConditionFalse, Reason: capev1.ExpandingVMDiskReason,
		Message: "disk expansion in progress", LastTransitionTime: transitioned, ObservedGeneration: 4,
	}
	recovered := metav1.Condition{Type: capev1.FailedCondition, Status: metav1.ConditionFalse, Reason: "Recovered", LastTransitionTime: transitioned}
	complete := metav1.Condition{Type: capev1.ResourcesHotUpdatedCondition, Status: metav1.ConditionTrue, Reason: capev1.ResourcesHotUpdatedReason, LastTransitionTime: transitioned}

	for _, tt := range []struct {
		name                           string
		current                        []metav1.Condition
		stale                          bool
		failed, updating               bool
		wantFailureReason, wantMessage string
	}{
		{name: "new machine", current: []metav1.Condition{failed, updating}, failed: true, updating: true, wantFailureReason: failed.Reason, wantMessage: failed.Message},
		{name: "superseded legacy status", current: []metav1.Condition{failed, updating}, stale: true, failed: true, updating: true, wantFailureReason: failed.Reason, wantMessage: failed.Message},
		{name: "recovered", current: []metav1.Condition{recovered, complete}, stale: true, failed: true, wantFailureReason: string(oldFailureReason), wantMessage: "old failure"},
		{name: "conditions removed", stale: true, failed: true, wantFailureReason: string(oldFailureReason), wantMessage: "old failure"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			modern := &capev1.ElfMachine{}
			modern.Status.Conditions = tt.current
			if tt.stale {
				modern.Status.Deprecated = &capev1.ElfMachineDeprecatedStatus{V1Beta1: &capev1.ElfMachineV1Beta1DeprecatedStatus{
					FailureReason:  &oldFailureReason,
					FailureMessage: strptr("old failure"),
					Conditions: capiv1beta1.Conditions{
						{Type: ResourcesHotUpdatedCondition, Status: corev1.ConditionFalse, Reason: RestartingKubeletReason, LastTransitionTime: metav1.Unix(100, 0)},
						{Type: VMProvisionedCondition, Status: corev1.ConditionTrue, LastTransitionTime: metav1.Unix(100, 0)},
					},
				}}
			}
			original := modern.DeepCopy()
			legacy := &ElfMachine{}
			if err := legacy.ConvertFrom(modern); err != nil {
				t.Fatal(err)
			}
			if legacy.IsFailed() != tt.failed || legacy.IsHotUpdating() != tt.updating {
				t.Errorf("unexpected legacy failure or hot update state: %#v", legacy.Status)
			}
			if tt.failed {
				if got := legacy.Status.FailureReason; got == nil || string(*got) != tt.wantFailureReason {
					t.Errorf("unexpected legacy failure reason: %v", got)
				}
				if got := legacy.Status.FailureMessage; got == nil || *got != tt.wantMessage {
					t.Errorf("unexpected legacy failure message: %v", got)
				}
			}
			if got := conditionsv1beta1.Get(legacy, ResourcesHotUpdatedCondition); len(tt.current) == 0 {
				if got != nil {
					t.Errorf("retained removed hot update condition: %+v", got)
				}
			} else {
				want := tt.current[1]
				if got == nil || got.Status != corev1.ConditionStatus(want.Status) || got.Reason != want.Reason || got.Message != want.Message || !got.LastTransitionTime.Equal(&want.LastTransitionTime) {
					t.Errorf("unexpected legacy hot update condition: %+v, want %+v", got, want)
				}
			}
			if tt.stale && !conditionsv1beta1.IsTrue(legacy, VMProvisionedCondition) {
				t.Error("lost unrelated legacy condition")
			}
			if !reflect.DeepEqual(modern, original) {
				t.Error("down-conversion changed the input")
			}
			restored := &capev1.ElfMachine{}
			if err := legacy.ConvertTo(restored); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(restored.Status.Conditions, original.Status.Conditions) {
				t.Errorf("round trip changed current conditions: got %v, want %v", restored.Status.Conditions, original.Status.Conditions)
			}
			if !reflect.DeepEqual(restored.Status.Deprecated, original.Status.Deprecated) {
				t.Errorf("round trip changed deprecated status: got %#v, want %#v", restored.Status.Deprecated, original.Status.Deprecated)
			}
		})
	}
}
