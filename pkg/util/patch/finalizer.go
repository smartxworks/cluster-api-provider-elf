/*
Copyright 2023.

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

package patch

import (
	goctx "context"

	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlutil "sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

// AddFinalizerWithOptimisticLock adds a finalizer to the specified object
// and saves it by using resourceVersion optimistic lock.
func AddFinalizerWithOptimisticLock(ctx goctx.Context, c client.Client, obj client.Object, finalizer string) (finalizerAdded bool, err error) {
	if !obj.GetDeletionTimestamp().IsZero() || ctrlutil.ContainsFinalizer(obj, finalizer) {
		return false, nil
	}

	modifiedObj := obj.DeepCopyObject().(client.Object)
	ctrlutil.AddFinalizer(modifiedObj, finalizer)
	if err := c.Patch(ctx, modifiedObj, client.MergeFromWithOptions(obj, client.MergeFromWithOptimisticLock{})); err != nil {
		return false, err
	}

	return true, nil
}
