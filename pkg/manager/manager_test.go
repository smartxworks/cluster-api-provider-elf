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

package manager

import (
	goctx "context"
	"net/http"
	"testing"

	"github.com/onsi/gomega"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/cluster-api/controllers/crdmigrator"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	ctrlmgr "sigs.k8s.io/controller-runtime/pkg/manager"

	capev1beta1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta1"
	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/context"
)

func TestNewWithCRDMigrator(t *testing.T) {
	g := gomega.NewWithT(t)
	mapper := meta.NewDefaultRESTMapper([]schema.GroupVersion{apiextensionsv1.SchemeGroupVersion})
	mapper.Add(apiextensionsv1.SchemeGroupVersion.WithKind("CustomResourceDefinition"), meta.RESTScopeRoot)

	_, err := New(t.Context(), Options{
		KubeConfig: &rest.Config{Host: "https://127.0.0.1:1"},
		Options: ctrlmgr.Options{
			MapperProvider: func(_ *rest.Config, _ *http.Client) (meta.RESTMapper, error) {
				return mapper, nil
			},
		},
		AddToManager: func(ctx goctx.Context, _ *context.ControllerManagerContext, mgr ctrlmgr.Manager) error {
			if _, err := mgr.GetScheme().New(capev1beta1.GroupVersion.WithKind("ElfMachine")); err != nil {
				return err
			}
			if _, err := mgr.GetScheme().New(capev1.GroupVersion.WithKind("ElfMachine")); err != nil {
				return err
			}
			return (&crdmigrator.CRDMigrator{
				Client:    mgr.GetClient(),
				APIReader: mgr.GetAPIReader(),
				Config: map[client.Object]crdmigrator.ByObjectConfig{
					&capev1.ElfCluster{}:         {UseCache: true},
					&capev1.ElfMachine{}:         {UseCache: true},
					&capev1.ElfMachineTemplate{}: {UseCache: true},
				},
			}).SetupWithManager(ctx, mgr, controller.Options{MaxConcurrentReconciles: 1})
		},
	})
	g.Expect(err).NotTo(gomega.HaveOccurred())
}
