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

package nova_test

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2" //revive:disable:dot-imports
	. "github.com/onsi/gomega"    //revive:disable:dot-imports
	"go.uber.org/zap/zapcore"

	networkv1 "github.com/k8snetworkplumbingwg/network-attachment-definition-client/pkg/apis/k8s.cni.cncf.io/v1"
	memcachedv1 "github.com/openstack-k8s-operators/infra-operator/apis/memcached/v1beta1"
	admissionv1beta1 "k8s.io/api/admission/v1beta1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	rabbitmqv1 "github.com/openstack-k8s-operators/infra-operator/apis/rabbitmq/v1beta1"
	keystonev1 "github.com/openstack-k8s-operators/keystone-operator/api/v1beta1"
	test "github.com/openstack-k8s-operators/lib-common/modules/test"
	mariadbv1 "github.com/openstack-k8s-operators/mariadb-operator/api/v1beta1"
	novav1 "github.com/openstack-k8s-operators/nova-operator/api/nova/v1beta1"
	controllers "github.com/openstack-k8s-operators/nova-operator/internal/controller/nova"
	webhookv1beta1 "github.com/openstack-k8s-operators/nova-operator/internal/webhook/nova/v1beta1"

	infra_test "github.com/openstack-k8s-operators/infra-operator/apis/test/helpers"
	topologyv1 "github.com/openstack-k8s-operators/infra-operator/apis/topology/v1beta1"
	keystone_test "github.com/openstack-k8s-operators/keystone-operator/api/test/helpers"
	common_test "github.com/openstack-k8s-operators/lib-common/modules/common/test/helpers"
	mariadb_test "github.com/openstack-k8s-operators/mariadb-operator/api/test/helpers"
	//+kubebuilder:scaffold:imports
)

// These tests use Ginkgo (BDD-style Go testing framework). Refer to
// http://onsi.github.io/ginkgo/ to learn more about Ginkgo.

var (
	cfg       *rest.Config
	k8sClient client.Client
	testEnv   *envtest.Environment
	ctx       context.Context
	cancel    context.CancelFunc
	logger    logr.Logger
	th        *common_test.TestHelper
	keystone  *keystone_test.TestHelper
	mariadb   *mariadb_test.TestHelper
	infra     *infra_test.TestHelper
	novaNames NovaNames
	cell0     CellNames
	cell1     CellNames
	cell2     CellNames
	cell3     CellNames
)

func TestAPIs(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Controller Suite")
}

// Delete owners first so their reconcilers cannot recreate dependent CRs.
var novaResourceKinds = []string{
	"Nova", "NovaCell", "NovaAPI", "NovaCompute", "NovaConductor",
	"NovaMetadata", "NovaNoVNCProxy", "NovaScheduler",
}

func listNovaResources(listCtx context.Context, namespace, kind string) (*metav1.PartialObjectMetadataList, error) {
	list := &metav1.PartialObjectMetadataList{}
	list.SetGroupVersionKind(novav1.GroupVersion.WithKind(kind + "List"))
	err := k8sClient.List(listCtx, list, client.InNamespace(namespace))
	return list, err
}

func assertNoRemainingNovaResources(namespace string) {
	var remaining []string
	for _, kind := range novaResourceKinds {
		list, err := listNovaResources(ctx, namespace, kind)
		Expect(err).NotTo(HaveOccurred(), "listing %s in %s", kind, namespace)
		for _, item := range list.Items {
			remaining = append(remaining, fmt.Sprintf("%s/%s", kind, item.Name))
		}
	}
	Expect(remaining).To(BeEmpty(), "Nova resources remain after cleanup in namespace %s", namespace)
}

var _ = BeforeSuite(func() {
	logf.SetLogger(zap.New(zap.WriteTo(GinkgoWriter), zap.UseDevMode(true), func(o *zap.Options) {
		o.Development = true
		o.TimeEncoder = zapcore.ISO8601TimeEncoder
	}))

	ctx, cancel = context.WithCancel(context.TODO())

	const gomod = "../../../go.mod"

	keystoneCRDs, err := test.GetCRDDirFromModule(
		"github.com/openstack-k8s-operators/keystone-operator/api", gomod, "bases")
	Expect(err).ShouldNot(HaveOccurred())
	mariadbCRDs, err := test.GetCRDDirFromModule(
		"github.com/openstack-k8s-operators/mariadb-operator/api", gomod, "bases")
	Expect(err).ShouldNot(HaveOccurred())
	rabbitCRDs, err := test.GetCRDDirFromModule(
		"github.com/openstack-k8s-operators/infra-operator/apis", gomod, "bases")
	Expect(err).ShouldNot(HaveOccurred())
	// NOTE(gibi): there are packages where the CRD directory has other
	// yamls files as well, then we need to specify the exact file to load
	networkv1CRD, err := test.GetCRDDirFromModule(
		"github.com/k8snetworkplumbingwg/network-attachment-definition-client", gomod, "artifacts/networks-crd.yaml")
	Expect(err).ShouldNot(HaveOccurred())

	By("bootstrapping test environment")
	testEnv = &envtest.Environment{
		CRDDirectoryPaths: []string{
			filepath.Join("..", "..", "..", "config", "crd", "bases"),
			// NOTE(gibi): we need to list all the external CRDs our operator depends on
			mariadbCRDs,
			keystoneCRDs,
			rabbitCRDs,
		},
		// Increase this to 60 or 120 seconds for the single-core run
		ControlPlaneStartTimeout: 120 * time.Second,
		// Give it plenty of time to wind down (e.g., 60-120 seconds)
		ControlPlaneStopTimeout: 120 * time.Second,
		CRDInstallOptions: envtest.CRDInstallOptions{
			Paths: []string{
				networkv1CRD,
			},
		},
		ErrorIfCRDPathMissing: true,
		WebhookInstallOptions: envtest.WebhookInstallOptions{
			Paths: []string{filepath.Join("..", "..", "..", "config", "webhook")},
			// NOTE(gibi): if localhost is resolved to ::1 (ipv6) then starting
			// the webhook fails as it try to parse the address as ipv4 and
			// failing on the colons in ::1
			LocalServingHost: "127.0.0.1",
		},
		ControlPlane: envtest.ControlPlane{
			APIServer: &envtest.APIServer{
				Args: []string{
					"--service-cluster-ip-range=10.0.0.0/12", // 65k+ IPs
					"--disable-admission-plugins=ResourceQuota,ServiceAccount,NamespaceLifecycle",
				},
			},
		},
	}

	// cfg is defined in this file globally.
	cfg, err = testEnv.Start()
	Expect(err).NotTo(HaveOccurred())
	Expect(cfg).NotTo(BeNil())

	// NOTE(gibi): Need to add all API schemas our operator can own.
	// this includes external scheme like mariadb otherwise the
	// reconciler loop will silently not start
	// TODO(sean): factor this out to a common function.
	err = novav1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = mariadbv1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = keystonev1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = corev1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = appsv1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = rabbitmqv1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = networkv1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = rbacv1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = admissionv1beta1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = memcachedv1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = topologyv1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())

	//+kubebuilder:scaffold:scheme

	logger = ctrl.Log.WithName("---Test---")

	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme.Scheme})
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient).NotTo(BeNil())

	th = common_test.NewTestHelper(ctx, k8sClient, timeout, interval, logger)
	Expect(th).NotTo(BeNil())
	keystone = keystone_test.NewTestHelper(ctx, k8sClient, timeout, interval, logger)
	Expect(keystone).NotTo(BeNil())
	mariadb = mariadb_test.NewTestHelper(ctx, k8sClient, timeout, interval, logger)
	Expect(mariadb).NotTo(BeNil())
	infra = infra_test.NewTestHelper(ctx, k8sClient, timeout, interval, logger)
	Expect(infra).NotTo(BeNil())

	// Start the controller-manager in a goroutine
	webhookInstallOptions := &testEnv.WebhookInstallOptions
	k8sManager, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme: scheme.Scheme,
		Metrics: metricsserver.Options{
			BindAddress: "0",
		},
		WebhookServer: webhook.NewServer(
			webhook.Options{
				Host:    webhookInstallOptions.LocalServingHost,
				Port:    webhookInstallOptions.LocalServingPort,
				CertDir: webhookInstallOptions.LocalServingCertDir,
			}),
		LeaderElection: false,
	})
	Expect(err).ToNot(HaveOccurred())

	kclient, err := kubernetes.NewForConfig(cfg)
	Expect(err).ToNot(HaveOccurred(), "failed to create kclient")

	reconcilers := controllers.NewReconcilers(k8sManager, kclient)
	// NOTE(gibi): During envtest we simulate success of tasks (e.g Job,
	// Deployment, DB) so we can speed up the test execution by reducing the
	// time we wait before we reconcile when a task is running.
	reconcilers.OverrideRequeueTimeout(time.Duration(10) * time.Millisecond)
	err = reconcilers.Setup(k8sManager, ctrl.Log.WithName("testSetup"))
	Expect(err).ToNot(HaveOccurred())

	// Acquire environmental defaults and initialize operator defaults with them
	novav1.SetupDefaults()

	err = webhookv1beta1.SetupNovaWebhookWithManager(k8sManager)
	Expect(err).NotTo(HaveOccurred())
	err = webhookv1beta1.SetupNovaAPIWebhookWithManager(k8sManager)
	Expect(err).NotTo(HaveOccurred())
	err = webhookv1beta1.SetupNovaCellWebhookWithManager(k8sManager)
	Expect(err).NotTo(HaveOccurred())
	err = webhookv1beta1.SetupNovaConductorWebhookWithManager(k8sManager)
	Expect(err).NotTo(HaveOccurred())
	err = webhookv1beta1.SetupNovaMetadataWebhookWithManager(k8sManager)
	Expect(err).NotTo(HaveOccurred())
	err = webhookv1beta1.SetupNovaNoVNCProxyWebhookWithManager(k8sManager)
	Expect(err).NotTo(HaveOccurred())
	err = webhookv1beta1.SetupNovaSchedulerWebhookWithManager(k8sManager)
	Expect(err).NotTo(HaveOccurred())
	err = webhookv1beta1.SetupNovaComputeWebhookWithManager(k8sManager)
	Expect(err).NotTo(HaveOccurred())

	go func() {
		defer GinkgoRecover()
		err = k8sManager.Start(ctx)
		Expect(err).ToNot(HaveOccurred(), "failed to run manager")
	}()

	// wait for the webhook server to get ready
	dialer := &net.Dialer{Timeout: time.Duration(10) * time.Second}
	addrPort := fmt.Sprintf("%s:%d", webhookInstallOptions.LocalServingHost, webhookInstallOptions.LocalServingPort)
	Eventually(func() error {
		conn, err := tls.DialWithDialer(dialer, "tcp", addrPort, &tls.Config{InsecureSkipVerify: true}) // #nosec G402
		if err != nil {
			return err
		}
		_ = conn.Close() // Ignore close error in test
		return nil
	}).Should(Succeed())
})

var _ = AfterSuite(func() {
	By("tearing down the test environment")
	cancel()
	err := testEnv.Stop()
	Expect(err).NotTo(HaveOccurred())
})

var _ = BeforeEach(func() {
	// NOTE(gibi): We need to create a unique namespace for each test run
	// as namespaces cannot be deleted in a locally running envtest. See
	// https://book.kubebuilder.io/reference/envtest.html#namespace-usage-limitation
	namespace := uuid.New().String()
	th.CreateNamespace(namespace)
	// We still request the delete of the Namespace to properly cleanup if
	// we run the test in an existing cluster.
	DeferCleanup(th.DeleteNamespace, namespace)
	// Check for leaked Nova* CRs the test case should have cleaned up. Leaking
	// these CRs could trigger reconciles in the operator during later test
	// cases causing interference or excessive logging that in turn leads to
	// excessive memory usage.
	DeferCleanup(assertNoRemainingNovaResources, namespace)

	// We need to limit the length of the name of the Nova CR as the operator generates names
	// for the sub CRs from this name as a prefix.
	// E.g. <nova-CR-name>-<cell name>-metadata-internal
	// K8s limits the name of a CR to 63 chars so we can easily hit that limit with uuids as names
	// here.
	novaName := types.NamespacedName{
		Namespace: namespace,
		Name:      uuid.New().String()[:25],
	}

	novaNames = GetNovaNames(novaName, []string{"cell0", "cell1", "cell2", "cell3"})
	cell0 = novaNames.Cells["cell0"]
	cell1 = novaNames.Cells["cell1"]
	cell2 = novaNames.Cells["cell2"]
	cell3 = novaNames.Cells["cell3"]
})
