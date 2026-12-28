/*
Copyright 2022.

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

package fake

import (
	agentv1 "github.com/smartxworks/host-config-agent-api/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	cgscheme "k8s.io/client-go/kubernetes/scheme"
	controlplanev1beta1 "sigs.k8s.io/cluster-api/api/controlplane/kubeadm/v1beta1"
	controlplanev1 "sigs.k8s.io/cluster-api/api/controlplane/kubeadm/v1beta2"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	conditions "sigs.k8s.io/cluster-api/util/conditions"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	ctrlutil "sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/context"
)

const (
	// ControllerManagerName is the name of the fake controller manager.
	ControllerManagerName = "fake-controller-manager"

	// ControllerManagerNamespace is the name of the namespace in which the
	// fake controller manager's resources are located.
	ControllerManagerNamespace = "fake-cape-system"

	// LeaderElectionNamespace is the namespace used to control leader election
	// for the fake controller manager.
	LeaderElectionNamespace = ControllerManagerNamespace

	// LeaderElectionID is the name of the ID used to control leader election
	// for the fake controller manager.
	LeaderElectionID = ControllerManagerName + "-runtime"
)

// NewControllerManagerContext returns a fake ControllerManagerContext for unit
// testing reconcilers and webhooks with a fake client. You can choose to
// initialize it with a slice of runtime.Object.
func NewControllerManagerContext(initObjects ...client.Object) *context.ControllerManagerContext {
	scheme := runtime.NewScheme()
	utilruntime.Must(cgscheme.AddToScheme(scheme))
	utilruntime.Must(capiv1beta1.AddToScheme(scheme))
	utilruntime.Must(capiv1.AddToScheme(scheme))
	utilruntime.Must(controlplanev1beta1.AddToScheme(scheme))
	utilruntime.Must(controlplanev1.AddToScheme(scheme))
	utilruntime.Must(capev1.AddToScheme(scheme))
	utilruntime.Must(agentv1.AddToScheme(scheme))

	// Start controller tests after the standard finalizer and pause-condition initialization step.
	clientObjects := make([]client.Object, 0, len(initObjects))
	for _, object := range initObjects {
		objectCopy := object.DeepCopyObject().(client.Object)
		switch objectCopy := objectCopy.(type) {
		case *capev1.ElfCluster:
			if objectCopy.DeletionTimestamp.IsZero() {
				ctrlutil.AddFinalizer(objectCopy, capev1.ClusterFinalizer)
			}
			conditions.Set(objectCopy, metav1.Condition{
				Type:               capiv1.PausedCondition,
				Status:             metav1.ConditionFalse,
				Reason:             capiv1.NotPausedReason,
				ObservedGeneration: objectCopy.Generation,
			})
		case *capev1.ElfMachine:
			if objectCopy.DeletionTimestamp.IsZero() {
				ctrlutil.AddFinalizer(objectCopy, capev1.MachineFinalizer)
			}
			conditions.Set(objectCopy, metav1.Condition{
				Type:               capiv1.PausedCondition,
				Status:             metav1.ConditionFalse,
				Reason:             capiv1.NotPausedReason,
				ObservedGeneration: objectCopy.Generation,
			})
		}
		clientObjects = append(clientObjects, objectCopy)
	}

	clientWithObjects := fake.NewClientBuilder().WithScheme(scheme).WithStatusSubresource(
		&capev1.ElfCluster{},
		&capev1.ElfMachine{},
	).WithObjects(clientObjects...).Build()

	return &context.ControllerManagerContext{
		Client:                  clientWithObjects,
		Scheme:                  scheme,
		Namespace:               ControllerManagerNamespace,
		Name:                    ControllerManagerName,
		LeaderElectionNamespace: LeaderElectionNamespace,
		LeaderElectionID:        LeaderElectionID,
	}
}
