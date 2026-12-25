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

package main

import (
	goctx "context"
	"flag"
	"fmt"
	"os"
	goruntime "runtime"
	"time"

	"github.com/pkg/errors"
	"github.com/spf13/pflag"
	corev1 "k8s.io/api/core/v1"
	cliflag "k8s.io/component-base/cli/flag"
	"k8s.io/component-base/logs"
	logsv1 "k8s.io/component-base/logs/api/v1"
	"k8s.io/klog/v2"
	"k8s.io/utils/ptr"
	capiv1 "sigs.k8s.io/cluster-api/api/core/v1beta2"
	"sigs.k8s.io/cluster-api/controllers/clustercache"
	"sigs.k8s.io/cluster-api/controllers/crdmigrator"
	"sigs.k8s.io/cluster-api/controllers/remote"
	"sigs.k8s.io/cluster-api/feature"
	"sigs.k8s.io/cluster-api/util/apiwarnings"
	capiflags "sigs.k8s.io/cluster-api/util/flags"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlconfig "sigs.k8s.io/controller-runtime/pkg/config"
	"sigs.k8s.io/controller-runtime/pkg/controller"
	ctrlmgr "sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/controller-runtime/pkg/webhook/conversion"

	capev1 "github.com/smartxworks/cluster-api-provider-elf/api/v1beta2"
	"github.com/smartxworks/cluster-api-provider-elf/controllers"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/config"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/context"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/hostagent"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/manager"
	"github.com/smartxworks/cluster-api-provider-elf/pkg/version"
	webhooksv1beta1 "github.com/smartxworks/cluster-api-provider-elf/webhooks/v1beta1"
	webhooksv1 "github.com/smartxworks/cluster-api-provider-elf/webhooks/v1beta2"
)

var (
	setupLog       = ctrl.Log.WithName("entrypoint")
	logOptions     = logs.NewOptions()
	controllerName = "cluster-api-elf-manager"

	enableContentionProfiling   bool
	leaderElectionLeaseDuration time.Duration
	leaderElectionRenewDeadline time.Duration
	leaderElectionRetryPeriod   time.Duration
	managerOpts                 manager.Options
	restConfigBurst             int
	restConfigQPS               float32
	syncPeriod                  time.Duration
	webhookOpts                 webhook.Options
	watchNamespace              string
	clusterCacheClientQPS       float32
	clusterCacheClientBurst     int

	elfClusterConcurrency         int
	elfMachineConcurrency         int
	elfMachineTemplateConcurrency int
	clusterCacheConcurrency       int
	skipCRDMigrationPhases        []string

	managerOptions = capiflags.ManagerOptions{}

	defaultProfilerAddr     = os.Getenv("PROFILER_ADDR")
	defaultSyncPeriod       = manager.DefaultSyncPeriod
	defaultLeaderElectionID = manager.DefaultLeaderElectionID
	defaultPodName          = manager.DefaultPodName
)

// InitFlags initializes the flags.
func InitFlags(fs *pflag.FlagSet) {
	// Flags specific to CAPE

	fs.StringVar(&managerOpts.LeaderElectionID, "leader-election-id", defaultLeaderElectionID,
		"Name of the config map to use as the locking resource when configuring leader election.")

	flag.StringVar(&managerOpts.LeaderElectionNamespace, "leader-election-namespace", "",
		"Namespace that the controller performs leader election in. If unspecified, the controller will discover which namespace it is running in.",
	)

	fs.IntVar(&elfClusterConcurrency, "max-elfcluster-concurrent-reconciles", 10,
		"Number of ELF clusters to process simultaneously")

	fs.IntVar(&elfMachineConcurrency, "max-elfmachine-concurrent-reconciles", 10,
		"Number of ELF machines to process simultaneously")

	fs.IntVar(&elfMachineTemplateConcurrency, "max-elfmachinetemplate-concurrent-reconciles", 10,
		"Number of ELF machine templates to process simultaneously")

	fs.StringVar(&managerOpts.PodName, "pod-name", defaultPodName,
		"The name of the pod running the controller manager.")

	fs.IntVar(&config.MaxConcurrentVMCreations, "max-concurrent-vm-creations", config.MaxConcurrentVMCreations,
		"The maximum number of concurrent virtual machine creations.")

	fs.DurationVar(&hostagent.JobTimeouts.Default, "host-agent-job-default-timeout", hostagent.JobTimeouts.Default,
		"Default timeout for host agent jobs when a job-specific timeout is not set (duration string).")

	fs.DurationVar(&hostagent.JobTimeouts.ExpandRootPartition, "host-agent-job-expand-root-partition-timeout", hostagent.JobTimeouts.ExpandRootPartition,
		"Timeout for the expand-root-partition host agent job (duration string).")

	fs.DurationVar(&hostagent.JobTimeouts.RestartKubelet, "host-agent-job-restart-kubelet-timeout", hostagent.JobTimeouts.RestartKubelet,
		"Timeout for the restart-kubelet host agent job (duration string).")

	fs.DurationVar(&hostagent.JobTimeouts.SetNetworkDeviceConfig, "host-agent-job-set-network-device-config-timeout", hostagent.JobTimeouts.SetNetworkDeviceConfig,
		"Timeout for the set-network-device-config host agent job (duration string).")

	// Flags common between CAPI and CAPE

	logsv1.AddFlags(logOptions, fs)

	fs.BoolVar(&managerOpts.LeaderElection, "leader-elect", true,
		"Enable leader election for controller manager. Enabling this will ensure there is only one active controller manager.")

	fs.DurationVar(&leaderElectionLeaseDuration, "leader-elect-lease-duration", 15*time.Second,
		"Interval at which non-leader candidates will wait to force acquire leadership (duration string)")

	fs.DurationVar(&leaderElectionRenewDeadline, "leader-elect-renew-deadline", 10*time.Second,
		"Duration that the leading controller manager will retry refreshing leadership before giving up (duration string)")

	fs.DurationVar(&leaderElectionRetryPeriod, "leader-elect-retry-period", 2*time.Second,
		"Duration the LeaderElector clients should wait between tries of actions (duration string)")

	fs.StringVar(&watchNamespace, "namespace", "",
		"Namespace that the controller watches to reconcile cluster-api objects. If unspecified, the controller watches for cluster-api objects across all namespaces.")

	fs.StringVar(&managerOpts.WatchFilterValue, "watch-filter", "",
		fmt.Sprintf("Label value that the controller watches to reconcile cluster-api objects. Label key is always %s. If unspecified, the controller watches for all cluster-api objects.", capiv1.WatchLabel))

	fs.StringVar(&managerOpts.PprofBindAddress, "profiler-address", defaultProfilerAddr,
		"Bind address to expose the pprof profiler (e.g. localhost:6060)")

	fs.BoolVar(&enableContentionProfiling, "contention-profiling", false,
		"Enable block profiling, if profiler-address is set.")

	fs.DurationVar(&syncPeriod, "sync-period", defaultSyncPeriod,
		"The minimum interval at which watched resources are reconciled (e.g. 15m)")

	fs.Float32Var(&restConfigQPS, "kube-api-qps", 20,
		"Maximum queries per second from the controller client to the Kubernetes API server. Defaults to 20")

	fs.IntVar(&restConfigBurst, "kube-api-burst", 30,
		"Maximum number of queries that should be allowed in one burst from the controller client to the Kubernetes API server. Default 30")

	fs.Float32Var(&clusterCacheClientQPS, "clustercache-client-qps", 20,
		"Maximum queries per second from the cluster cache clients to the Kubernetes API server of workload clusters.")

	fs.IntVar(&clusterCacheClientBurst, "clustercache-client-burst", 30,
		"Maximum number of queries that should be allowed in one burst from the cluster cache clients to the Kubernetes API server of workload clusters.")

	fs.IntVar(&clusterCacheConcurrency, "clustercache-concurrency", 100,
		"Number of clusters to process simultaneously")

	fs.StringSliceVar(&skipCRDMigrationPhases, "skip-crd-migration-phases", []string{},
		"List of CRD migration phases to skip. Valid values are: StorageVersionMigration, CleanupManagedFields.")

	fs.IntVar(&webhookOpts.Port, "webhook-port", 9443,
		"Webhook Server port.")

	fs.StringVar(&webhookOpts.CertDir, "webhook-cert-dir", "/tmp/k8s-webhook-server/serving-certs/",
		"Webhook cert dir.")

	fs.StringVar(&webhookOpts.CertName, "webhook-cert-name", "tls.crt",
		"Webhook cert name.")

	fs.StringVar(&webhookOpts.KeyName, "webhook-key-name", "tls.key",
		"Webhook key name.")

	fs.StringVar(&managerOpts.HealthProbeBindAddress, "health-addr", ":9440",
		"The address the health endpoint binds to.",
	)

	capiflags.AddManagerOptions(fs, &managerOptions)
	feature.MutableGates.AddFlag(fs)
}

// Add RBAC for the authorized diagnostics endpoint.
// +kubebuilder:rbac:groups=authentication.k8s.io,resources=tokenreviews,verbs=create
// +kubebuilder:rbac:groups=authorization.k8s.io,resources=subjectaccessreviews,verbs=create

func main() {
	setupLog.Info("Creating controller manager", "capeVersion", version.CAPEVersion(), "version", version.Get().String())

	InitFlags(pflag.CommandLine)
	pflag.CommandLine.AddGoFlagSet(flag.CommandLine)
	pflag.CommandLine.SetNormalizeFunc(cliflag.WordSepNormalizeFunc)
	// Set log level 2 as default.
	if err := pflag.CommandLine.Set("v", "2"); err != nil {
		setupLog.Error(err, "failed to set log level: %v")
		os.Exit(1)
	}
	pflag.Parse()

	if err := logsv1.ValidateAndApply(logOptions, nil); err != nil {
		setupLog.Error(err, "unable to start manager")
		os.Exit(1)
	}

	// klog.Background will automatically use the right logger.
	ctrl.SetLogger(klog.Background())

	managerOpts.KubeConfig = ctrl.GetConfigOrDie()
	managerOpts.KubeConfig.QPS = restConfigQPS
	managerOpts.KubeConfig.Burst = restConfigBurst
	managerOpts.KubeConfig.UserAgent = remote.DefaultClusterAPIUserAgent(controllerName)
	managerOpts.KubeConfig.WarningHandler = apiwarnings.DefaultHandler(klog.Background().WithName("API Server Warning"))

	if err := manager.ConfigureSecretCaching(&managerOpts); err != nil {
		setupLog.Error(err, "failed to configure Secret caching")
		os.Exit(1)
	}

	if watchNamespace != "" {
		managerOpts.Cache.DefaultNamespaces = map[string]cache.Config{
			watchNamespace: {},
		}
	}

	if enableContentionProfiling {
		goruntime.SetBlockProfileRate(1)
	}

	setupLog.Info(fmt.Sprintf("Feature gates: %+v\n", feature.Gates))

	managerOpts.Cache.SyncPeriod = &syncPeriod
	managerOpts.LeaseDuration = &leaderElectionLeaseDuration
	managerOpts.RenewDeadline = &leaderElectionRenewDeadline
	managerOpts.RetryPeriod = &leaderElectionRetryPeriod

	// Create a function that adds all of the controllers and webhooks to the manager.
	addToManager := func(ctx goctx.Context, ctrlMgrCtx *context.ControllerManagerContext, mgr ctrlmgr.Manager) error {
		mgr.GetWebhookServer().Register("/convert", conversion.NewWebhookHandler(mgr.GetScheme(), mgr.GetConverterRegistry()))
		if os.Getenv("ENABLE_WEBHOOKS") != "false" {
			if err := (&webhooksv1beta1.ElfMachineTemplateValidator{}).SetupWebhookWithManager(mgr); err != nil {
				return err
			}
			if err := (&webhooksv1.ElfMachineValidator{Client: mgr.GetClient()}).SetupWebhookWithManager(mgr); err != nil {
				return err
			}
			if err := (&webhooksv1.ElfMachineTemplateValidator{}).SetupWebhookWithManager(mgr); err != nil {
				return err
			}

			if err := (&webhooksv1beta1.ElfMachineValidator{
				Client: mgr.GetClient(),
			}).SetupWebhookWithManager(mgr); err != nil {
				return err
			}

			if err := (&webhooksv1beta1.ElfMachineMutation{
				Client: mgr.GetClient(),
				Logger: mgr.GetLogger().WithName("ElfMachineMutation"),
			}).SetupWebhookWithManager(mgr); err != nil {
				return err
			}

			if err := (&webhooksv1beta1.ElfMachineTemplateMutation{
				Client: mgr.GetClient(),
				Logger: mgr.GetLogger().WithName("ElfMachineTemplateMutation"),
			}).SetupWebhookWithManager(mgr); err != nil {
				return err
			}
			if err := (&webhooksv1.ElfMachineMutation{Client: mgr.GetClient(), Logger: mgr.GetLogger().WithName("ElfMachineV1Beta2Mutation")}).SetupWebhookWithManager(mgr); err != nil {
				return err
			}
			if err := (&webhooksv1.ElfMachineTemplateMutation{}).SetupWebhookWithManager(mgr); err != nil {
				return err
			}
		}

		if os.Getenv("ENABLE_CONTROLLERS") != "false" {
			clusterCache, err := setupClusterCache(ctx, mgr)
			if err != nil {
				return err
			}

			if err := controllers.AddClusterControllerToManager(ctx, ctrlMgrCtx, mgr, controller.Options{MaxConcurrentReconciles: elfClusterConcurrency}); err != nil {
				return err
			}

			if err := controllers.AddMachineControllerToManager(ctx, ctrlMgrCtx, mgr, clusterCache, controller.Options{MaxConcurrentReconciles: elfMachineConcurrency}); err != nil {
				return err
			}
		}

		return nil
	}

	tlsOptions, metricsOptions, err := capiflags.GetManagerOptions(managerOptions)
	if err != nil {
		setupLog.Error(err, "Unable to start manager: invalid flags")
		os.Exit(1)
	}
	webhookOpts.TLSOpts = tlsOptions
	managerOpts.WebhookServer = webhook.NewServer(webhookOpts)
	managerOpts.AddToManager = addToManager
	managerOpts.Metrics = *metricsOptions
	managerOpts.Controller = ctrlconfig.Controller{
		UsePriorityQueue: ptr.To[bool](feature.Gates.Enabled(feature.PriorityQueue)),
	}

	// Set up the context that's going to be used in controllers and for the manager.
	ctx := ctrl.SetupSignalHandler()

	mgr, err := manager.New(ctx, managerOpts)
	if err != nil {
		setupLog.Error(err, "failed to create controller manager")
		os.Exit(1)
	}

	crdMigratorSkipPhases := make([]crdmigrator.Phase, 0, len(skipCRDMigrationPhases))
	for _, phase := range skipCRDMigrationPhases {
		crdMigratorSkipPhases = append(crdMigratorSkipPhases, crdmigrator.Phase(phase))
	}
	if err := (&crdmigrator.CRDMigrator{
		Client:                 mgr.GetClient(),
		APIReader:              mgr.GetAPIReader(),
		SkipCRDMigrationPhases: crdMigratorSkipPhases,
		Config: map[client.Object]crdmigrator.ByObjectConfig{
			&capev1.ElfCluster{}:         {UseCache: true, UseStatusForStorageVersionMigration: false},
			&capev1.ElfMachine{}:         {UseCache: true, UseStatusForStorageVersionMigration: false},
			&capev1.ElfMachineTemplate{}: {UseCache: true, UseStatusForStorageVersionMigration: false},
		},
	}).SetupWithManager(ctx, mgr, controller.Options{MaxConcurrentReconciles: 1}); err != nil {
		setupLog.Error(err, "Unable to create controller", "controller", "CRDMigrator")
		os.Exit(1)
	}

	setupChecks(mgr)

	setupLog.Info("Starting controller manager")
	if err := mgr.Start(ctx); err != nil {
		setupLog.Error(err, "failed to run controller manager")
		os.Exit(1)
	}
}

func setupChecks(mgr ctrlmgr.Manager) {
	if err := mgr.AddReadyzCheck("webhook", mgr.GetWebhookServer().StartedChecker()); err != nil {
		setupLog.Error(err, "unable to create ready check")
		os.Exit(1)
	}
	if err := mgr.AddHealthzCheck("webhook", mgr.GetWebhookServer().StartedChecker()); err != nil {
		setupLog.Error(err, "unable to create health check")
		os.Exit(1)
	}
}

func setupClusterCache(ctx goctx.Context, mgr ctrl.Manager) (clustercache.ClusterCache, error) {
	secretCachingClient, err := client.New(mgr.GetConfig(), client.Options{
		HTTPClient: mgr.GetHTTPClient(),
		Cache: &client.CacheOptions{
			Reader: mgr.GetCache(),
		},
	})
	if err != nil {
		return nil, errors.Wrapf(err, "failed to create secret caching client")
	}

	clusterCache, err := clustercache.SetupWithManager(ctx, mgr, clustercache.Options{
		SecretClient: secretCachingClient,
		Cache: clustercache.CacheOptions{
			Indexes: []clustercache.CacheOptionsIndex{clustercache.NodeProviderIDIndex},
		},
		Client: clustercache.ClientOptions{
			QPS:       clusterCacheClientQPS,
			Burst:     clusterCacheClientBurst,
			UserAgent: remote.DefaultClusterAPIUserAgent(controllerName),
			Cache: clustercache.ClientCacheOptions{
				DisableFor: []client.Object{
					&corev1.Pod{},
				},
			},
		},
		WatchFilterValue: managerOpts.WatchFilterValue,
	}, controller.Options{MaxConcurrentReconciles: clusterCacheConcurrency})
	if err != nil {
		return nil, errors.Wrapf(err, "failed to create ClusterCache")
	}

	return clusterCache, nil
}
