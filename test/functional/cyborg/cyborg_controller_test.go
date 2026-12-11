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
package cyborg_test

import (
	"errors"
	"fmt"

	. "github.com/onsi/ginkgo/v2" //revive:disable:dot-imports
	. "github.com/onsi/gomega"    //revive:disable:dot-imports

	//revive:disable-next-line:dot-imports
	. "github.com/openstack-k8s-operators/lib-common/modules/common/test/helpers"

	corev1 "k8s.io/api/core/v1"
	k8s_errors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	keystonev1 "github.com/openstack-k8s-operators/keystone-operator/api/v1beta1"
	common_tls "github.com/openstack-k8s-operators/lib-common/modules/common/tls"
	mariadbv1 "github.com/openstack-k8s-operators/mariadb-operator/api/v1beta1"

	"github.com/openstack-k8s-operators/lib-common/modules/common/condition"
	cyborgv1beta1 "github.com/openstack-k8s-operators/nova-operator/api/cyborg/v1beta1"
)

const (
	CyborgSecretName            = "osp-secret"
	CyborgContainerImage        = "test://cyborg-api"
	CyborgConductorImage        = "test://cyborg-conductor"
	CyborgAgentImage            = "test://cyborg-agent"
	CyborgPasswordSelectorValue = "CyborgPassword"
)

type CyborgNames struct {
	CyborgName               types.NamespacedName
	MariaDBServiceName       types.NamespacedName
	MariaDBDatabaseName      types.NamespacedName
	MariaDBAccountName       types.NamespacedName
	TransportURLName         types.NamespacedName
	KeystoneServiceName      types.NamespacedName
	KeystoneAPIName          types.NamespacedName
	KeystoneEndpointName     types.NamespacedName
	DBSyncJobName            types.NamespacedName
	ConfigDataName           types.NamespacedName
	SubLevelSecretName       types.NamespacedName
	ServiceAccountName       types.NamespacedName
	RoleName                 types.NamespacedName
	RoleBindingName          types.NamespacedName
	APIName                  types.NamespacedName
	APIStatefulSetName       types.NamespacedName
	ConductorName            types.NamespacedName
	ConductorStatefulSetName types.NamespacedName
	ConductorConfigDataName  types.NamespacedName
	AgentConfigSecretName    types.NamespacedName
}

func GetCyborgNames(cyborgName types.NamespacedName) CyborgNames {
	return CyborgNames{
		CyborgName: cyborgName,
		MariaDBServiceName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      "openstack",
		},
		MariaDBDatabaseName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      "cyborg",
		},
		MariaDBAccountName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      "cyborg",
		},
		TransportURLName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      cyborgName.Name + "-cyborg-transport",
		},
		KeystoneServiceName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      "cyborg",
		},
		KeystoneEndpointName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      "cyborg",
		},
		DBSyncJobName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      cyborgName.Name + "-db-sync",
		},
		ConfigDataName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      cyborgName.Name + "-config-data",
		},
		SubLevelSecretName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      cyborgName.Name,
		},
		ServiceAccountName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      "cyborg-" + cyborgName.Name,
		},
		RoleName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      "cyborg-" + cyborgName.Name + "-role",
		},
		RoleBindingName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      "cyborg-" + cyborgName.Name + "-rolebinding",
		},
		APIName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      cyborgName.Name + "-api",
		},
		APIStatefulSetName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      cyborgName.Name + "-api",
		},
		ConductorName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      cyborgName.Name + "-conductor",
		},
		ConductorStatefulSetName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      cyborgName.Name + "-conductor",
		},
		ConductorConfigDataName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      cyborgName.Name + "-conductor-config-data",
		},
		AgentConfigSecretName: types.NamespacedName{
			Namespace: cyborgName.Namespace,
			Name:      cyborgName.Name + "-agent-config",
		},
	}
}

var _ = Describe("Cyborg controller", func() {
	When("a Cyborg CR is created with minimal spec", func() {
		BeforeEach(func() {
			DeferCleanup(
				DeleteInstanceWithDependents,
				CreateCyborg(cyborgNames.CyborgName, GetDefaultCyborgSpec()),
			)
		})

		It("initializes status conditions", func() {
			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				g.Expect(cyborg.Status.Conditions).NotTo(BeNil())
				g.Expect(cyborg.Status.Conditions.Has(condition.ReadyCondition)).To(BeTrue())
				g.Expect(cyborg.Status.Conditions.Has(condition.DBReadyCondition)).To(BeTrue())
				g.Expect(cyborg.Status.Conditions.Has(cyborgv1beta1.CyborgRabbitMQTransportURLReadyCondition)).To(BeTrue())
				g.Expect(cyborg.Status.Conditions.Has(condition.InputReadyCondition)).To(BeTrue())
				g.Expect(cyborg.Status.Conditions.Has(condition.ServiceConfigReadyCondition)).To(BeTrue())
				g.Expect(cyborg.Status.Conditions.Has(condition.DBSyncReadyCondition)).To(BeTrue())
				g.Expect(cyborg.Status.Conditions.Has(condition.KeystoneServiceReadyCondition)).To(BeTrue())
				g.Expect(cyborg.Status.Conditions.Has(cyborgv1beta1.CyborgAPIReadyCondition)).To(BeTrue())
				g.Expect(cyborg.Status.Conditions.Has(cyborgv1beta1.CyborgAgentConfigReadyCondition)).To(BeTrue())
			}, timeout, interval).Should(Succeed())
		})

		It("creates the RBAC resources", func() {
			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.ServiceAccountReadyCondition,
				corev1.ConditionTrue,
			)
			sa := th.GetServiceAccount(cyborgNames.ServiceAccountName)
			Expect(sa).NotTo(BeNil())

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.RoleReadyCondition,
				corev1.ConditionTrue,
			)
			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.RoleBindingReadyCondition,
				corev1.ConditionTrue,
			)
			role := th.GetRole(cyborgNames.RoleName)
			Expect(role.Rules).To(HaveLen(1))
			binding := th.GetRoleBinding(cyborgNames.RoleBindingName)
			Expect(binding.RoleRef.Name).To(Equal(role.Name))
			Expect(binding.Subjects).To(HaveLen(1))
			Expect(binding.Subjects[0].Name).To(Equal(sa.Name))
		})

		It("sets the ObservedGeneration on the status", func() {
			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				g.Expect(cyborg.Status.ObservedGeneration).To(Equal(cyborg.Generation))
			}, timeout, interval).Should(Succeed())
		})
	})

	When("a Cyborg CR is created with all required prerequisites", func() {
		BeforeEach(func() {
			serviceSpec := corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 3306}}}
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgSecret(cyborgNames.CyborgName.Namespace))
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgMessageBusSecret(cyborgNames))
			DeferCleanup(
				mariadb.DeleteDBService,
				mariadb.CreateDBService(
					cyborgNames.MariaDBServiceName.Namespace,
					cyborgNames.MariaDBServiceName.Name,
					serviceSpec,
				),
			)

			account, secret := mariadb.CreateMariaDBAccountAndSecret(
				cyborgNames.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
			DeferCleanup(k8sClient.Delete, ctx, account)
			DeferCleanup(k8sClient.Delete, ctx, secret)

			cyborgNames.KeystoneAPIName = CreateKeystoneAPIForCyborg(cyborgNames.CyborgName.Namespace)
			DeferCleanup(keystone.DeleteKeystoneAPI, cyborgNames.KeystoneAPIName)

			DeferCleanup(
				DeleteInstanceWithDependents,
				CreateCyborg(cyborgNames.CyborgName, GetDefaultCyborgSpec()),
			)
		})

		It("creates a MariaDBDatabase and MariaDBAccount", func() {
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBDatabaseCompleted(cyborgNames.MariaDBDatabaseName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.DBReadyCondition,
				corev1.ConditionTrue,
			)
		})

		It("creates a RabbitMQ TransportURL", func() {
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBDatabaseCompleted(cyborgNames.MariaDBDatabaseName)
			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				cyborgv1beta1.CyborgRabbitMQTransportURLReadyCondition,
				corev1.ConditionTrue,
			)
		})

		It("creates a sub-level secret with the required data", func() {
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBDatabaseCompleted(cyborgNames.MariaDBDatabaseName)
			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)

			Eventually(func(g Gomega) {
				secret := th.GetSecret(cyborgNames.SubLevelSecretName)
				g.Expect(secret.Data).To(HaveKey(CyborgPasswordSelectorValue))
				g.Expect(secret.Data).To(HaveKey("transport_url"))
				g.Expect(secret.Data).To(HaveKey("database_account"))
				g.Expect(secret.Data).To(HaveKey("database_username"))
				g.Expect(secret.Data).To(HaveKey("database_password"))
				g.Expect(secret.Data).To(HaveKey("database_hostname"))
			}, timeout, interval).Should(Succeed())
		})

		It("creates an agent config secret for the dataplane", func() {
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBDatabaseCompleted(cyborgNames.MariaDBDatabaseName)
			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)

			Eventually(func(g Gomega) {
				agentSecret := th.GetSecret(cyborgNames.AgentConfigSecretName)
				g.Expect(agentSecret.Data).To(HaveKey("00-default.conf"))

				defaultConf := string(agentSecret.Data["00-default.conf"])
				g.Expect(defaultConf).To(ContainSubstring("transport_url"))
				g.Expect(defaultConf).To(ContainSubstring("[keystone_authtoken]"))
				g.Expect(defaultConf).To(ContainSubstring("[placement]"))
				g.Expect(defaultConf).To(ContainSubstring("[nova]"))
				g.Expect(defaultConf).To(ContainSubstring("username = cyborg"))
				g.Expect(defaultConf).NotTo(ContainSubstring("[database]"))
			}, timeout, interval).Should(Succeed())

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				cyborgv1beta1.CyborgAgentConfigReadyCondition,
				corev1.ConditionTrue,
			)
		})

		It("creates a config data secret for dbsync", func() {
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBDatabaseCompleted(cyborgNames.MariaDBDatabaseName)
			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)
			keystone.SimulateKeystoneServiceReady(cyborgNames.KeystoneServiceName)

			Eventually(func(g Gomega) {
				configSecret := th.GetSecret(cyborgNames.ConfigDataName)
				g.Expect(configSecret.Data).To(HaveKey("00-default.conf"))
				g.Expect(configSecret.Data).To(HaveKey("my.cnf"))

				defaultConf := string(configSecret.Data["00-default.conf"])
				g.Expect(defaultConf).To(ContainSubstring("[database]"))
				g.Expect(defaultConf).To(ContainSubstring("connection = mysql+pymysql://"))
			}, timeout, interval).Should(Succeed())
		})

		It("reaches Ready when all dependencies are resolved including API and conductor", func() {
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBDatabaseCompleted(cyborgNames.MariaDBDatabaseName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.DBReadyCondition,
				corev1.ConditionTrue,
			)

			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				cyborgv1beta1.CyborgRabbitMQTransportURLReadyCondition,
				corev1.ConditionTrue,
			)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				cyborgv1beta1.CyborgAgentConfigReadyCondition,
				corev1.ConditionTrue,
			)

			keystone.SimulateKeystoneServiceReady(cyborgNames.KeystoneServiceName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.KeystoneServiceReadyCondition,
				corev1.ConditionTrue,
			)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.DBSyncReadyCondition,
				corev1.ConditionFalse,
			)

			th.SimulateJobSuccess(cyborgNames.DBSyncJobName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.DBSyncReadyCondition,
				corev1.ConditionTrue,
			)

			// After dbsync, the API and conductor CRs are created
			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				cyborgv1beta1.CyborgAPIReadyCondition,
				corev1.ConditionFalse,
			)

			th.SimulateStatefulSetReplicaReady(cyborgNames.APIStatefulSetName)
			keystone.SimulateKeystoneEndpointReady(cyborgNames.KeystoneEndpointName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				cyborgv1beta1.CyborgAPIReadyCondition,
				corev1.ConditionTrue,
			)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				cyborgv1beta1.CyborgConductorReadyCondition,
				corev1.ConditionFalse,
			)

			th.SimulateStatefulSetReplicaReady(cyborgNames.ConductorStatefulSetName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				cyborgv1beta1.CyborgConductorReadyCondition,
				corev1.ConditionTrue,
			)
		})

		It("does not advance AppliedInputSecretHash until the API and conductor roll out the rotated input", func() {
			// Bring Cyborg fully Ready first.
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBDatabaseCompleted(cyborgNames.MariaDBDatabaseName)
			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)
			keystone.SimulateKeystoneServiceReady(cyborgNames.KeystoneServiceName)
			th.SimulateJobSuccess(cyborgNames.DBSyncJobName)
			th.SimulateStatefulSetReplicaReady(cyborgNames.APIStatefulSetName)
			keystone.SimulateKeystoneEndpointReady(cyborgNames.KeystoneEndpointName)
			th.SimulateStatefulSetReplicaReady(cyborgNames.ConductorStatefulSetName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)

			var oldHash string
			Eventually(func(g Gomega) {
				oldHash = GetCyborg(cyborgNames.CyborgName).Status.AppliedInputSecretHash
				g.Expect(oldHash).NotTo(BeEmpty())
			}, timeout, interval).Should(Succeed())

			apiSS := cyborgNames.APIStatefulSetName
			condSS := cyborgNames.ConductorStatefulSetName
			oldAPIHash := GetEnvVarValue(
				th.GetStatefulSet(apiSS).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			oldCondHash := GetEnvVarValue(
				th.GetStatefulSet(condSS).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			Expect(oldAPIHash).NotTo(BeEmpty())
			Expect(oldCondHash).NotTo(BeEmpty())

			th.UpdateSecret(
				types.NamespacedName{Namespace: cyborgNames.CyborgName.Namespace, Name: CyborgSecretName},
				CyborgPasswordSelectorValue, []byte("new-cyborg-password"))

			// The rotated input has not rolled out yet (envtest has no
			// StatefulSet controller to bump ObservedGeneration), so the parent
			// must keep reporting the pre-rotation hash.
			Consistently(func(g Gomega) {
				g.Expect(GetCyborg(cyborgNames.CyborgName).Status.AppliedInputSecretHash).To(Equal(oldHash))
			}, "2s", interval).Should(Succeed())

			// Wait for the rotated secret to reach both StatefulSets, then
			// simulate the rollouts completing.
			Eventually(func(g Gomega) {
				g.Expect(GetEnvVarValue(
					th.GetStatefulSet(apiSS).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")).NotTo(Equal(oldAPIHash))
				g.Expect(GetEnvVarValue(
					th.GetStatefulSet(condSS).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")).NotTo(Equal(oldCondHash))
			}, timeout, interval).Should(Succeed())
			th.SimulateStatefulSetReplicaReady(apiSS)
			th.SimulateStatefulSetReplicaReady(condSS)

			// Both children confirmed the rollout, so the Cyborg CR advances its
			// applied-input hash to the rotated value.
			Eventually(func(g Gomega) {
				newHash := GetCyborg(cyborgNames.CyborgName).Status.AppliedInputSecretHash
				g.Expect(newHash).NotTo(BeEmpty())
				g.Expect(newHash).NotTo(Equal(oldHash))
			}, timeout, interval).Should(Succeed())
		})
	})

	When("Cyborg CR is created with TLS and ApplicationCredentials", func() {
		const (
			apiTLSSecretName   = "cyborg-api-tls"             //nolint:gosec
			caBundleSecretName = "cyborg-test-ca-bundle"      //nolint:gosec
			appCredSecretName  = "cyborg-app-cred-secret"     //nolint:gosec
			appCredID          = "test-cyborg-appcred-id"     //nolint:gosec
			appCredSecretValue = "test-cyborg-appcred-secret" //nolint:gosec
		)

		BeforeEach(func() {
			serviceSpec := corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 3306}}}
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgSecret(cyborgNames.CyborgName.Namespace))
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgMessageBusSecret(cyborgNames))
			DeferCleanup(
				mariadb.DeleteDBService,
				mariadb.CreateDBService(
					cyborgNames.MariaDBServiceName.Namespace,
					cyborgNames.MariaDBServiceName.Name,
					serviceSpec,
				),
			)

			account, dbSecret := mariadb.CreateMariaDBAccountAndSecret(
				cyborgNames.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
			DeferCleanup(k8sClient.Delete, ctx, account)
			DeferCleanup(k8sClient.Delete, ctx, dbSecret)

			cyborgNames.KeystoneAPIName = CreateKeystoneAPIForCyborg(cyborgNames.CyborgName.Namespace)
			DeferCleanup(keystone.DeleteKeystoneAPI, cyborgNames.KeystoneAPIName)

			apiTLSSecret := th.CreateSecret(
				types.NamespacedName{Namespace: cyborgNames.CyborgName.Namespace, Name: apiTLSSecretName},
				map[string][]byte{
					common_tls.CertKey:    []byte("dummy-tls-cert"),
					common_tls.PrivateKey: []byte("dummy-tls-key"),
				},
			)
			DeferCleanup(k8sClient.Delete, ctx, apiTLSSecret)

			caBundleSecret := th.CreateSecret(
				types.NamespacedName{Namespace: cyborgNames.CyborgName.Namespace, Name: caBundleSecretName},
				map[string][]byte{
					common_tls.CABundleKey: []byte("dummy-ca-bundle"),
				},
			)
			DeferCleanup(k8sClient.Delete, ctx, caBundleSecret)

			appCredSecret := th.CreateSecret(
				types.NamespacedName{Namespace: cyborgNames.CyborgName.Namespace, Name: appCredSecretName},
				map[string][]byte{
					keystonev1.ACIDSecretKey:     []byte(appCredID),
					keystonev1.ACSecretSecretKey: []byte(appCredSecretValue),
				},
			)
			DeferCleanup(k8sClient.Delete, ctx, appCredSecret)

			DeferCleanup(
				DeleteInstanceWithDependents,
				CreateCyborg(
					cyborgNames.CyborgName,
					GetCyborgSpecWithTLSAndAppCred(apiTLSSecretName, caBundleSecretName, appCredSecretName),
				),
			)
		})

		It("creates an agent config secret with application credentials and TLS CA", func() {
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBTLSDatabaseCompleted(cyborgNames.MariaDBDatabaseName)
			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)

			Eventually(func(g Gomega) {
				agentSecret := th.GetSecret(cyborgNames.AgentConfigSecretName)
				defaultConf := string(agentSecret.Data["00-default.conf"])
				g.Expect(defaultConf).To(ContainSubstring("auth_type = v3applicationcredential"))
				g.Expect(defaultConf).To(ContainSubstring("application_credential_id = " + appCredID))
				g.Expect(defaultConf).To(ContainSubstring("application_credential_secret = " + appCredSecretValue))
				g.Expect(defaultConf).To(ContainSubstring("cafile ="))
				g.Expect(defaultConf).To(ContainSubstring("ssl_ca_file ="))
				g.Expect(defaultConf).NotTo(ContainSubstring("[database]"))
			}, timeout, interval).Should(Succeed())
		})

		It("creates dbsync job, TLS-aware config secret, and application credential data in the sub-level secret", func() {
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBTLSDatabaseCompleted(cyborgNames.MariaDBDatabaseName)
			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)
			keystone.SimulateKeystoneServiceReady(cyborgNames.KeystoneServiceName)

			Eventually(func(_ Gomega) {
				_ = th.GetJob(cyborgNames.DBSyncJobName)
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				configSecret := th.GetSecret(cyborgNames.ConfigDataName)
				myCnf := string(configSecret.Data["my.cnf"])
				g.Expect(myCnf).To(ContainSubstring("ssl-ca="))
				g.Expect(myCnf).To(ContainSubstring("ssl=1"))
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				subSecret := th.GetSecret(cyborgNames.SubLevelSecretName)
				g.Expect(subSecret.Data).To(HaveKey("ACID"))
				g.Expect(subSecret.Data).To(HaveKey("ACSecret"))
				g.Expect(string(subSecret.Data["ACID"])).To(Equal(appCredID))
				g.Expect(string(subSecret.Data["ACSecret"])).To(Equal(appCredSecretValue))
			}, timeout, interval).Should(Succeed())

			// Verify the consumer finalizer is added to the AC secret
			Eventually(func(g Gomega) {
				secret := th.GetSecret(types.NamespacedName{
					Namespace: cyborgNames.CyborgName.Namespace,
					Name:      appCredSecretName,
				})
				g.Expect(secret.Finalizers).To(
					ContainElement("openstack.org/cyborg-ac-consumer"))
			}, timeout, interval).Should(Succeed())

			// Verify the status is not updated with the AC secret name because the services are not ready yet
			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				g.Expect(cyborg.Status.ApplicationCredentialSecret).To(BeEmpty())
			}, timeout, interval).Should(Succeed())

			th.SimulateJobSuccess(cyborgNames.DBSyncJobName)

			// Verify the status is updated with the AC secret name because the services are ready
			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				g.Expect(cyborg.Status.ApplicationCredentialSecret).To(Equal(appCredSecretName))
			}, timeout, interval).Should(Succeed())

		})

		It("should remove the consumer finalizer from AC secret on CR deletion", func() {
			SimulateCyborgPrerequisitesReady(cyborgNames)

			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				g.Expect(cyborg.Status.ApplicationCredentialSecret).To(Equal(appCredSecretName))
			}, timeout, interval).Should(Succeed())

			// Verify the consumer finalizer is added to the AC secret
			Eventually(func(g Gomega) {
				secret := th.GetSecret(types.NamespacedName{
					Namespace: cyborgNames.CyborgName.Namespace,
					Name:      appCredSecretName,
				})
				g.Expect(secret.Finalizers).To(
					ContainElement("openstack.org/cyborg-ac-consumer"))
			}, timeout, interval).Should(Succeed())

			th.DeleteInstance(GetCyborg(cyborgNames.CyborgName))

			Eventually(func(g Gomega) {
				secret := th.GetSecret(types.NamespacedName{
					Namespace: cyborgNames.CyborgName.Namespace,
					Name:      appCredSecretName,
				})
				g.Expect(secret.Finalizers).NotTo(ContainElement("openstack.org/cyborg-ac-consumer"))
			}, timeout, interval).Should(Succeed())
		})

		It("should update the AC in config and manage finalizers and status on AC rotation", func() {
			SimulateCyborgPrerequisitesReady(cyborgNames)
			th.SimulateStatefulSetReplicaReady(cyborgNames.ConductorStatefulSetName)
			th.SimulateStatefulSetReplicaReady(cyborgNames.APIStatefulSetName)
			keystone.SimulateKeystoneEndpointReady(cyborgNames.KeystoneEndpointName)

			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				g.Expect(cyborg.Status.ApplicationCredentialSecret).To(Equal(appCredSecretName))
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				secret := th.GetSecret(types.NamespacedName{
					Namespace: cyborgNames.CyborgName.Namespace,
					Name:      appCredSecretName,
				})
				g.Expect(secret.Finalizers).To(
					ContainElement("openstack.org/cyborg-ac-consumer"))
			}, timeout, interval).Should(Succeed())

			conditionGetter := ConditionGetterFunc(CyborgConditionGetter)
			th.ExpectCondition(
				cyborgNames.CyborgName,
				conditionGetter,
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)

			apiStatefulSet := cyborgNames.APIStatefulSetName
			conductorStatefulSet := cyborgNames.ConductorStatefulSetName
			oldAPIHash := GetEnvVarValue(
				th.GetStatefulSet(apiStatefulSet).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			oldConductorHash := GetEnvVarValue(
				th.GetStatefulSet(conductorStatefulSet).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			Expect(oldAPIHash).NotTo(BeEmpty())
			Expect(oldConductorHash).NotTo(BeEmpty())

			newACSecretName := "ac-cyborg-x9y8z-secret" //nolint:gosec // G101
			newAppCredSecret := th.CreateSecret(
				types.NamespacedName{Namespace: cyborgNames.CyborgName.Namespace, Name: newACSecretName},
				map[string][]byte{
					keystonev1.ACIDSecretKey:     []byte(appCredID + "-rotated"),
					keystonev1.ACSecretSecretKey: []byte(appCredSecretValue + "-rotated"),
				},
			)
			DeferCleanup(k8sClient.Delete, ctx, newAppCredSecret)
			// Rotate the AC secret
			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				cyborg.Spec.Auth.ApplicationCredentialSecret = newACSecretName
				g.Expect(k8sClient.Update(ctx, cyborg)).Should(Succeed())
			}, timeout, interval).Should(Succeed())

			// the finalizer is added to the new secret
			Eventually(func(g Gomega) {
				secret := th.GetSecret(types.NamespacedName{
					Namespace: cyborgNames.CyborgName.Namespace,
					Name:      newACSecretName,
				})
				g.Expect(secret.Finalizers).To(
					ContainElement("openstack.org/cyborg-ac-consumer"))
			}, timeout, interval).Should(Succeed())

			// updates the sub-crs secret with the new AC secret
			Eventually(func(g Gomega) {
				subSecret := th.GetSecret(cyborgNames.SubLevelSecretName)
				g.Expect(subSecret.Data).To(HaveKey("ACID"))
				g.Expect(subSecret.Data).To(HaveKey("ACSecret"))
				g.Expect(string(subSecret.Data["ACID"])).To(Equal(appCredID + "-rotated"))
				g.Expect(string(subSecret.Data["ACSecret"])).To(Equal(appCredSecretValue + "-rotated"))
			}, timeout, interval).Should(Succeed())

			// Wait until both sub-CRs propagate the rotated input to their
			// StatefulSets before marking the new generations ready.
			Eventually(func(g Gomega) {
				apiHash := GetEnvVarValue(
					th.GetStatefulSet(apiStatefulSet).Spec.Template.Spec.Containers[0].Env,
					"CONFIG_HASH", "")
				conductorHash := GetEnvVarValue(
					th.GetStatefulSet(conductorStatefulSet).Spec.Template.Spec.Containers[0].Env,
					"CONFIG_HASH", "")
				g.Expect(apiHash).NotTo(BeEmpty())
				g.Expect(apiHash).NotTo(Equal(oldAPIHash))
				g.Expect(conductorHash).NotTo(BeEmpty())
				g.Expect(conductorHash).NotTo(Equal(oldConductorHash))
			}, timeout, interval).Should(Succeed())

			// The old secret's finalizer must not be removed until the
			// sub-CRs have actually rolled out with the rotated input. Since
			// envtest has no StatefulSet controller, simulate that rollout
			// now to unblock the finalizer removal below.
			th.SimulateStatefulSetReplicaReady(conductorStatefulSet)
			th.SimulateStatefulSetReplicaReady(apiStatefulSet)

			// the finalizer is removed from the old secret
			Eventually(func(g Gomega) {
				secret := th.GetSecret(types.NamespacedName{
					Namespace: cyborgNames.CyborgName.Namespace,
					Name:      appCredSecretName,
				})
				g.Expect(secret.Finalizers).NotTo(ContainElement("openstack.org/cyborg-ac-consumer"))
			}, timeout, interval).Should(Succeed())

			// the status is updated with the new AC secret name
			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				g.Expect(cyborg.Status.ApplicationCredentialSecret).To(Equal(newACSecretName))
			}, timeout, interval).Should(Succeed())

		})

		It("should remove finalizer and clear status when AC secret is cleared from spec", func() {
			SimulateCyborgPrerequisitesReady(cyborgNames)
			th.SimulateStatefulSetReplicaReady(cyborgNames.ConductorStatefulSetName)
			th.SimulateStatefulSetReplicaReady(cyborgNames.APIStatefulSetName)
			keystone.SimulateKeystoneEndpointReady(cyborgNames.KeystoneEndpointName)

			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				g.Expect(cyborg.Status.ApplicationCredentialSecret).To(Equal(appCredSecretName))
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				g.Expect(cyborg.Status.ApplicationCredentialSecret).To(Equal(appCredSecretName))
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				secret := th.GetSecret(types.NamespacedName{
					Namespace: cyborgNames.CyborgName.Namespace,
					Name:      appCredSecretName,
				})
				g.Expect(secret.Finalizers).To(
					ContainElement("openstack.org/cyborg-ac-consumer"))
			}, timeout, interval).Should(Succeed())

			conditionGetter := ConditionGetterFunc(CyborgConditionGetter)
			th.ExpectCondition(
				cyborgNames.CyborgName,
				conditionGetter,
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)

			apiStatefulSet := cyborgNames.APIStatefulSetName
			conductorStatefulSet := cyborgNames.ConductorStatefulSetName
			oldAPIHash := GetEnvVarValue(
				th.GetStatefulSet(apiStatefulSet).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			oldConductorHash := GetEnvVarValue(
				th.GetStatefulSet(conductorStatefulSet).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			Expect(oldAPIHash).NotTo(BeEmpty())
			Expect(oldConductorHash).NotTo(BeEmpty())

			// clear the AC secret from the spec
			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				cyborg.Spec.Auth.ApplicationCredentialSecret = ""
				g.Expect(k8sClient.Update(ctx, cyborg)).Should(Succeed())
			}, timeout, interval).Should(Succeed())

			// Wait for the sub-CRs to have picked up the updated sub-level
			// secret (i.e. reconciled at least once past the spec change)
			// before simulating their StatefulSet rollout below.
			Eventually(func(g Gomega) {
				subSecret := th.GetSecret(cyborgNames.SubLevelSecretName)
				g.Expect(subSecret.Data).NotTo(HaveKey("ACID"))
				g.Expect(subSecret.Data).NotTo(HaveKey("ACSecret"))
			}, timeout, interval).Should(Succeed())

			// Wait until both sub-CRs propagate the updated input to their
			// StatefulSets before marking the new generations ready.
			Eventually(func(g Gomega) {
				apiHash := GetEnvVarValue(
					th.GetStatefulSet(apiStatefulSet).Spec.Template.Spec.Containers[0].Env,
					"CONFIG_HASH", "")
				conductorHash := GetEnvVarValue(
					th.GetStatefulSet(conductorStatefulSet).Spec.Template.Spec.Containers[0].Env,
					"CONFIG_HASH", "")
				g.Expect(apiHash).NotTo(BeEmpty())
				g.Expect(apiHash).NotTo(Equal(oldAPIHash))
				g.Expect(conductorHash).NotTo(BeEmpty())
				g.Expect(conductorHash).NotTo(Equal(oldConductorHash))
			}, timeout, interval).Should(Succeed())

			// The old secret's finalizer must not be removed until the
			// sub-CRs have actually rolled out with the updated input. Since
			// envtest has no StatefulSet controller, simulate that rollout
			// now to unblock the finalizer removal below.
			th.SimulateStatefulSetReplicaReady(conductorStatefulSet)
			th.SimulateStatefulSetReplicaReady(apiStatefulSet)

			// the finalizer is removed from the secret
			Eventually(func(g Gomega) {
				secret := th.GetSecret(types.NamespacedName{
					Namespace: cyborgNames.CyborgName.Namespace,
					Name:      appCredSecretName,
				})
				g.Expect(secret.Finalizers).NotTo(ContainElement("openstack.org/cyborg-ac-consumer"))
			}, timeout, interval).Should(Succeed())

			// updates the sub-crs secret with the new AC secret
			Eventually(func(g Gomega) {
				subSecret := th.GetSecret(cyborgNames.SubLevelSecretName)
				g.Expect(subSecret.Data).NotTo(HaveKey("ACID"))
				g.Expect(subSecret.Data).NotTo(HaveKey("ACSecret"))
			}, timeout, interval).Should(Succeed())

			// the status is cleared
			Eventually(func(g Gomega) {
				cyborg := GetCyborg(cyborgNames.CyborgName)
				g.Expect(cyborg.Status.ApplicationCredentialSecret).To(BeEmpty())
			}, timeout, interval).Should(Succeed())
		})
	})

	When("osp-secret is updated after Cyborg deployment", func() {
		BeforeEach(func() {
			serviceSpec := corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 3306}}}
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgSecret(cyborgNames.CyborgName.Namespace))
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgMessageBusSecret(cyborgNames))
			DeferCleanup(
				mariadb.DeleteDBService,
				mariadb.CreateDBService(
					cyborgNames.MariaDBServiceName.Namespace,
					cyborgNames.MariaDBServiceName.Name,
					serviceSpec,
				),
			)

			account, secret := mariadb.CreateMariaDBAccountAndSecret(
				cyborgNames.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
			DeferCleanup(k8sClient.Delete, ctx, account)
			DeferCleanup(k8sClient.Delete, ctx, secret)

			cyborgNames.KeystoneAPIName = CreateKeystoneAPIForCyborg(cyborgNames.CyborgName.Namespace)
			DeferCleanup(keystone.DeleteKeystoneAPI, cyborgNames.KeystoneAPIName)

			DeferCleanup(
				DeleteInstanceWithDependents,
				CreateCyborg(cyborgNames.CyborgName, GetDefaultCyborgSpec()),
			)

			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBDatabaseCompleted(cyborgNames.MariaDBDatabaseName)
			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)
			keystone.SimulateKeystoneServiceReady(cyborgNames.KeystoneServiceName)
			th.SimulateJobSuccess(cyborgNames.DBSyncJobName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.DBSyncReadyCondition,
				corev1.ConditionTrue,
			)
		})

		It("should update the sub-level secret when the password secret changes", func() {
			// Verify the initial password in the sub-level secret
			Eventually(func(g Gomega) {
				subSecret := th.GetSecret(cyborgNames.SubLevelSecretName)
				g.Expect(subSecret.Data).To(HaveKeyWithValue(
					CyborgPasswordSelectorValue, []byte("cyborg-service-password")))
			}, timeout, interval).Should(Succeed())

			// Update osp-secret with a new password
			ospSecret := th.GetSecret(types.NamespacedName{
				Namespace: cyborgNames.CyborgName.Namespace,
				Name:      CyborgSecretName,
			})
			ospSecret.Data[CyborgPasswordSelectorValue] = []byte("new-cyborg-password")
			Expect(k8sClient.Update(ctx, &ospSecret)).Should(Succeed())

			// The Watch should trigger a reconcile and update the sub-level secret
			Eventually(func(g Gomega) {
				subSecret := th.GetSecret(cyborgNames.SubLevelSecretName)
				g.Expect(subSecret.Data).To(HaveKeyWithValue(
					CyborgPasswordSelectorValue, []byte("new-cyborg-password")))
			}, timeout, interval).Should(Succeed())
		})
	})

	When("a Cyborg CR references an ApplicationCredential secret that does not exist", func() {
		BeforeEach(func() {
			serviceSpec := corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 3306}}}
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgSecret(cyborgNames.CyborgName.Namespace))
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgMessageBusSecret(cyborgNames))
			DeferCleanup(
				mariadb.DeleteDBService,
				mariadb.CreateDBService(
					cyborgNames.MariaDBServiceName.Namespace,
					cyborgNames.MariaDBServiceName.Name,
					serviceSpec,
				),
			)

			account, secret := mariadb.CreateMariaDBAccountAndSecret(
				cyborgNames.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
			DeferCleanup(k8sClient.Delete, ctx, account)
			DeferCleanup(k8sClient.Delete, ctx, secret)

			cyborgNames.KeystoneAPIName = CreateKeystoneAPIForCyborg(cyborgNames.CyborgName.Namespace)
			DeferCleanup(keystone.DeleteKeystoneAPI, cyborgNames.KeystoneAPIName)

			spec := GetDefaultCyborgSpec()
			spec["auth"] = map[string]any{
				"applicationCredentialSecret": "nonexistent-appcred-secret",
			}
			DeferCleanup(DeleteInstanceWithDependents, CreateCyborg(cyborgNames.CyborgName, spec))
		})

		It("sets InputReady to False", func() {
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBDatabaseCompleted(cyborgNames.MariaDBDatabaseName)
			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.InputReadyCondition,
				corev1.ConditionFalse,
			)
		})
	})

	When("a Cyborg CR references an ApplicationCredential secret with missing required keys", func() {
		const badAppCredSecretName = "cyborg-bad-appcred-secret" // #nosec G101

		BeforeEach(func() {
			serviceSpec := corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 3306}}}
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgSecret(cyborgNames.CyborgName.Namespace))
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgMessageBusSecret(cyborgNames))
			DeferCleanup(
				mariadb.DeleteDBService,
				mariadb.CreateDBService(
					cyborgNames.MariaDBServiceName.Namespace,
					cyborgNames.MariaDBServiceName.Name,
					serviceSpec,
				),
			)

			account, secret := mariadb.CreateMariaDBAccountAndSecret(
				cyborgNames.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
			DeferCleanup(k8sClient.Delete, ctx, account)
			DeferCleanup(k8sClient.Delete, ctx, secret)

			cyborgNames.KeystoneAPIName = CreateKeystoneAPIForCyborg(cyborgNames.CyborgName.Namespace)
			DeferCleanup(keystone.DeleteKeystoneAPI, cyborgNames.KeystoneAPIName)

			badSecret := th.CreateSecret(
				types.NamespacedName{Namespace: cyborgNames.CyborgName.Namespace, Name: badAppCredSecretName},
				map[string][]byte{"wrong-key": []byte("wrong-value")},
			)
			DeferCleanup(k8sClient.Delete, ctx, badSecret)

			spec := GetDefaultCyborgSpec()
			spec["auth"] = map[string]any{
				"applicationCredentialSecret": badAppCredSecretName,
			}
			DeferCleanup(DeleteInstanceWithDependents, CreateCyborg(cyborgNames.CyborgName, spec))
		})

		It("sets InputReady to False", func() {
			mariadb.SimulateMariaDBAccountCompleted(cyborgNames.MariaDBAccountName)
			mariadb.SimulateMariaDBDatabaseCompleted(cyborgNames.MariaDBDatabaseName)
			infra.SimulateTransportURLReady(cyborgNames.TransportURLName)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.InputReadyCondition,
				corev1.ConditionFalse,
			)
		})
	})

	When("Cyborg CR is deleted", func() {
		It("cleans up finalizers", func() {
			serviceSpec := corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 3306}}}
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgSecret(cyborgNames.CyborgName.Namespace))
			DeferCleanup(k8sClient.Delete, ctx, CreateCyborgMessageBusSecret(cyborgNames))
			DeferCleanup(
				mariadb.DeleteDBService,
				mariadb.CreateDBService(
					cyborgNames.MariaDBServiceName.Namespace,
					cyborgNames.MariaDBServiceName.Name,
					serviceSpec,
				),
			)

			account, secret := mariadb.CreateMariaDBAccountAndSecret(
				cyborgNames.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
			DeferCleanup(k8sClient.Delete, ctx, account)
			DeferCleanup(k8sClient.Delete, ctx, secret)

			cyborgNames.KeystoneAPIName = CreateKeystoneAPIForCyborg(cyborgNames.CyborgName.Namespace)
			DeferCleanup(keystone.DeleteKeystoneAPI, cyborgNames.KeystoneAPIName)

			cyborg := CreateCyborg(cyborgNames.CyborgName, GetDefaultCyborgSpec())
			// The test case deletes this CR below. This registration cleans
			// up its dependents, as envtest runs without the k8s garbage
			// collector.
			DeferCleanup(DeleteInstanceWithDependents, cyborg)

			SimulateCyborgPrerequisitesReady(cyborgNames)

			th.ExpectCondition(
				cyborgNames.CyborgName,
				ConditionGetterFunc(CyborgConditionGetter),
				condition.DBSyncReadyCondition,
				corev1.ConditionTrue,
			)

			th.DeleteInstance(cyborg)

			Eventually(func(g Gomega) {
				instance := &cyborgv1beta1.Cyborg{}
				err := k8sClient.Get(ctx, cyborgNames.CyborgName, instance)
				g.Expect(err).To(HaveOccurred())
			}, timeout, interval).Should(Succeed())
		})
	})
})

var _ = Describe("Cyborg defaults", func() {
	It("sets all expected kubebuilder and webhook defaults", func() {
		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, GetDefaultCyborgSpec()),
		)

		cyborg := GetCyborg(cyborgNames.CyborgName)

		// kubebuilder defaults for CyborgSpecCore pointer fields
		Expect(cyborg.Spec.KeystoneInstance).NotTo(BeNil())
		Expect(*cyborg.Spec.KeystoneInstance).To(Equal("keystone"))
		Expect(cyborg.Spec.DatabaseInstance).NotTo(BeNil())
		Expect(*cyborg.Spec.DatabaseInstance).To(Equal("openstack"))
		Expect(cyborg.Spec.ServiceUser).NotTo(BeNil())
		Expect(*cyborg.Spec.ServiceUser).To(Equal("cyborg"))
		Expect(cyborg.Spec.PasswordSelectors).NotTo(BeNil())
		Expect(cyborg.Spec.PasswordSelectors.Service).To(Equal("CyborgPassword"))
		Expect(cyborg.Spec.DatabaseAccount).NotTo(BeNil())
		Expect(*cyborg.Spec.DatabaseAccount).To(Equal("cyborg"))
		Expect(cyborg.Spec.APITimeout).NotTo(BeNil())
		Expect(*cyborg.Spec.APITimeout).To(Equal(60))
		Expect(cyborg.Spec.Secret).NotTo(BeNil())
		Expect(*cyborg.Spec.Secret).To(Equal("osp-secret"))

		// kubebuilder defaults for non-pointer fields
		Expect(cyborg.Spec.PreserveJobs).To(BeFalse())

		// kubebuilder defaults for sub-template replicas
		Expect(cyborg.Spec.APIServiceTemplate.Replicas).NotTo(BeNil())
		Expect(*cyborg.Spec.APIServiceTemplate.Replicas).To(Equal(int32(1)))
		Expect(cyborg.Spec.ConductorServiceTemplate.Replicas).NotTo(BeNil())
		Expect(*cyborg.Spec.ConductorServiceTemplate.Replicas).To(Equal(int32(1)))

		// webhook default for messagingBus.Cluster
		Expect(cyborg.Spec.MessagingBus.Cluster).To(Equal("rabbitmq"))
	})
})

var _ = Describe("Cyborg webhook validation", func() {
	It("rejects Cyborg with wrong service override endpoint type in apiServiceTemplate", func() {
		spec := GetDefaultCyborgSpec()
		spec["apiServiceTemplate"] = map[string]any{
			"override": map[string]any{
				"service": map[string]any{
					"internal": map[string]any{},
					"wrooong":  map[string]any{},
				},
			},
		}
		raw := map[string]any{
			"apiVersion": "cyborg.openstack.org/v1beta1",
			"kind":       "Cyborg",
			"metadata": map[string]any{
				"name":      cyborgNames.CyborgName.Name,
				"namespace": cyborgNames.CyborgName.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).To(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Cyborg"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.apiServiceTemplate.override.service[wrooong]: " +
					"Invalid value: \"wrooong\": invalid endpoint type: wrooong",
			),
		)
	})

	DescribeTable("validates public and internal apiServiceTemplate port names",
		func(endpoint string, valid bool) {
			portName := "wrong"
			if valid {
				portName = endpoint
			}
			name := fmt.Sprintf("%s-%s-%t", cyborgNames.CyborgName.Name, endpoint, valid)

			spec := GetDefaultCyborgSpec()
			spec["apiServiceTemplate"] = map[string]any{
				"override": map[string]any{
					"service": map[string]any{
						endpoint: map[string]any{
							"spec": map[string]any{
								"ports": []any{map[string]any{"name": portName, "port": int64(6666)}},
							},
						},
					},
				},
			}
			raw := map[string]any{
				"apiVersion": "cyborg.openstack.org/v1beta1",
				"kind":       "Cyborg",
				"metadata": map[string]any{
					"name":      name,
					"namespace": cyborgNames.CyborgName.Namespace,
				},
				"spec": spec,
			}

			unstructuredObj := &unstructured.Unstructured{Object: raw}
			_, err := controllerutil.CreateOrPatch(
				ctx, k8sClient, unstructuredObj, func() error { return nil })

			if valid {
				Expect(err).NotTo(HaveOccurred())
				DeferCleanup(DeleteInstanceWithDependents, unstructuredObj)
			} else {
				Expect(err).To(HaveOccurred())
				var statusError *k8s_errors.StatusError
				Expect(errors.As(err, &statusError)).To(BeTrue())
				Expect(statusError.ErrStatus.Details.Kind).To(Equal("Cyborg"))
				Expect(statusError.ErrStatus.Message).To(ContainSubstring(
					fmt.Sprintf(
						"spec.apiServiceTemplate.override.service[%s].spec.ports[0].name: "+
							"Invalid value: %q: must be %q",
						endpoint, portName, endpoint),
				))
			}
		},
		Entry("public valid", "public", true),
		Entry("public invalid", "public", false),
		Entry("internal valid", "internal", true),
		Entry("internal invalid", "internal", false),
	)

	It("accepts Cyborg with a correct spec", func() {
		raw := map[string]any{
			"apiVersion": "cyborg.openstack.org/v1beta1",
			"kind":       "Cyborg",
			"metadata": map[string]any{
				"name":      cyborgNames.CyborgName.Name,
				"namespace": cyborgNames.CyborgName.Namespace,
			},
			"spec": GetDefaultCyborgSpec(),
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(Succeed())
		DeferCleanup(DeleteInstanceWithDependents, unstructuredObj)
	})
})

var _ = Describe("Cyborg controller creates CyborgConductor", func() {
	BeforeEach(func() {
		serviceSpec := corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 3306}}}
		DeferCleanup(k8sClient.Delete, ctx, CreateCyborgSecret(cyborgNames.CyborgName.Namespace))
		DeferCleanup(k8sClient.Delete, ctx, CreateCyborgMessageBusSecret(cyborgNames))
		DeferCleanup(
			mariadb.DeleteDBService,
			mariadb.CreateDBService(
				cyborgNames.MariaDBServiceName.Namespace,
				cyborgNames.MariaDBServiceName.Name,
				serviceSpec,
			),
		)
		account, secret := mariadb.CreateMariaDBAccountAndSecret(
			cyborgNames.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, account)
		DeferCleanup(k8sClient.Delete, ctx, secret)

		cyborgNames.KeystoneAPIName = CreateKeystoneAPIForCyborg(cyborgNames.CyborgName.Namespace)
		DeferCleanup(keystone.DeleteKeystoneAPI, cyborgNames.KeystoneAPIName)
	})

	It("creates a CyborgConductor sub-CR with default values after dbsync", func() {
		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, GetDefaultCyborgSpec()),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		Eventually(func(g Gomega) {
			conductor := GetCyborgConductor(cyborgNames.ConductorName)
			g.Expect(conductor.Spec.ContainerImage).To(Equal(CyborgConductorImage))
			g.Expect(conductor.Spec.ServiceAccount).To(Equal("cyborg-" + cyborgNames.CyborgName.Name))
			g.Expect(conductor.Spec.ConfigSecret).To(Equal(cyborgNames.CyborgName.Name))
			g.Expect(conductor.Spec.Replicas).NotTo(BeNil())
			g.Expect(*conductor.Spec.Replicas).To(Equal(int32(1)))
		}, timeout, interval).Should(Succeed())

		th.ExpectCondition(
			cyborgNames.CyborgName,
			ConditionGetterFunc(CyborgConditionGetter),
			cyborgv1beta1.CyborgConductorReadyCondition,
			corev1.ConditionFalse,
		)
	})

	It("inherits the top-level TopologyRef when conductor template has none", func() {
		spec := GetDefaultCyborgSpec()
		spec["topologyRef"] = map[string]any{"name": "cyborg-topology"}

		topologyObj := CreateCyborgTopology(cyborgNames.CyborgName.Namespace, "cyborg-topology")
		DeferCleanup(k8sClient.Delete, ctx, topologyObj)

		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, spec),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		Eventually(func(g Gomega) {
			conductor := GetCyborgConductor(cyborgNames.ConductorName)
			g.Expect(conductor.Spec.TopologyRef).NotTo(BeNil())
			g.Expect(conductor.Spec.TopologyRef.Name).To(Equal("cyborg-topology"))
		}, timeout, interval).Should(Succeed())
	})

	It("uses conductor-specific TopologyRef when defined", func() {
		spec := GetDefaultCyborgSpec()
		spec["topologyRef"] = map[string]any{"name": "global-topology"}
		spec["conductorServiceTemplate"] = map[string]any{
			"topologyRef": map[string]any{"name": "conductor-topology"},
		}

		globalTopo := CreateCyborgTopology(cyborgNames.CyborgName.Namespace, "global-topology")
		DeferCleanup(k8sClient.Delete, ctx, globalTopo)
		conductorTopo := CreateCyborgTopology(cyborgNames.CyborgName.Namespace, "conductor-topology")
		DeferCleanup(k8sClient.Delete, ctx, conductorTopo)

		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, spec),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		Eventually(func(g Gomega) {
			conductor := GetCyborgConductor(cyborgNames.ConductorName)
			g.Expect(conductor.Spec.TopologyRef).NotTo(BeNil())
			g.Expect(conductor.Spec.TopologyRef.Name).To(Equal("conductor-topology"))
		}, timeout, interval).Should(Succeed())
	})

	It("passes custom resources to the CyborgConductor", func() {
		spec := GetDefaultCyborgSpec()
		spec["conductorServiceTemplate"] = map[string]any{
			"resources": map[string]any{
				"requests": map[string]any{
					"memory": "256Mi",
					"cpu":    "500m",
				},
				"limits": map[string]any{
					"memory": "512Mi",
					"cpu":    "1",
				},
			},
		}

		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, spec),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		Eventually(func(g Gomega) {
			conductor := GetCyborgConductor(cyborgNames.ConductorName)
			g.Expect(conductor.Spec.Resources.Requests[corev1.ResourceMemory]).To(Equal(resource.MustParse("256Mi")))
			g.Expect(conductor.Spec.Resources.Requests[corev1.ResourceCPU]).To(Equal(resource.MustParse("500m")))
			g.Expect(conductor.Spec.Resources.Limits[corev1.ResourceMemory]).To(Equal(resource.MustParse("512Mi")))
			g.Expect(conductor.Spec.Resources.Limits[corev1.ResourceCPU]).To(Equal(resource.MustParse("1")))
		}, timeout, interval).Should(Succeed())
	})

	It("passes TLS CaBundleSecretName to the CyborgConductor", func() {
		const caBundleSecretName = "cyborg-ca-bundle-for-conductor"

		caBundleSecret := th.CreateSecret(
			types.NamespacedName{Namespace: cyborgNames.CyborgName.Namespace, Name: caBundleSecretName},
			map[string][]byte{common_tls.CABundleKey: []byte("dummy-ca-bundle")},
		)
		DeferCleanup(k8sClient.Delete, ctx, caBundleSecret)

		spec := GetDefaultCyborgSpec()
		spec["apiServiceTemplate"] = map[string]any{
			"tls": map[string]any{
				"caBundleSecretName": caBundleSecretName,
			},
		}

		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, spec),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		Eventually(func(g Gomega) {
			conductor := GetCyborgConductor(cyborgNames.ConductorName)
			g.Expect(conductor.Spec.TLS.CaBundleSecretName).To(Equal(caBundleSecretName))
		}, timeout, interval).Should(Succeed())
	})
})

var _ = Describe("Cyborg controller creates CyborgAPI", func() {
	BeforeEach(func() {
		serviceSpec := corev1.ServiceSpec{Ports: []corev1.ServicePort{{Port: 3306}}}
		DeferCleanup(k8sClient.Delete, ctx, CreateCyborgSecret(cyborgNames.CyborgName.Namespace))
		DeferCleanup(k8sClient.Delete, ctx, CreateCyborgMessageBusSecret(cyborgNames))
		DeferCleanup(
			mariadb.DeleteDBService,
			mariadb.CreateDBService(
				cyborgNames.MariaDBServiceName.Namespace,
				cyborgNames.MariaDBServiceName.Name,
				serviceSpec,
			),
		)
		account, secret := mariadb.CreateMariaDBAccountAndSecret(
			cyborgNames.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, account)
		DeferCleanup(k8sClient.Delete, ctx, secret)

		cyborgNames.KeystoneAPIName = CreateKeystoneAPIForCyborg(cyborgNames.CyborgName.Namespace)
		DeferCleanup(keystone.DeleteKeystoneAPI, cyborgNames.KeystoneAPIName)
	})

	It("creates a CyborgAPI sub-CR with default values after dbsync", func() {
		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, GetDefaultCyborgSpec()),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		Eventually(func(g Gomega) {
			api := GetCyborgAPI(cyborgNames.APIName)
			g.Expect(api.Spec.ContainerImage).To(Equal(CyborgContainerImage))
			g.Expect(api.Spec.ServiceAccount).To(Equal("cyborg-" + cyborgNames.CyborgName.Name))
			g.Expect(api.Spec.ConfigSecret).To(Equal(cyborgNames.CyborgName.Name))
			g.Expect(api.Spec.Replicas).NotTo(BeNil())
			g.Expect(*api.Spec.Replicas).To(Equal(int32(1)))
		}, timeout, interval).Should(Succeed())

		th.ExpectCondition(
			cyborgNames.CyborgName,
			ConditionGetterFunc(CyborgConditionGetter),
			cyborgv1beta1.CyborgAPIReadyCondition,
			corev1.ConditionFalse,
		)
	})

	It("updates ConductorServiceReadyCount in Cyborg status when the Conductor StatefulSet is ready", func() {
		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, GetDefaultCyborgSpec()),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		th.SimulateStatefulSetReplicaReady(cyborgNames.ConductorStatefulSetName)

		th.ExpectCondition(
			cyborgNames.CyborgName,
			ConditionGetterFunc(CyborgConditionGetter),
			cyborgv1beta1.CyborgConductorReadyCondition,
			corev1.ConditionTrue,
		)

		Eventually(func(g Gomega) {
			cyborg := GetCyborg(cyborgNames.CyborgName)
			g.Expect(cyborg.Status.ConductorServiceReadyCount).To(BeNumerically(">", 0))
		}, timeout, interval).Should(Succeed())
	})

	It("updates APIServiceReadyCount in Cyborg status when the API StatefulSet is ready", func() {
		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, GetDefaultCyborgSpec()),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		th.SimulateStatefulSetReplicaReady(cyborgNames.APIStatefulSetName)
		keystone.SimulateKeystoneEndpointReady(cyborgNames.KeystoneEndpointName)

		th.ExpectCondition(
			cyborgNames.CyborgName,
			ConditionGetterFunc(CyborgConditionGetter),
			cyborgv1beta1.CyborgAPIReadyCondition,
			corev1.ConditionTrue,
		)

		Eventually(func(g Gomega) {
			cyborg := GetCyborg(cyborgNames.CyborgName)
			g.Expect(cyborg.Status.APIServiceReadyCount).To(BeNumerically(">", 0))
		}, timeout, interval).Should(Succeed())
	})

	It("inherits the top-level TopologyRef when API template has none", func() {
		spec := GetDefaultCyborgSpec()
		spec["topologyRef"] = map[string]any{"name": "cyborg-api-topology"}

		topologyObj := CreateCyborgTopology(cyborgNames.CyborgName.Namespace, "cyborg-api-topology")
		DeferCleanup(k8sClient.Delete, ctx, topologyObj)

		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, spec),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		Eventually(func(g Gomega) {
			api := GetCyborgAPI(cyborgNames.APIName)
			g.Expect(api.Spec.TopologyRef).NotTo(BeNil())
			g.Expect(api.Spec.TopologyRef.Name).To(Equal("cyborg-api-topology"))
		}, timeout, interval).Should(Succeed())
	})

	It("uses API-specific TopologyRef when defined", func() {
		spec := GetDefaultCyborgSpec()
		spec["topologyRef"] = map[string]any{"name": "global-topology"}
		spec["apiServiceTemplate"] = map[string]any{
			"topologyRef": map[string]any{"name": "api-topology"},
		}

		globalTopo := CreateCyborgTopology(cyborgNames.CyborgName.Namespace, "global-topology")
		DeferCleanup(k8sClient.Delete, ctx, globalTopo)
		apiTopo := CreateCyborgTopology(cyborgNames.CyborgName.Namespace, "api-topology")
		DeferCleanup(k8sClient.Delete, ctx, apiTopo)

		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, spec),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		Eventually(func(g Gomega) {
			api := GetCyborgAPI(cyborgNames.APIName)
			g.Expect(api.Spec.TopologyRef).NotTo(BeNil())
			g.Expect(api.Spec.TopologyRef.Name).To(Equal("api-topology"))
		}, timeout, interval).Should(Succeed())
	})

	It("passes custom resources to the CyborgAPI", func() {
		spec := GetDefaultCyborgSpec()
		spec["apiServiceTemplate"] = map[string]any{
			"resources": map[string]any{
				"requests": map[string]any{
					"memory": "512Mi",
					"cpu":    "250m",
				},
				"limits": map[string]any{
					"memory": "1Gi",
					"cpu":    "500m",
				},
			},
		}

		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, spec),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		Eventually(func(g Gomega) {
			api := GetCyborgAPI(cyborgNames.APIName)
			g.Expect(api.Spec.Resources.Requests[corev1.ResourceMemory]).To(Equal(resource.MustParse("512Mi")))
			g.Expect(api.Spec.Resources.Requests[corev1.ResourceCPU]).To(Equal(resource.MustParse("250m")))
			g.Expect(api.Spec.Resources.Limits[corev1.ResourceMemory]).To(Equal(resource.MustParse("1Gi")))
			g.Expect(api.Spec.Resources.Limits[corev1.ResourceCPU]).To(Equal(resource.MustParse("500m")))
		}, timeout, interval).Should(Succeed())
	})

	It("passes TLS CaBundleSecretName to the CyborgAPI", func() {
		const caBundleSecretName = "cyborg-ca-bundle-for-api"

		caBundleSecret := th.CreateSecret(
			types.NamespacedName{Namespace: cyborgNames.CyborgName.Namespace, Name: caBundleSecretName},
			map[string][]byte{common_tls.CABundleKey: []byte("dummy-ca-bundle")},
		)
		DeferCleanup(k8sClient.Delete, ctx, caBundleSecret)

		spec := GetDefaultCyborgSpec()
		spec["apiServiceTemplate"] = map[string]any{
			"tls": map[string]any{
				"caBundleSecretName": caBundleSecretName,
			},
		}

		DeferCleanup(
			DeleteInstanceWithDependents,
			CreateCyborg(cyborgNames.CyborgName, spec),
		)
		SimulateCyborgPrerequisitesReady(cyborgNames)

		Eventually(func(g Gomega) {
			api := GetCyborgAPI(cyborgNames.APIName)
			g.Expect(api.Spec.TLS.CaBundleSecretName).To(Equal(caBundleSecretName))
		}, timeout, interval).Should(Succeed())
	})
})
