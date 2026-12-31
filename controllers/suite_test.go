/*
Copyright 2021.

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
	"flag"
	"fmt"
	"os"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	cgscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/klog/v2"
	capiv1beta1 "sigs.k8s.io/cluster-api/api/core/v1beta1"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/controllers/clustercache"
	"sigs.k8s.io/cluster-api/controllers/remote"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller"

	capev1beta1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta1"
	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/context"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/manager"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/service"
	capeconditions "github.com/smartxworks/cluster-api-provider-elf/pkg/util/conditions"
	"github.com/smartxworks/cluster-api-provider-elf/test/helpers"
)

const (
	timeout = time.Second * 10
)

var (
	testEnv         *helpers.TestEnvironment
	clusterCache    clustercache.ClusterCache
	ctx             = ctrl.SetupSignalHandler()
	unexpectedError = errors.New("unexpected error")
)

func TestControllers(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Controller Suite")
}

func TestMain(m *testing.M) {
	code := 0

	defer func() {
		os.Exit(code)
	}()

	setup()

	defer teardown()

	code = m.Run()
}

func setup() {
	var err error

	// set log
	klog.InitFlags(nil)
	if err := flag.Set("logtostderr", "false"); err != nil {
		panic(errors.Wrapf(err, "Error setting logtostderr flag"))
	}
	if err := flag.Set("v", "6"); err != nil {
		panic(errors.Wrapf(err, "Error setting v flag"))
	}
	if err := flag.Set("alsologtostderr", "false"); err != nil {
		panic(errors.Wrapf(err, "Error setting alsologtostderr flag"))
	}

	utilruntime.Must(capev1beta1.AddToScheme(cgscheme.Scheme))
	utilruntime.Must(capev1.AddToScheme(cgscheme.Scheme))
	utilruntime.Must(capiv1beta1.AddToScheme(cgscheme.Scheme))
	utilruntime.Must(capiv1.AddToScheme(cgscheme.Scheme))

	testEnv = helpers.NewTestEnvironment(ctx)

	// Set kubeconfig.
	os.Setenv("KUBECONFIG", testEnv.Kubeconfig)

	go func() {
		fmt.Println("Starting the manager")
		if err := testEnv.StartManager(ctx); err != nil {
			panic(fmt.Sprintf("failed to start the envtest manager: %v", err))
		}
	}()
	<-testEnv.Elected()
	testEnv.WaitForWebhooks(ctx)

	// create manager pod namespace
	ns := &corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name: manager.DefaultPodNamespace,
		},
	}
	if err := testEnv.CreateAndWait(ctx, ns); err != nil {
		panic("unable to create controller namespace")
	}

	controllerOpts := controller.Options{MaxConcurrentReconciles: 10}

	clusterCache, err = clustercache.SetupWithManager(ctx, testEnv.Manager, clustercache.Options{
		SecretClient: testEnv.GetClient(),
		Cache: clustercache.CacheOptions{
			Indexes: []clustercache.CacheOptionsIndex{clustercache.NodeProviderIDIndex},
		},
		Client: clustercache.ClientOptions{
			UserAgent: remote.DefaultClusterAPIUserAgent("test-controller-manager"),
			Cache: clustercache.ClientCacheOptions{
				DisableFor: []client.Object{
					&corev1.Pod{},
				},
			},
		},
	}, controllerOpts)
	if err != nil {
		panic(fmt.Sprintf("Failed to create ClusterCache: %v", err))
	}
	go func() {
		<-ctx.Done()
		clusterCache.(interface{ Shutdown() }).Shutdown()
	}()
	// Setting ConnectionCreationRetryInterval to 2 seconds, otherwise client creation is
	// only retried every 30s. If we get unlucky tests are then failing with timeout.
	clusterCache.(interface{ SetConnectionCreationRetryInterval(interval time.Duration) }).
		SetConnectionCreationRetryInterval(2 * time.Second)

	if err := AddClusterControllerToManager(ctx, testEnv.GetControllerManagerContext(), testEnv.Manager, controllerOpts); err != nil {
		panic(fmt.Sprintf("unable to setup ElfCluster controller: %v", err))
	}
	if err := AddMachineControllerToManager(ctx, testEnv.GetControllerManagerContext(), testEnv.Manager, clusterCache, controllerOpts); err != nil {
		panic(fmt.Sprintf("unable to setup ElfMachine controller: %v", err))
	}
}

func teardown() {
	if err := testEnv.Stop(); err != nil {
		panic(fmt.Sprintf("failed to stop envtest: %v", err))
	}
}

func newMachineContext(
	elfCluster *capev1.ElfCluster, cluster *capiv1.Cluster,
	elfMachine *capev1.ElfMachine, machine *capiv1.Machine,
	vmService service.VMService) *context.MachineContext {
	return &context.MachineContext{
		Cluster:    cluster,
		ElfCluster: elfCluster,
		Machine:    machine,
		ElfMachine: elfMachine,
		VMService:  vmService,
	}
}

type conditionAssertion struct {
	conditionType string
	status        metav1.ConditionStatus
	reason        string
}

func expectConditions(getter capeconditions.Getter, expected []conditionAssertion) {
	Expect(len(getter.GetConditions())).To(BeNumerically(">=", len(expected)), "number of conditions")
	for _, c := range expected {
		actual := capeconditions.Get(getter, c.conditionType)
		Expect(actual).To(Not(BeNil()))
		Expect(actual.Type).To(Equal(c.conditionType))
		Expect(actual.Status).To(Equal(c.status))
		Expect(actual.Reason).To(Equal(c.reason))
	}
}
