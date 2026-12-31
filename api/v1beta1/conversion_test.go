package v1beta1

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	capierrors "sigs.k8s.io/cluster-api/api/deprecated/errors"
	utilconversion "sigs.k8s.io/cluster-api/util/conversion"
	"sigs.k8s.io/controller-runtime/pkg/webhook/conversion"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"
)

func TestMachineConversionPreservesContractFields(t *testing.T) {
	providerID := "elf://machine-1"
	failureReason := capierrors.CreateMachineError
	failureMessage := "Couldn't create machine"
	legacy := &ElfMachine{
		Spec: ElfMachineSpec{ProviderID: &providerID, FailureDomain: strptr("zone-a")},
		Status: ElfMachineStatus{
			Ready:          true,
			Conditions:     capiv1beta1.Conditions{{Type: VMProvisionedCondition, Status: corev1.ConditionTrue, LastTransitionTime: metav1.Now()}},
			FailureReason:  &failureReason,
			FailureMessage: &failureMessage,
		},
	}
	modern := &capev1.ElfMachine{}
	if err := legacy.ConvertTo(modern); err != nil {
		t.Fatal(err)
	}
	if modern.Spec.ProviderID != providerID || modern.Status.Deprecated == nil || modern.Status.Deprecated.V1Beta1 == nil || len(modern.Status.Deprecated.V1Beta1.Conditions) != 1 {
		t.Fatalf("unexpected converted machine: %#v", modern)
	}
	if modern.Status.Deprecated.V1Beta1.FailureReason == nil || *modern.Status.Deprecated.V1Beta1.FailureReason != failureReason || modern.Status.Deprecated.V1Beta1.FailureMessage == nil || *modern.Status.Deprecated.V1Beta1.FailureMessage != failureMessage {
		t.Fatalf("legacy failure fields were not moved under deprecated.v1beta1: %#v", modern.Status.Deprecated)
	}
	if modern.Status.Initialization.Provisioned == nil || !*modern.Status.Initialization.Provisioned || !modern.IsFailed() {
		t.Fatalf("v1beta2 initialization or legacy conditions were not converted correctly: %#v", modern.Status)
	}

	if modern.Status.FailureDomain != "" {
		t.Fatal("legacy desired placement must not become observed placement")
	}
	checkNoLegacyFailureDomain(t, modern.Spec)
	modern.Status.FailureDomain = "zone-b"
	roundTrip := &ElfMachine{}
	if err := roundTrip.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	if roundTrip.Spec.ProviderID == nil || *roundTrip.Spec.ProviderID != providerID || roundTrip.Spec.FailureDomain == nil || *roundTrip.Spec.FailureDomain != "zone-a" {
		t.Fatalf("unexpected round trip: %#v", roundTrip)
	}
	again := &capev1.ElfMachine{}
	if err := roundTrip.ConvertTo(again); err != nil {
		t.Fatal(err)
	}
	if again.Status.FailureDomain != "zone-b" {
		t.Fatalf("lost observed placement: %q", again.Status.FailureDomain)
	}
	if roundTrip.Status.FailureReason == nil || *roundTrip.Status.FailureReason != failureReason || roundTrip.Status.FailureMessage == nil || *roundTrip.Status.FailureMessage != failureMessage {
		t.Fatalf("legacy failure fields were not restored: %#v", roundTrip.Status)
	}
}

func checkNoLegacyFailureDomain(t *testing.T, spec capev1.ElfMachineSpec) {
	t.Helper()
	data, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(`"failureDomain":`)) {
		t.Errorf("v1beta2 must not override Machine.spec.failureDomain: %s", data)
	}
}

func TestLegacyTemplateFailureDomainRoundTrip(t *testing.T) {
	legacy := &ElfMachineTemplate{}
	legacy.Spec.Template.Spec.FailureDomain = strptr("zone-a")
	modern := &capev1.ElfMachineTemplate{}
	if err := legacy.ConvertTo(modern); err != nil {
		t.Fatal(err)
	}
	checkNoLegacyFailureDomain(t, modern.Spec.Template.Spec)
	back := &ElfMachineTemplate{}
	if err := back.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	if fd := back.Spec.Template.Spec.FailureDomain; fd == nil || *fd != "zone-a" {
		t.Fatalf("lost legacy failure domain: %v", fd)
	}
}

func TestClusterConversionMapsFailureDomains(t *testing.T) {
	legacy := &ElfCluster{Status: ElfClusterStatus{FailureDomains: capiv1beta1.FailureDomains{"zone-a": {ControlPlane: true, Attributes: map[string]string{"network": "net-a"}}}}}
	modern := &capev1.ElfCluster{}
	if err := legacy.ConvertTo(modern); err != nil {
		t.Fatal(err)
	}
	if len(modern.Status.FailureDomains) != 1 || modern.Status.FailureDomains[0].Name != "zone-a" || modern.Status.FailureDomains[0].ControlPlane == nil || !*modern.Status.FailureDomains[0].ControlPlane {
		t.Fatalf("unexpected failure domains: %#v", modern.Status.FailureDomains)
	}
	roundTrip := &ElfCluster{}
	if err := roundTrip.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	if len(roundTrip.Status.FailureDomains) != 1 || roundTrip.Status.FailureDomains["zone-a"].Attributes["network"] != "net-a" {
		t.Fatalf("unexpected round trip: %#v", roundTrip.Status.FailureDomains)
	}
}

func TestClusterConversionMapsTowerSecretToCloud(t *testing.T) {
	legacy := &ElfCluster{Spec: ElfClusterSpec{Tower: Tower{
		SecretRef: &corev1.SecretReference{Name: "cloudtower", Namespace: "sks-system"},
	}}}
	modern := &capev1.ElfCluster{}
	if err := legacy.ConvertTo(modern); err != nil {
		t.Fatal(err)
	}
	if modern.Spec.Cloud.SecretRef == nil || modern.Spec.Cloud.SecretRef.Name != "cloudtower" || modern.Spec.Cloud.SecretRef.Namespace != "sks-system" {
		t.Fatalf("unexpected cloud after conversion: %#v", modern.Spec.Cloud)
	}

	roundTrip := &ElfCluster{}
	if err := roundTrip.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	if roundTrip.Spec.Tower.SecretRef == nil || roundTrip.Spec.Tower.SecretRef.Name != "cloudtower" || roundTrip.Spec.Tower.SecretRef.Namespace != "sks-system" {
		t.Fatalf("unexpected tower after round trip: %#v", roundTrip.Spec.Tower)
	}
}

func TestConversionWebhookUsesDesiredAPIVersion(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := capev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}

	handler := conversion.NewWebhookHandler(scheme, conversion.NewRegistry())
	tests := []struct {
		name           string
		source         runtime.Object
		desiredVersion string
	}{
		{
			name: "v1beta1 to v1beta2",
			source: &ElfMachine{TypeMeta: metav1.TypeMeta{
				APIVersion: GroupVersion.String(),
				Kind:       "ElfMachine",
			}},
			desiredVersion: capev1.GroupVersion.String(),
		},
		{
			name: "v1beta2 to v1beta1",
			source: &capev1.ElfMachine{TypeMeta: metav1.TypeMeta{
				APIVersion: capev1.GroupVersion.String(),
				Kind:       "ElfMachine",
			}},
			desiredVersion: GroupVersion.String(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rawObject, err := json.Marshal(tt.source)
			if err != nil {
				t.Fatal(err)
			}
			review := apiextensionsv1.ConversionReview{
				APIVersion: apiextensionsv1.SchemeGroupVersion.String(),
				Kind:       "ConversionReview",
				Request: &apiextensionsv1.ConversionRequest{
					UID:               "conversion-test",
					DesiredAPIVersion: tt.desiredVersion,
					Objects:           []runtime.RawExtension{{Raw: rawObject}},
				},
			}
			body, err := json.Marshal(review)
			if err != nil {
				t.Fatal(err)
			}

			request := httptest.NewRequestWithContext(t.Context(), "POST", "/convert", bytes.NewReader(body))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			if response.Code != 200 {
				t.Fatalf("conversion webhook returned HTTP %d: %s", response.Code, response.Body.String())
			}

			var convertedReview apiextensionsv1.ConversionReview
			if err := json.Unmarshal(response.Body.Bytes(), &convertedReview); err != nil {
				t.Fatal(err)
			}
			if convertedReview.Response == nil {
				t.Fatal("conversion webhook returned no response")
			}
			if convertedReview.Response.Result.Status != metav1.StatusSuccess {
				t.Fatalf("conversion webhook failed: %#v", convertedReview.Response.Result)
			}
			if len(convertedReview.Response.ConvertedObjects) != 1 {
				t.Fatalf("expected one converted object, got %d", len(convertedReview.Response.ConvertedObjects))
			}

			var typeMeta metav1.TypeMeta
			if err := json.Unmarshal(convertedReview.Response.ConvertedObjects[0].Raw, &typeMeta); err != nil {
				t.Fatal(err)
			}
			if typeMeta.APIVersion != tt.desiredVersion {
				t.Fatalf("expected apiVersion %q, got %q", tt.desiredVersion, typeMeta.APIVersion)
			}
			if typeMeta.Kind != "ElfMachine" {
				t.Fatalf("expected kind ElfMachine, got %q", typeMeta.Kind)
			}
		})
	}
}

func strptr(v string) *string { return &v }

func TestClusterConversionUsesCurrentConditions(t *testing.T) {
	legacy := &ElfCluster{}
	legacy.Status.Conditions = capiv1beta1.Conditions{{
		Type: TowerAvailableCondition, Status: corev1.ConditionFalse, Reason: TowerUnreachableReason,
		Severity: capiv1beta1.ConditionSeverityError, LastTransitionTime: metav1.Now(),
	}}
	legacy.Status.V1Beta2 = &ElfClusterV1Beta2Status{Conditions: []metav1.Condition{{
		Type: string(TowerAvailableCondition), Status: metav1.ConditionFalse, Reason: TowerUnreachableReason,
		LastTransitionTime: metav1.Now(),
	}}}
	modern := &capev1.ElfCluster{}
	if err := legacy.ConvertTo(modern); err != nil {
		t.Fatal(err)
	}
	if modern.Status.Deprecated == nil || modern.Status.Deprecated.V1Beta1 == nil {
		t.Fatalf("legacy conditions were not moved under deprecated.v1beta1: %#v", modern.Status)
	}
	if len(modern.Status.Conditions) != 1 {
		t.Fatalf("v1beta2 conditions were not restored: %#v", modern.Status)
	}
	roundTrip := &ElfCluster{}
	if err := roundTrip.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	if got := roundTrip.Status.Conditions[0].Severity; got != capiv1beta1.ConditionSeverityError {
		t.Fatalf("lost severity on unchanged condition: %s", got)
	}

	capeconditions.SetTrue(modern, capev1.TowerAvailableCondition, capev1.TowerAvailableReason)
	if err := roundTrip.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	if got := roundTrip.Status.V1Beta2.Conditions[0]; got.Status != metav1.ConditionTrue || got.Reason != "TowerAvailable" {
		t.Fatalf("stale Tower condition: %+v", got)
	}
}

func TestMachineConversionUsesCurrentConditions(t *testing.T) {
	legacy := &ElfMachine{}
	legacy.Status.Conditions = capiv1beta1.Conditions{{
		Type: VMProvisionedCondition, Status: corev1.ConditionTrue, LastTransitionTime: metav1.Now(),
	}}
	legacy.Status.V1Beta2 = &ElfMachineV1Beta2Status{Conditions: []metav1.Condition{{
		Type: string(VMProvisionedCondition), Status: metav1.ConditionTrue, Reason: capev1.VMProvisionedReason,
		LastTransitionTime: metav1.Now(),
	}}}
	modern := &capev1.ElfMachine{}
	if err := legacy.ConvertTo(modern); err != nil {
		t.Fatal(err)
	}
	if len(modern.Status.Conditions) != 1 || modern.Status.Conditions[0].Reason == "" {
		t.Error("v1beta2 requires a non-empty reason")
	}
	modern.Generation = 5
	capeconditions.SetFalse(modern, capev1.VMProvisionedCondition, capev1.TaskFailureReason, "task failed")
	roundTrip := &ElfMachine{}
	if err := roundTrip.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	if got := roundTrip.Status.V1Beta2.Conditions[0]; got.Status != metav1.ConditionFalse || got.Reason != TaskFailureReason || got.Message != "task failed" {
		t.Fatalf("stale VM condition: %+v", got)
	}
	restored := &capev1.ElfMachine{}
	if err := roundTrip.ConvertTo(restored); err != nil {
		t.Fatal(err)
	}
	if got := restored.Status.Conditions[0].ObservedGeneration; got != modern.Generation {
		t.Fatalf("lost observed generation: %d", got)
	}

	edited := &ElfMachine{}
	if err := edited.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	edited.Status.V1Beta2.Conditions[0].Reason = CloningFailedReason
	edited.Status.V1Beta2.Conditions[0].ObservedGeneration = 0
	updated := &capev1.ElfMachine{}
	if err := edited.ConvertTo(updated); err != nil {
		t.Fatal(err)
	}
	if got := updated.Status.Conditions[0]; got.Reason != capev1.CloningFailedReason || got.ObservedGeneration != 0 {
		t.Fatalf("conversion annotation overwrote a v1beta1 update: %+v", got)
	}
}

func TestClusterConversionUsesCurrentReady(t *testing.T) {
	modern := &capev1.ElfCluster{}
	modern.Status.Initialization.Provisioned = new(false)
	legacy := &ElfCluster{}
	if err := legacy.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	legacy.Status.Ready = true
	updated := &capev1.ElfCluster{}
	if err := legacy.ConvertTo(updated); err != nil {
		t.Fatal(err)
	}
	if got := updated.Status.Initialization.Provisioned; got == nil || !*got {
		t.Error("conversion ignored v1beta1 ready=true")
	}
	checkConversionAnnotations(t, legacy, updated)
}

func TestMachineConversionUsesCurrentReady(t *testing.T) {
	modern := &capev1.ElfMachine{}
	legacy := &ElfMachine{}
	if err := legacy.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	legacy.Status.Ready = true
	updated := &capev1.ElfMachine{}
	if err := legacy.ConvertTo(updated); err != nil {
		t.Fatal(err)
	}
	if got := updated.Status.Initialization.Provisioned; got == nil || !*got {
		t.Error("conversion ignored v1beta1 ready=true")
	}
	checkConversionAnnotations(t, legacy, updated)
}

func checkConversionAnnotations(t *testing.T, legacy, modern metav1.Object) {
	t.Helper()
	if _, ok := legacy.GetAnnotations()[utilconversion.DataAnnotation]; !ok {
		t.Error("missing conversion data on v1beta1 input")
	}
	if _, ok := modern.GetAnnotations()[utilconversion.DataAnnotation]; ok {
		t.Error("conversion data leaked into v1beta2")
	}
}

func TestClusterListConversionMapsFailureDomains(t *testing.T) {
	legacy := &ElfClusterList{
		ListMeta: metav1.ListMeta{ResourceVersion: "123", Continue: "next"},
		Items:    []ElfCluster{{Status: ElfClusterStatus{FailureDomains: capiv1beta1.FailureDomains{"zone-a": {ControlPlane: true}}}}},
	}
	modern := &capev1.ElfClusterList{}
	if err := legacy.ConvertTo(modern); err != nil {
		t.Fatal(err)
	}
	if modern.ListMeta != legacy.ListMeta || len(modern.Items) != 1 || len(modern.Items[0].Status.FailureDomains) != 1 || modern.Items[0].Status.FailureDomains[0].Name != "zone-a" {
		t.Fatalf("unexpected v1beta2 cluster list: %+v", modern)
	}
	restored := &ElfClusterList{}
	if err := restored.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	if restored.ListMeta != legacy.ListMeta || len(restored.Items) != 1 || !restored.Items[0].Status.FailureDomains["zone-a"].ControlPlane {
		t.Fatalf("unexpected v1beta1 cluster list: %+v", restored)
	}
}

func TestMachineListConversionPreservesInitialization(t *testing.T) {
	modern := &capev1.ElfMachineList{Items: make([]capev1.ElfMachine, 2)}
	modern.Items[0].Status.Initialization.Provisioned = new(true)
	modern.Items[1].Status.Initialization.Provisioned = new(false)
	legacy := &ElfMachineList{}
	if err := legacy.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	if len(legacy.Items) != 2 || !legacy.Items[0].Status.Ready || legacy.Items[1].Status.Ready {
		t.Fatalf("unexpected v1beta1 machines: %+v", legacy.Items)
	}
	restored := &capev1.ElfMachineList{}
	if err := legacy.ConvertTo(restored); err != nil {
		t.Fatal(err)
	}
	if len(restored.Items) != 2 {
		t.Fatalf("expected two machines, got %d", len(restored.Items))
	}
	for i := range modern.Items {
		if got := restored.Items[i].Status.Initialization.Provisioned; got == nil || *got != *modern.Items[i].Status.Initialization.Provisioned {
			t.Errorf("machine %d lost its provisioned value", i)
		}
	}
}

func TestMachineTemplateConversionPreservesMetadataAndEdits(t *testing.T) {
	modern := &capev1.ElfMachineTemplate{}
	modern.Spec.Template.ObjectMeta = capiv1.ObjectMeta{
		Labels:      map[string]string{"role": "worker"},
		Annotations: map[string]string{"owner": "team-a"},
	}
	modern.Spec.Template.Spec.NumCPUs = 2
	legacy := &ElfMachineTemplate{}
	if err := legacy.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	legacy.Spec.Template.Spec.NumCPUs = 4
	restored := &capev1.ElfMachineTemplate{}
	if err := legacy.ConvertTo(restored); err != nil {
		t.Fatal(err)
	}
	if got := restored.Spec.Template.ObjectMeta; got.Labels["role"] != "worker" || got.Annotations["owner"] != "team-a" {
		t.Errorf("lost machine template metadata: %+v", got)
	}
	if got := restored.Spec.Template.Spec.NumCPUs; got != 4 {
		t.Errorf("expected updated CPU count 4, got %d", got)
	}
	checkConversionAnnotations(t, legacy, restored)
}

func TestMachineTemplateListConversionPreservesMetadata(t *testing.T) {
	modern := &capev1.ElfMachineTemplateList{Items: make([]capev1.ElfMachineTemplate, 1)}
	modern.Items[0].Spec.Template.ObjectMeta.Labels = map[string]string{"role": "worker"}
	legacy := &ElfMachineTemplateList{}
	if err := legacy.ConvertFrom(modern); err != nil {
		t.Fatal(err)
	}
	restored := &capev1.ElfMachineTemplateList{}
	if err := legacy.ConvertTo(restored); err != nil {
		t.Fatal(err)
	}
	if len(restored.Items) != 1 || restored.Items[0].Spec.Template.ObjectMeta.Labels["role"] != "worker" {
		t.Errorf("lost machine template metadata: %+v", restored.Items)
	}
}
