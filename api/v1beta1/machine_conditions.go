package v1beta1

import (
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/validation"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"k8s.io/utils/ptr"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capierrors "sigs.k8s.io/cluster-api/api/deprecated/errors"
	conditionsv1beta1 "sigs.k8s.io/cluster-api/util/deprecated/v1beta1/conditions"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"
)

func machineDeprecatedStatus(src *capev1.ElfMachine) capev1.ElfMachineV1Beta1DeprecatedStatus {
	if src.Status.Deprecated != nil && src.Status.Deprecated.V1Beta1 != nil {
		return *src.Status.Deprecated.V1Beta1
	}
	return capev1.ElfMachineV1Beta1DeprecatedStatus{}
}

func projectLegacyMachineStatus(src *capev1.ElfMachine) capev1.ElfMachineV1Beta1DeprecatedStatus {
	original := machineDeprecatedStatus(src)
	legacy := capev1.ElfMachineV1Beta1DeprecatedStatus{
		Conditions:     slices.Clone(original.Conditions),
		FailureReason:  original.FailureReason,
		FailureMessage: original.FailureMessage,
	}
	if failed := capeconditions.Get(src, capev1.FailedCondition); failed != nil && failed.Status == metav1.ConditionTrue {
		legacy.FailureReason = new(capierrors.MachineStatusError(failed.Reason))
		legacy.FailureMessage = new(failed.Message)
	}

	_, originalHot := findLegacyHotUpdateCondition(original.Conditions)
	var hot *capiv1beta1.Condition
	if current := capeconditions.Get(src, capev1.ResourcesHotUpdatedCondition); current != nil {
		hot = &capiv1beta1.Condition{
			Type: ResourcesHotUpdatedCondition, Status: corev1.ConditionStatus(current.Status),
			Reason: current.Reason, Message: current.Message, LastTransitionTime: current.LastTransitionTime,
		}
		if originalHot != nil && legacyHotUpdateConditionsEqual(hot, originalHot) {
			hot.Severity = originalHot.Severity
		}
	}
	legacy.Conditions = replaceLegacyHotUpdateCondition(legacy.Conditions, hot)
	return legacy
}

func (src *ElfMachine) restoreMachineDeprecatedStatus(restored *capev1.ElfMachine, previous capev1.ElfMachineV1Beta1DeprecatedStatus) *capev1.ElfMachineDeprecatedStatus {
	original := machineDeprecatedStatus(restored)
	failureUnchanged := src.matchesLegacyFailure(previous)
	conditionsUnchanged := slices.Equal(src.Status.Conditions, previous.Conditions)
	if failureUnchanged && conditionsUnchanged {
		return restored.Status.Deprecated
	}
	legacy := capev1.ElfMachineV1Beta1DeprecatedStatus{
		Conditions: slices.Clone(src.Status.Conditions), FailureReason: src.Status.FailureReason,
		FailureMessage: normalizeLegacyFailureMessage(src.Status.FailureMessage),
	}
	if failureUnchanged {
		legacy.FailureReason, legacy.FailureMessage = original.FailureReason, original.FailureMessage
	}
	if conditionsUnchanged {
		legacy.Conditions = original.Conditions
	} else {
		_, hot := findLegacyHotUpdateCondition(legacy.Conditions)
		_, previousHot := findLegacyHotUpdateCondition(previous.Conditions)
		if legacyHotUpdateConditionsEqual(hot, previousHot) && (hot == nil || hot.Severity == previousHot.Severity) {
			_, originalHot := findLegacyHotUpdateCondition(original.Conditions)
			legacy.Conditions = replaceLegacyHotUpdateCondition(legacy.Conditions, originalHot)
		}
	}
	if legacy.Conditions == nil && legacy.FailureReason == nil && legacy.FailureMessage == nil {
		return nil
	}
	return &capev1.ElfMachineDeprecatedStatus{V1Beta1: &legacy}
}

const maxLegacyFailureMessageLength = 10240

func normalizeLegacyFailureMessage(message *string) *string {
	if message == nil || *message == "" {
		return nil
	}
	runes := []rune(*message)
	if len(runes) > maxLegacyFailureMessageLength {
		runes = runes[:maxLegacyFailureMessageLength]
	}
	normalized := string(runes)
	return &normalized
}

func findLegacyHotUpdateCondition(conditions capiv1beta1.Conditions) (int, *capiv1beta1.Condition) {
	for i := range conditions {
		if conditions[i].Type == ResourcesHotUpdatedCondition {
			return i, &conditions[i]
		}
	}
	return -1, nil
}

func replaceLegacyHotUpdateCondition(conditions capiv1beta1.Conditions, replacement *capiv1beta1.Condition) capiv1beta1.Conditions {
	i, current := findLegacyHotUpdateCondition(conditions)
	switch {
	case current != nil && replacement != nil:
		conditions[i] = *replacement
	case current != nil:
		conditions = slices.Delete(conditions, i, i+1)
		if len(conditions) == 0 {
			return nil
		}
	case replacement != nil:
		conditions = append(conditions, *replacement)
	}
	return conditions
}

func legacyHotUpdateConditionsEqual(a, b *capiv1beta1.Condition) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Status == b.Status && a.Reason == b.Reason && a.Message == b.Message && a.LastTransitionTime.Equal(&b.LastTransitionTime)
}

func (src *ElfMachine) matchesLegacyFailure(status capev1.ElfMachineV1Beta1DeprecatedStatus) bool {
	return ptr.Equal(src.Status.FailureReason, status.FailureReason) && ptr.Equal(src.Status.FailureMessage, status.FailureMessage)
}

func (src *ElfMachine) restoreMachineConditions(dst *capev1.ElfMachine, previous, original capev1.ElfMachineV1Beta1DeprecatedStatus) {
	restore := func(c metav1.Condition) {
		if capeconditions.Has(dst, c.Type) {
			return
		}
		if c.LastTransitionTime.IsZero() {
			c.LastTransitionTime = src.CreationTimestamp
		}
		if c.LastTransitionTime.IsZero() {
			c.LastTransitionTime = metav1.Unix(0, 0)
		}
		// Legacy failure fields have no length or format constraints.
		const maxMessageBytes = 32 * 1024
		if len(c.Message) > maxMessageBytes {
			c.Message = strings.ToValidUTF8(c.Message[:maxMessageBytes], "")
		}
		if len(validation.ValidateCondition(c, field.NewPath("conditions"))) != 0 {
			c.Reason = capeconditions.NoReasonReported
		}
		dst.Status.Conditions = append(dst.Status.Conditions, c)
	}

	// Older conversion responses exposed original legacy fields directly.
	if src.IsFailed() && !src.matchesLegacyFailure(previous) && !src.matchesLegacyFailure(original) {
		restore(metav1.Condition{
			Type: capev1.FailedCondition, Status: metav1.ConditionTrue,
			Reason: string(ptr.Deref(src.Status.FailureReason, "")), Message: ptr.Deref(src.Status.FailureMessage, ""),
		})
	}
	_, previousHot := findLegacyHotUpdateCondition(previous.Conditions)
	_, originalHot := findLegacyHotUpdateCondition(original.Conditions)
	if hot := conditionsv1beta1.Get(src, ResourcesHotUpdatedCondition); hot != nil && hot.Status == corev1.ConditionFalse &&
		!legacyHotUpdateConditionsEqual(hot, previousHot) && !legacyHotUpdateConditionsEqual(hot, originalHot) {
		restore(metav1.Condition{
			Type: capev1.ResourcesHotUpdatedCondition, Status: metav1.ConditionFalse,
			Reason: hot.Reason, Message: hot.Message, LastTransitionTime: hot.LastTransitionTime,
		})
	}
}
