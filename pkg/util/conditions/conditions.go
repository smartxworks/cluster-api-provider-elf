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

// Package conditions manages CAPE conditions through Cluster API.
package conditions

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	conditions "sigs.k8s.io/cluster-api/util/conditions"
)

// Getter provides the conditions reported by an object.
type Getter = conditions.Getter

// Setter provides read and write access to an object's conditions.
type Setter = conditions.Setter

// NoReasonReported marks legacy conditions with no reason.
const NoReasonReported = conditions.NoReasonReported

// FailedConditionType identifies a terminal failure condition.
const FailedConditionType = "Failed"

// Get returns the condition or nil if it has not been reported.
func Get(from Getter, conditionType string) *metav1.Condition {
	return conditions.Get(from, conditionType)
}

// Has reports whether the condition exists.
func Has(from Getter, conditionType string) bool {
	return conditions.Has(from, conditionType)
}

// IsTrue reports whether the condition is true.
func IsTrue(from Getter, conditionType string) bool {
	return conditions.IsTrue(from, conditionType)
}

// IsFalse reports whether the condition is false.
func IsFalse(from Getter, conditionType string) bool {
	return conditions.IsFalse(from, conditionType)
}

// IsUnknown reports whether the condition is unknown or missing.
func IsUnknown(from Getter, conditionType string) bool {
	return conditions.IsUnknown(from, conditionType)
}

// GetReason returns the condition's reason or an empty string if missing.
func GetReason(from Getter, conditionType string) string {
	return conditions.GetReason(from, conditionType)
}

// GetMessage returns the condition's message or an empty string if missing.
func GetMessage(from Getter, conditionType string) string {
	return conditions.GetMessage(from, conditionType)
}

// GetLastTransitionTime returns the last status change time or nil if missing.
func GetLastTransitionTime(from Getter, conditionType string) *metav1.Time {
	return conditions.GetLastTransitionTime(from, conditionType)
}

// SetTrue marks a condition true and clears any previous message.
func SetTrue(to Setter, conditionType, reason string) {
	conditions.Set(to, metav1.Condition{
		Type:   conditionType,
		Status: metav1.ConditionTrue,
		Reason: reason,
	})
}

// SetFalse marks a condition false with the supplied reason and message.
func SetFalse(to Setter, conditionType, reason, message string) {
	conditions.Set(to, metav1.Condition{
		Type:    conditionType,
		Status:  metav1.ConditionFalse,
		Reason:  reason,
		Message: message,
	})
}

// SetUnknown marks a condition unknown with the supplied reason and message.
func SetUnknown(to Setter, conditionType, reason, message string) {
	conditions.Set(to, metav1.Condition{
		Type:    conditionType,
		Status:  metav1.ConditionUnknown,
		Reason:  reason,
		Message: message,
	})
}

// Set sets a condition with the supplied status, reason, and message.
func Set(to Setter, conditionType string, status metav1.ConditionStatus, reason, message string) {
	conditions.Set(to, metav1.Condition{
		Type:    conditionType,
		Status:  status,
		Reason:  reason,
		Message: message,
	})
}

// SetFailure records a terminal failure with the supplied reason and message.
func SetFailure(to Setter, reason, message string) {
	Set(to, FailedConditionType, metav1.ConditionTrue, reason, message)
}

// ForConditionTypes lists the conditions that determine readiness.
type ForConditionTypes = conditions.ForConditionTypes

// IgnoreTypesIfMissing excludes optional conditions until they are reported.
type IgnoreTypesIfMissing = conditions.IgnoreTypesIfMissing

var readyConditionStrategy = conditions.CustomMergeStrategy{
	MergeStrategy: conditions.DefaultMergeStrategy(
		conditions.GetPriorityFunc(conditions.GetDefaultMergePriorityFunc(FailedConditionType)),
		conditions.ComputeReasonFunc(conditions.GetDefaultComputeMergeReasonFunc(
			capiv1.NotReadyReason,
			capiv1.ReadyUnknownReason,
			capiv1.ReadyReason,
		)),
	),
}

// SetReadyCondition summarizes the selected conditions using CAPE's readiness reasons.
func SetReadyCondition(to Setter, types ForConditionTypes, opts ...conditions.SummaryOption) error {
	opts = append([]conditions.SummaryOption{types, readyConditionStrategy}, opts...)
	return conditions.SetSummaryCondition(to, to, capiv1.ReadyCondition, opts...)
}
