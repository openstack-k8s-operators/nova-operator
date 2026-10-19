/*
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
	"encoding/json"
	"fmt"

	. "github.com/onsi/ginkgo/v2" //revive:disable:dot-imports
	. "github.com/onsi/gomega"    //revive:disable:dot-imports
	"github.com/onsi/gomega/format"

	//revive:disable-next-line:dot-imports
	. "github.com/openstack-k8s-operators/lib-common/modules/common/test/helpers"

	networkv1 "github.com/k8snetworkplumbingwg/network-attachment-definition-client/pkg/apis/k8s.cni.cncf.io/v1"
	topologyv1 "github.com/openstack-k8s-operators/infra-operator/apis/topology/v1beta1"
	condition "github.com/openstack-k8s-operators/lib-common/modules/common/condition"
	commonservice "github.com/openstack-k8s-operators/lib-common/modules/common/service"
	"github.com/openstack-k8s-operators/lib-common/modules/common/util"
	mariadbv1 "github.com/openstack-k8s-operators/mariadb-operator/api/v1beta1"
	novav1 "github.com/openstack-k8s-operators/nova-operator/api/nova/v1beta1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
)

var _ = Describe("NovaNoVNCProxy controller", func() {
	BeforeEach(func() {
		mariadb.CreateMariaDBDatabase(cell1.MariaDBDatabaseName.Namespace, cell1.MariaDBDatabaseName.Name, mariadbv1.MariaDBDatabaseSpec{})
		DeferCleanup(k8sClient.Delete, ctx, mariadb.GetMariaDBDatabase(cell1.MariaDBDatabaseName))

		// only cell DB accounts are needed as novanovncproxy_controller does
		// not create configurations with the API DB account

		cell0Account, cell0Secret := mariadb.CreateMariaDBAccountAndSecret(
			cell0.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, cell0Account)
		DeferCleanup(k8sClient.Delete, ctx, cell0Secret)

		cell1Account, cell1Secret := mariadb.CreateMariaDBAccountAndSecret(
			cell1.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, cell1Account)
		DeferCleanup(k8sClient.Delete, ctx, cell1Secret)
		memcachedSpec := infra.GetDefaultMemcachedSpec()
		DeferCleanup(infra.DeleteMemcached, infra.CreateMemcached(novaNames.NovaName.Namespace, MemcachedInstance, memcachedSpec))
		infra.SimulateMemcachedReady(novaNames.MemcachedNamespace)

	})

	When("with standard spec without network interface", func() {
		BeforeEach(func() {
			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["customServiceConfig"] = "foo=bar"
			DeferCleanup(th.DeleteInstance, CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec))
		})
		When("a NovaNoVNCProxy CR is created pointing to a non existent Secret", func() {
			It("is not Ready", func() {
				th.ExpectCondition(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.ReadyCondition, corev1.ConditionFalse,
				)
			})

			It("has empty Status fields", func() {
				instance := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
				// NOTE(gibi): Hash has `omitempty` tags so while
				// they are initialized to an empty map that value is omitted from
				// the output when sent to the client. So we see nils here.
				Expect(instance.Status.Hash).To(BeEmpty())
				Expect(instance.Status.ReadyCount).To(Equal(int32(0)))
			})
			It("is missing the secret", func() {
				th.ExpectConditionWithDetails(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.InputReadyCondition,
					corev1.ConditionFalse,
					condition.ErrorReason,
					fmt.Sprintf("Input data resources missing: secret/%s", cell1.CellCRName.Name),
				)
			})
		})
		When("an unrelated Secret is created the CR state does not change", func() {
			BeforeEach(func() {
				secret := &corev1.Secret{
					ObjectMeta: metav1.ObjectMeta{
						Name:      "not-relevant-secret",
						Namespace: cell1.NoVNCProxyName.Namespace,
					},
				}
				Expect(k8sClient.Create(ctx, secret)).Should(Succeed())
				DeferCleanup(k8sClient.Delete, ctx, secret)
			})

			It("is not Ready", func() {
				th.ExpectCondition(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.ReadyCondition,
					corev1.ConditionFalse,
				)
			})

			It("is missing the secret", func() {
				th.ExpectCondition(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.InputReadyCondition,
					corev1.ConditionFalse,
				)
			})
		})
		When("the Secret is created but some fields are missing", func() {
			BeforeEach(func() {
				secret := &corev1.Secret{
					ObjectMeta: metav1.ObjectMeta{
						Name:      cell1.InternalCellSecretName.Name,
						Namespace: cell1.InternalCellSecretName.Namespace,
					},
					Data: map[string][]byte{
						"data": []byte("12345678"),
					},
				}
				Expect(k8sClient.Create(ctx, secret)).Should(Succeed())
				DeferCleanup(k8sClient.Delete, ctx, secret)
			})

			It("is not Ready", func() {
				th.ExpectCondition(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.ReadyCondition,
					corev1.ConditionFalse,
				)
			})

			It("reports that the inputs are not ready", func() {
				th.ExpectConditionWithDetails(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.InputReadyCondition,
					corev1.ConditionFalse,
					condition.ErrorReason,
					fmt.Sprintf("Input data error occurred field not found in Secret: 'ServicePassword' not found in secret/%s", cell1.InternalCellSecretName.Name),
				)
			})
		})
		When("the Secret is created with all the expected fields", func() {
			BeforeEach(func() {
				DeferCleanup(
					k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))
			})

			It("reports that input is ready", func() {
				th.ExpectCondition(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.InputReadyCondition,
					corev1.ConditionTrue,
				)
			})
			It("generated configs successfully", func() {
				th.ExpectCondition(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.ServiceConfigReadyCondition,
					corev1.ConditionTrue,
				)

				configDataMap := th.GetSecret(
					types.NamespacedName{
						Namespace: cell1.NoVNCProxyName.Namespace,
						Name:      fmt.Sprintf("%s-config-data", cell1.NoVNCProxyName.Name),
					},
				)
				Expect(configDataMap).ShouldNot(BeNil())
				Expect(configDataMap.Data).Should(HaveKey("01-nova.conf"))
				configData := string(configDataMap.Data["01-nova.conf"])
				Expect(configData).Should(ContainSubstring("novncproxy_host = \"::0\""))
				Expect(configData).Should(ContainSubstring("novncproxy_port = 6080"))
				Expect(configData).Should(ContainSubstring("password = service-password"))
				Expect(configData).Should(
					ContainSubstring("backend = dogpile.cache.memcached"))
				memcacheInstance := infra.GetMemcached(novaNames.MemcachedNamespace)
				Expect(configData).Should(
					ContainSubstring("backend = dogpile.cache.memcached"))
				Expect(configData).Should(
					ContainSubstring(fmt.Sprintf("memcache_servers=%s", memcacheInstance.GetMemcachedServerListWithInetString())))
				Expect(configData).Should(
					ContainSubstring(fmt.Sprintf("memcached_servers=memcached-0.memcached.%s.svc:11211,memcached-1.memcached.%s.svc:11211,memcached-2.memcached.%s.svc:11211",
						novaNames.Namespace, novaNames.Namespace, novaNames.Namespace)))
				Expect(configData).Should(
					ContainSubstring("tls_enabled=false"))
				Expect(configData).Should(ContainSubstring("transport_url=rabbit://cell1/fake"))
				Expect(configData).Should(
					ContainSubstring("[upgrade_levels]\ncompute = auto"))
				Expect(configData).Should(ContainSubstring("debug=false"))
				Expect(configDataMap.Data).Should(HaveKey("02-nova-override.conf"))
				myCnf := configDataMap.Data["my.cnf"]
				Expect(myCnf).To(
					ContainSubstring("[client]\nssl=0"))
				extraData := string(configDataMap.Data["02-nova-override.conf"])
				Expect(extraData).To(Equal("foo=bar"))
			})

			It("stored the input hash in the Status", func() {
				Eventually(func(g Gomega) {
					noVNCProxy := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
					g.Expect(noVNCProxy.Status.Hash).Should(HaveKeyWithValue("input", Not(BeEmpty())))
				}, timeout, interval).Should(Succeed())

			})
		})
		When("NoVNCProxy is created with a proper Secret", func() {
			BeforeEach(func() {
				DeferCleanup(
					k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))
			})

			It(" reports input ready", func() {
				th.ExpectCondition(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.InputReadyCondition,
					corev1.ConditionTrue,
				)
			})

			It("creates a StatefulSet for the nova-novncproxy service", func() {
				th.ExpectConditionWithDetails(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.DeploymentReadyCondition,
					corev1.ConditionFalse,
					condition.RequestedReason,
					condition.DeploymentReadyRunningMessage,
				)

				ss := th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)
				Expect(ss.Spec.Template.Spec.ServiceAccountName).To(Equal("nova-sa"))
				Expect(int(*ss.Spec.Replicas)).To(Equal(1))
				Expect(ss.Spec.Template.Spec.Volumes).To(HaveLen(1))
				Expect(ss.Spec.Template.Spec.Containers).To(HaveLen(1))
				Expect(ss.Spec.Selector.MatchLabels).To(Equal(map[string]string{"service": "nova-novncproxy", "cell": "cell1"}))

				container := ss.Spec.Template.Spec.Containers[0]
				Expect(container.VolumeMounts).To(HaveLen(2))
				Expect(container.Image).To(Equal(ContainerImage))

				Expect(container.LivenessProbe.HTTPGet.Port.IntVal).To(Equal(int32(6080)))
				Expect(container.ReadinessProbe.HTTPGet.Port.IntVal).To(Equal(int32(6080)))

			})

			When("the StatefulSet has at least one Replica ready", func() {
				BeforeEach(func() {
					th.ExpectConditionWithDetails(
						cell1.NoVNCProxyName,
						ConditionGetterFunc(NoVNCProxyConditionGetter),
						condition.DeploymentReadyCondition,
						corev1.ConditionFalse,
						condition.RequestedReason,
						condition.DeploymentReadyRunningMessage,
					)
					th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)
				})

				It("reports that the StatefulSet is ready", func() {
					th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)
					th.ExpectCondition(
						cell1.NoVNCProxyName,
						ConditionGetterFunc(NoVNCProxyConditionGetter),
						condition.DeploymentReadyCondition,
						corev1.ConditionTrue,
					)

					noVNCProxyName := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
					Expect(noVNCProxyName.Status.ReadyCount).To(BeNumerically(">", 0))
				})
			})

			It("exposes the service", func() {
				th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)
				th.ExpectCondition(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.CreateServiceReadyCondition,
					corev1.ConditionTrue,
				)
				service := th.GetService(types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "nova-novncproxy-cell1-public"})
				Expect(service.Labels["service"]).To(Equal("nova-novncproxy"))
				Expect(service.Labels["cell"]).To(Equal("cell1"))
				// Service object name stays per-cell; the port name is the bare "public" endpoint string.
				Expect(service.Name).To(Equal("nova-novncproxy-cell1-public"))
				Expect(service.Spec.Ports[0].Name).To(Equal("public"))
				// for novnc we only expose a public service intentionally
				th.AssertServiceDoesNotExist(types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "nova-novncproxy-cell1-internal"})
			})

			It("is Ready", func() {
				th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

				th.ExpectCondition(
					cell1.NoVNCProxyName,
					ConditionGetterFunc(NoVNCProxyConditionGetter),
					condition.ReadyCondition,
					corev1.ConditionTrue,
				)
			})
		})
	})
	When("NovaNoVNCProxy CR is created without container image defined", func() {
		BeforeEach(func() {
			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["containerImage"] = ""
			novncproxy := CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec)
			DeferCleanup(th.DeleteInstance, novncproxy)
		})
		It("has the expected container image default", func() {
			novaNoVNCProxyDefault := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
			Expect(novaNoVNCProxyDefault.Spec.ContainerImage).To(Equal(util.GetEnvVar("RELATED_IMAGE_NOVA_NOVNC_IMAGE_URL_DEFAULT", novav1.NovaNoVNCContainerImage)))
		})
	})
})

var _ = Describe("NovaNoVNCProxy controller", func() {
	BeforeEach(func() {
		mariadb.CreateMariaDBDatabase(cell1.MariaDBDatabaseName.Namespace, cell1.MariaDBDatabaseName.Name, mariadbv1.MariaDBDatabaseSpec{})
		DeferCleanup(k8sClient.Delete, ctx, mariadb.GetMariaDBDatabase(cell1.MariaDBDatabaseName))

		// only cell DB accounts are needed as novanovncproxy_controller does
		// not create configurations with the API DB account

		cell0Account, cell0Secret := mariadb.CreateMariaDBAccountAndSecret(
			cell0.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, cell0Account)
		DeferCleanup(k8sClient.Delete, ctx, cell0Secret)

		cell1Account, cell1Secret := mariadb.CreateMariaDBAccountAndSecret(
			cell1.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, cell1Account)
		DeferCleanup(k8sClient.Delete, ctx, cell1Secret)

		memcachedSpec := infra.GetDefaultMemcachedSpec()
		DeferCleanup(infra.DeleteMemcached, infra.CreateMemcached(novaNames.NovaName.Namespace, MemcachedInstance, memcachedSpec))
		infra.SimulateMemcachedReady(novaNames.MemcachedNamespace)

	})

	When(" is created with networkAttachments", func() {
		BeforeEach(func() {
			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["networkAttachments"] = []string{"internalapi"}
			DeferCleanup(th.DeleteInstance, CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec))
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))
		})

		It("reports that the definition is missing", func() {
			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.NetworkAttachmentsReadyCondition,
				corev1.ConditionFalse,
				condition.ErrorReason,
				"NetworkAttachment resources missing: internalapi",
			)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
			)
		})
		It("reports that network attachment is missing", func() {
			internalNoVNCName := types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "internalapi"}
			nad := th.CreateNetworkAttachmentDefinition(internalNoVNCName)
			DeferCleanup(th.DeleteInstance, nad)

			ss := th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)

			expectedAnnotation, err := json.Marshal(
				[]networkv1.NetworkSelectionElement{
					{
						Name:             "internalapi",
						Namespace:        cell1.NoVNCProxyName.Namespace,
						InterfaceRequest: "internalapi",
					}})
			Expect(err).ShouldNot(HaveOccurred())
			Expect(ss.Spec.Template.ObjectMeta.Annotations).To(
				HaveKeyWithValue("k8s.v1.cni.cncf.io/networks", string(expectedAnnotation)),
			)

			// We don't add network attachment status annotations to the Pods
			// to simulate that the network attachments are missing.
			th.SimulateStatefulSetReplicaReadyWithPods(cell1.NoVNCProxyStatefulSetName, map[string][]string{})

			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.NetworkAttachmentsReadyCondition,
				corev1.ConditionFalse,
				condition.ErrorReason,
				"NetworkAttachments error occurred "+
					"not all pods have interfaces with ips as configured in NetworkAttachments: [internalapi]",
			)
		})
		It("reports that an IP is missing", func() {
			internalNoVNCName := types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "internalapi"}
			nad := th.CreateNetworkAttachmentDefinition(internalNoVNCName)
			DeferCleanup(th.DeleteInstance, nad)

			ss := th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)

			expectedAnnotation, err := json.Marshal(
				[]networkv1.NetworkSelectionElement{
					{
						Name:             "internalapi",
						Namespace:        cell1.NoVNCProxyName.Namespace,
						InterfaceRequest: "internalapi",
					}})
			Expect(err).ShouldNot(HaveOccurred())
			Expect(ss.Spec.Template.ObjectMeta.Annotations).To(
				HaveKeyWithValue("k8s.v1.cni.cncf.io/networks", string(expectedAnnotation)),
			)

			// We simulate that there is no IP associated with the internalapi
			// network attachment
			th.SimulateStatefulSetReplicaReadyWithPods(
				cell1.NoVNCProxyStatefulSetName,
				map[string][]string{cell1.NoVNCProxyName.Namespace + "/internalapi": {}},
			)

			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.NetworkAttachmentsReadyCondition,
				corev1.ConditionFalse,
				condition.ErrorReason,
				"NetworkAttachments error occurred "+
					"not all pods have interfaces with ips as configured in NetworkAttachments: [internalapi]",
			)
		})
		It("reports NetworkAttachmentsReady if the Pods got the proper annotations", func() {
			internalNoVNCName := types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "internalapi"}
			nad := th.CreateNetworkAttachmentDefinition(internalNoVNCName)
			DeferCleanup(th.DeleteInstance, nad)

			th.SimulateStatefulSetReplicaReadyWithPods(
				cell1.NoVNCProxyStatefulSetName,
				map[string][]string{cell1.NoVNCProxyName.Namespace + "/internalapi": {"10.0.0.1"}},
			)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.NetworkAttachmentsReadyCondition,
				corev1.ConditionTrue,
			)

			Eventually(func(g Gomega) {
				instance := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
				g.Expect(instance.Status.NetworkAttachments).To(
					Equal(map[string][]string{cell1.NoVNCProxyName.Namespace + "/internalapi": {"10.0.0.1"}}))

			}, timeout, interval).Should(Succeed())

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)
		})
	})

	When("NovaNoVNCProxy is created with service override with endpointURL set", func() {

		BeforeEach(func() {
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))

			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			serviceOverride := map[string]any{
				"endpointURL": "http://nova-novncproxy-cell1-" + novaNames.Namespace + ".apps-crc.testing",
				"metadata": map[string]map[string]string{
					"labels": {
						"service": "nova-novncproxy",
					},
				},
			}

			spec["override"] = map[string]any{
				"service": serviceOverride,
			}

			noVNC := CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec)
			DeferCleanup(th.DeleteInstance, noVNC)
		})

		It("creates ClusterIP service", func() {
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			// As the public endpoint is configured to be created via overrides
			// as a route, the annotation gets added and type is ClusterIP
			service := th.GetService(types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "nova-novncproxy-cell1-public"})
			Expect(service.Annotations).To(
				HaveKeyWithValue("core.openstack.org/ingress_create", "true"))
			Expect(service.Labels).To(
				HaveKeyWithValue("service", "nova-novncproxy"))
			Expect(service.Spec.Type).To(Equal(corev1.ServiceTypeClusterIP))

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)
		})
	})

	When("NovaNoVNCProxy is created with service override with no endpointURL set", func() {

		BeforeEach(func() {
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))

			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			serviceOverride := map[string]any{
				"metadata": map[string]map[string]string{
					"annotations": {
						"metallb.universe.tf/address-pool":    "osp-internalapi",
						"metallb.universe.tf/allow-shared-ip": "osp-internalapi",
						"metallb.universe.tf/loadBalancerIPs": "internal-lb-ip-1,internal-lb-ip-2",
					},
					"labels": {
						"service": "nova-novncproxy",
					},
				},
				"spec": map[string]any{
					"type": "LoadBalancer",
				},
			}

			spec["override"] = map[string]any{
				"service": serviceOverride,
			}

			noVNC := CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec)
			DeferCleanup(th.DeleteInstance, noVNC)
		})

		It("creates LoadBalancer service", func() {
			th.SimulateLoadBalancerServiceIP(types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "nova-novncproxy-cell1-public"})
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			// As the endpoint has service override configured it
			// gets a LoadBalancer Service with MetalLB annotations
			service := th.GetService(types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "nova-novncproxy-cell1-public"})
			Expect(service.Annotations).To(
				HaveKeyWithValue("core.openstack.org/ingress_create", "false"))
			// the public endpoint's DNS is user-managed: no dnsmasq hostname
			Expect(service.Annotations).NotTo(HaveKey(commonservice.AnnotationHostnameKey))
			Expect(service.Annotations).To(
				HaveKeyWithValue("metallb.universe.tf/address-pool", "osp-internalapi"))
			Expect(service.Annotations).To(
				HaveKeyWithValue("metallb.universe.tf/allow-shared-ip", "osp-internalapi"))
			Expect(service.Annotations).To(
				HaveKeyWithValue("metallb.universe.tf/loadBalancerIPs", "internal-lb-ip-1,internal-lb-ip-2"))
			Expect(service.Labels).To(
				HaveKeyWithValue("service", "nova-novncproxy"))
			Expect(service.Spec.Type).To(Equal(corev1.ServiceTypeLoadBalancer))

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)
		})
	})

	When("NovaNoVNCProxy is created with service override with endpointURL set on a LoadBalancer", func() {
		publicHost := "nova-novncproxy-cell1.example.org"
		publicURL := "http://" + publicHost

		BeforeEach(func() {
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))

			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["override"] = map[string]any{
				"service": map[string]any{
					"endpointURL": publicURL,
					"spec":        map[string]any{"type": "LoadBalancer"},
				},
			}
			noVNC := CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec)
			DeferCleanup(th.DeleteInstance, noVNC)
		})

		It("does not set the dnsmasq hostname annotation on the public LoadBalancer Service", func() {
			svcName := types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "nova-novncproxy-cell1-public"}

			th.SimulateLoadBalancerServiceIP(svcName)
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			Eventually(func(g Gomega) {
				service := th.GetService(svcName)
				g.Expect(service.Name).To(Equal("nova-novncproxy-cell1-public"))
				g.Expect(service.Spec.Ports[0].Name).To(Equal("public"))
				g.Expect(service.Annotations).NotTo(HaveKey(commonservice.AnnotationHostnameKey))
			}, timeout, interval).Should(Succeed())
		})

		It("removes a stale dnsmasq hostname annotation left by a previous release", func() {
			svcName := types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "nova-novncproxy-cell1-public"}

			th.SimulateLoadBalancerServiceIP(svcName)
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			// simulate a registration (as left by a previous release); the update triggers a reconcile
			Eventually(func(g Gomega) {
				svc := th.GetService(svcName)
				svc.Annotations[commonservice.AnnotationHostnameKey] = "nova-novncproxy-cell1-public.stale.svc"
				g.Expect(k8sClient.Update(ctx, svc)).To(Succeed())
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				svc := th.GetService(svcName)
				g.Expect(svc.Annotations).NotTo(HaveKey(commonservice.AnnotationHostnameKey))
			}, timeout, interval).Should(Succeed())
		})
	})

	When("NovaNoVNCProxy is reconfigured", func() {
		neutronEndpoint := types.NamespacedName{}
		cinderEndpoint := types.NamespacedName{}

		BeforeEach(func() {
			neutronEndpoint = types.NamespacedName{Name: "neutron", Namespace: novaNames.Namespace}
			DeferCleanup(keystone.DeleteKeystoneEndpoint, keystone.CreateKeystoneEndpoint(neutronEndpoint))
			keystone.SimulateKeystoneEndpointReady(neutronEndpoint)
			cinderEndpoint = types.NamespacedName{Name: "cinder", Namespace: novaNames.Namespace}
			DeferCleanup(keystone.DeleteKeystoneEndpoint, keystone.CreateKeystoneEndpoint(cinderEndpoint))
			keystone.SimulateKeystoneEndpointReady(cinderEndpoint)

			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))

			noVNCProxy := CreateNovaNoVNCProxy(cell1.NoVNCProxyName, GetDefaultNovaNoVNCProxySpec(cell1))
			DeferCleanup(th.DeleteInstance, noVNCProxy)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ServiceConfigReadyCondition,
				corev1.ConditionTrue,
			)

			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)
		})

		It("applies new NetworkAttachments configuration", func() {
			Eventually(func(g Gomega) {
				noVNCProxy := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
				noVNCProxy.Spec.NetworkAttachments = append(noVNCProxy.Spec.NetworkAttachments, "internalapi")

				g.Expect(k8sClient.Update(ctx, noVNCProxy)).To(Succeed())
			}, timeout, interval).Should(Succeed())

			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.NetworkAttachmentsReadyCondition,
				corev1.ConditionFalse,
				condition.ErrorReason,
				"NetworkAttachment resources missing: internalapi",
			)
			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
				condition.ErrorReason,
				"NetworkAttachment resources missing: internalapi",
			)

			internalAPINADName := types.NamespacedName{Namespace: cell1.NoVNCProxyName.Namespace, Name: "internalapi"}
			DeferCleanup(th.DeleteInstance, th.CreateNetworkAttachmentDefinition(internalAPINADName))

			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.NetworkAttachmentsReadyCondition,
				corev1.ConditionFalse,
				condition.ErrorReason,
				"NetworkAttachments error occurred "+
					"not all pods have interfaces with ips as configured in NetworkAttachments: [internalapi]",
			)
			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
				condition.ErrorReason,
				"NetworkAttachments error occurred "+
					"not all pods have interfaces with ips as configured in NetworkAttachments: [internalapi]",
			)

			th.SimulateStatefulSetReplicaReadyWithPods(
				cell1.NoVNCProxyStatefulSetName,
				map[string][]string{cell1.NoVNCProxyName.Namespace + "/internalapi": {"10.0.0.1"}},
			)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.NetworkAttachmentsReadyCondition,
				corev1.ConditionTrue,
			)

			Eventually(func(g Gomega) {
				noVNCProxy := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
				g.Expect(noVNCProxy.Status.NetworkAttachments).To(
					Equal(map[string][]string{cell1.NoVNCProxyName.Namespace + "/internalapi": {"10.0.0.1"}}))

			}, timeout, interval).Should(Succeed())

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)
		})

		It("updates the deployment if neutron internal endpoint changes", func() {
			originalConfigHash := GetEnvVarValue(
				th.GetStatefulSet(cell1.NoVNCProxyName).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			Expect(originalConfigHash).NotTo(Equal(""))

			keystone.UpdateKeystoneEndpoint(neutronEndpoint, "internal", "https://neutron-internal")
			logger.Info("Reconfigured")

			// Assert that the CONFIG_HASH of the StateFulSet is changed due to this reconfiguration
			Eventually(func(g Gomega) {
				currentConfigHash := GetEnvVarValue(
					th.GetStatefulSet(cell1.NoVNCProxyName).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
				g.Expect(originalConfigHash).NotTo(Equal(currentConfigHash))

			}, timeout, interval).Should(Succeed())
		})

		It("updates the deployment if neutron internal endpoint gets deleted", func() {
			originalConfigHash := GetEnvVarValue(
				th.GetStatefulSet(cell1.NoVNCProxyName).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			Expect(originalConfigHash).NotTo(Equal(""))

			keystone.DeleteKeystoneEndpoint(neutronEndpoint)
			logger.Info("Reconfigured")

			// Assert that the CONFIG_HASH of the StateFulSet is changed due to this reconfiguration
			Eventually(func(g Gomega) {
				currentConfigHash := GetEnvVarValue(
					th.GetStatefulSet(cell1.NoVNCProxyName).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
				g.Expect(originalConfigHash).NotTo(Equal(currentConfigHash))

			}, timeout, interval).Should(Succeed())
		})
	})
	When("starts zero replicas", func() {
		BeforeEach(func() {
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))

			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["replicas"] = 0
			noVNCProxy := CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec)
			DeferCleanup(th.DeleteInstance, noVNCProxy)
		})
		It("and deployment is Ready", func() {
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)
			ss := th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)
			Expect(int(*ss.Spec.Replicas)).To(Equal(0))
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.DeploymentReadyCondition,
				corev1.ConditionTrue,
			)

		})
	})
	When("NoVNCProxy CR instance is deleted", func() {
		BeforeEach(func() {
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))
			DeferCleanup(th.DeleteInstance, CreateNovaNoVNCProxy(cell1.NoVNCProxyName, GetDefaultNovaNoVNCProxySpec(cell1)))
		})

		It("removes the finalizer from Memcached", func() {
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)
			memcached := infra.GetMemcached(novaNames.MemcachedNamespace)
			Expect(memcached.Finalizers).To(ContainElement("openstack.org/novanovncproxy"))

			Eventually(func(g Gomega) {
				th.DeleteInstance(GetNovaNoVNCProxy(cell1.NoVNCProxyStatefulSetName))
				memcached := infra.GetMemcached(novaNames.MemcachedNamespace)
				g.Expect(memcached.Finalizers).NotTo(ContainElement("openstack.org/novanovncproxy"))
			}, timeout, interval).Should(Succeed())
		})
	})
})

var _ = Describe("NovaNoVNCProxy controller", func() {
	BeforeEach(func() {
		mariadb.CreateMariaDBDatabase(cell1.MariaDBDatabaseName.Namespace, cell1.MariaDBDatabaseName.Name, mariadbv1.MariaDBDatabaseSpec{})
		DeferCleanup(k8sClient.Delete, ctx, mariadb.GetMariaDBDatabase(cell1.MariaDBDatabaseName))

		mariadb.SimulateMariaDBTLSDatabaseCompleted(cell1.MariaDBDatabaseName)

		// only cell DB accounts are needed as novanovncproxy_controller does
		// not create configurations with the API DB account

		cell0Account, cell0Secret := mariadb.CreateMariaDBAccountAndSecret(
			cell0.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, cell0Account)
		DeferCleanup(k8sClient.Delete, ctx, cell0Secret)

		cell1Account, cell1Secret := mariadb.CreateMariaDBAccountAndSecret(
			cell1.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, cell1Account)
		DeferCleanup(k8sClient.Delete, ctx, cell1Secret)

	})

	When("NovaNoVNCProxy is created with service and CA bundle cert secret", func() {
		BeforeEach(func() {
			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["tls"] = map[string]any{
				"service": map[string]any{
					"secretName": ptr.To(novaNames.InternalCertSecretName.Name),
				},
				"caBundleSecretName": novaNames.CaBundleSecretName.Name,
			}
			memcachedSpec := infra.GetDefaultMemcachedSpec()

			DeferCleanup(infra.DeleteMemcached, infra.CreateMemcached(novaNames.NovaName.Namespace, MemcachedInstance, memcachedSpec))
			infra.SimulateTLSMemcachedReady(novaNames.MemcachedNamespace)
			DeferCleanup(th.DeleteInstance, CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec))
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))
		})

		It("reports that the CA secret is missing", func() {
			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionFalse,
				condition.ErrorReason,
				fmt.Sprintf("TLSInput is missing: %s", novaNames.CaBundleSecretName.Name),
			)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
			)
		})

		It("reports that the service cert secret is missing", func() {
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))

			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionFalse,
				condition.RequestedReason,
				fmt.Sprintf("TLSInput is missing: secrets \"%s in namespace %s\" not found",
					novaNames.InternalCertSecretName.Name, novaNames.InternalCertSecretName.Namespace),
			)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
			)
		})

		It("creates a StatefulSet for nova-novncproxy service with TLS CA cert attached", func() {
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.InternalCertSecretName))
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionTrue,
			)

			ss := th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)

			// Check the resulting deployment fields
			Expect(int(*ss.Spec.Replicas)).To(Equal(1))
			Expect(ss.Spec.Template.Spec.Volumes).To(HaveLen(3))
			Expect(ss.Spec.Template.Spec.Containers).To(HaveLen(1))

			// cert deployment volumes
			th.AssertVolumeExists(novaNames.CaBundleSecretName.Name, ss.Spec.Template.Spec.Volumes)
			th.AssertVolumeExists("nova-novncproxy-tls-certs", ss.Spec.Template.Spec.Volumes)

			// CA container certs
			apiContainer := ss.Spec.Template.Spec.Containers[0]
			th.AssertVolumeMountExists(novaNames.CaBundleSecretName.Name, "tls-ca-bundle.pem", apiContainer.VolumeMounts)
			th.AssertVolumeMountExists("nova-novncproxy-tls-certs", "tls.key", apiContainer.VolumeMounts)
			th.AssertVolumeMountExists("nova-novncproxy-tls-certs", "tls.crt", apiContainer.VolumeMounts)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)

			configDataMap := th.GetSecret(
				types.NamespacedName{
					Namespace: cell1.NoVNCProxyName.Namespace,
					Name:      fmt.Sprintf("%s-config-data", cell1.NoVNCProxyName.Name),
				},
			)
			Expect(configDataMap).ShouldNot(BeNil())
			Expect(configDataMap.Data).Should(HaveKey("01-nova.conf"))
			configData := string(configDataMap.Data["01-nova.conf"])
			Expect(configData).Should(ContainSubstring("ssl_only=true"))
			Expect(configData).Should(ContainSubstring("cert=/etc/pki/tls/certs/nova-novncproxy.crt"))
			Expect(configData).Should(ContainSubstring("key=/etc/pki/tls/private/nova-novncproxy.key"))
			Expect(configData).Should(Not(ContainSubstring("auth_schemes=vencrypt,none")))
			Expect(configData).Should(Not(ContainSubstring("vencrypt_client_key=/etc/pki/tls/private/vencrypt.key")))
			Expect(configData).Should(Not(ContainSubstring("vencrypt_client_cert=/etc/pki/tls/certs/vencrypt.crt")))
			Expect(configData).Should(Not(ContainSubstring("vencrypt_ca_certs=/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem")))

			configData = string(configDataMap.Data["01-nova.conf"])
			Expect(configData).Should(
				ContainSubstring("backend = oslo_cache.memcache_pool"))
			Expect(configData).Should(
				ContainSubstring(fmt.Sprintf("memcache_servers=memcached-0.memcached.%s.svc:11211,memcached-1.memcached.%s.svc:11211,memcached-2.memcached.%s.svc:11211",
					novaNames.Namespace, novaNames.Namespace, novaNames.Namespace)))
			Expect(configData).Should(
				ContainSubstring(fmt.Sprintf("memcached_servers=memcached-0.memcached.%s.svc:11211,memcached-1.memcached.%s.svc:11211,memcached-2.memcached.%s.svc:11211",
					novaNames.Namespace, novaNames.Namespace, novaNames.Namespace)))
			Expect(configData).Should(
				ContainSubstring("tls_enabled=true"))

			myCnf := configDataMap.Data["my.cnf"]
			Expect(myCnf).To(
				ContainSubstring("[client]\nssl-ca=/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem\nssl=1"))
		})

		It("reconfigures the NovaNoVNCProxy pod when CA changes", func() {
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.InternalCertSecretName))
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionTrue,
			)

			ss := th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)

			// Check the resulting deployment fields
			Expect(int(*ss.Spec.Replicas)).To(Equal(1))
			Expect(ss.Spec.Template.Spec.Volumes).To(HaveLen(3))
			Expect(ss.Spec.Template.Spec.Containers).To(HaveLen(1))

			// Grab the current config hash
			originalHash := GetEnvVarValue(
				th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			Expect(originalHash).NotTo(BeEmpty())

			// Change the content of the CA secret
			th.UpdateSecret(novaNames.CaBundleSecretName, "tls-ca-bundle.pem", []byte("DifferentCAData"))

			// Assert that the deployment is updated
			Eventually(func(g Gomega) {
				newHash := GetEnvVarValue(
					th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
				g.Expect(newHash).NotTo(BeEmpty())
				g.Expect(newHash).NotTo(Equal(originalHash))
			}, timeout, interval).Should(Succeed())
		})
	})

	When("NovaNoVNCProxy is created with vencrypt and CA bundle cert secret", func() {
		BeforeEach(func() {
			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["tls"] = map[string]any{
				"vencrypt": map[string]any{
					"secretName": ptr.To(novaNames.VNCProxyVencryptCertSecretName.Name),
				},
				"caBundleSecretName": novaNames.CaBundleSecretName.Name,
			}
			memcachedSpec := infra.GetDefaultMemcachedSpec()

			DeferCleanup(infra.DeleteMemcached, infra.CreateMemcached(novaNames.NovaName.Namespace, MemcachedInstance, memcachedSpec))
			infra.SimulateTLSMemcachedReady(novaNames.MemcachedNamespace)
			DeferCleanup(th.DeleteInstance, CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec))
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))
		})

		It("reports that the CA secret is missing", func() {
			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionFalse,
				condition.ErrorReason,
				fmt.Sprintf("TLSInput is missing: %s", novaNames.CaBundleSecretName.Name),
			)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
			)
		})

		It("reports that the vencrypt cert secret is missing", func() {
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))

			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionFalse,
				condition.RequestedReason,
				fmt.Sprintf("TLSInput is missing: secrets \"%s in namespace %s\" not found",
					novaNames.VNCProxyVencryptCertSecretName.Name, novaNames.VNCProxyVencryptCertSecretName.Namespace),
			)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
			)
		})

		It("creates a StatefulSet for nova-novncproxy service with TLS CA cert attached", func() {
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.VNCProxyVencryptCertSecretName))
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionTrue,
			)

			ss := th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)

			// Check the resulting deployment fields
			Expect(int(*ss.Spec.Replicas)).To(Equal(1))
			Expect(ss.Spec.Template.Spec.Volumes).To(HaveLen(3))
			Expect(ss.Spec.Template.Spec.Containers).To(HaveLen(1))

			// cert deployment volumes
			th.AssertVolumeExists(novaNames.CaBundleSecretName.Name, ss.Spec.Template.Spec.Volumes)
			th.AssertVolumeExists("vencrypt-tls-certs", ss.Spec.Template.Spec.Volumes)

			// CA container certs
			apiContainer := ss.Spec.Template.Spec.Containers[0]
			th.AssertVolumeMountExists(novaNames.CaBundleSecretName.Name, "tls-ca-bundle.pem", apiContainer.VolumeMounts)
			th.AssertVolumeMountExists("vencrypt-tls-certs", "tls.key", apiContainer.VolumeMounts)
			th.AssertVolumeMountExists("vencrypt-tls-certs", "tls.crt", apiContainer.VolumeMounts)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)

			configDataMap := th.GetSecret(
				types.NamespacedName{
					Namespace: cell1.NoVNCProxyName.Namespace,
					Name:      fmt.Sprintf("%s-config-data", cell1.NoVNCProxyName.Name),
				},
			)
			Expect(configDataMap).ShouldNot(BeNil())
			Expect(configDataMap.Data).Should(HaveKey("01-nova.conf"))
			configData := string(configDataMap.Data["01-nova.conf"])
			Expect(configData).Should(Not(ContainSubstring("ssl_only=true")))
			Expect(configData).Should(Not(ContainSubstring("cert=/etc/pki/tls/certs/nova-novncproxy.crt")))
			Expect(configData).Should(Not(ContainSubstring("key=/etc/pki/tls/private/nova-novncproxy.key")))
			Expect(configData).Should(ContainSubstring("auth_schemes=vencrypt,none"))
			Expect(configData).Should(ContainSubstring("vencrypt_client_key=/etc/pki/tls/private/vencrypt.key"))
			Expect(configData).Should(ContainSubstring("vencrypt_client_cert=/etc/pki/tls/certs/vencrypt.crt"))
			Expect(configData).Should(ContainSubstring("vencrypt_ca_certs=/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem"))

			configData = string(configDataMap.Data["01-nova.conf"])
			Expect(configData).Should(
				ContainSubstring("backend = oslo_cache.memcache_pool"))
			Expect(configData).Should(
				ContainSubstring(fmt.Sprintf("memcache_servers=memcached-0.memcached.%s.svc:11211,memcached-1.memcached.%s.svc:11211,memcached-2.memcached.%s.svc:11211",
					novaNames.Namespace, novaNames.Namespace, novaNames.Namespace)))
			Expect(configData).Should(
				ContainSubstring(fmt.Sprintf("memcached_servers=memcached-0.memcached.%s.svc:11211,memcached-1.memcached.%s.svc:11211,memcached-2.memcached.%s.svc:11211",
					novaNames.Namespace, novaNames.Namespace, novaNames.Namespace)))
			Expect(configData).Should(
				ContainSubstring("tls_enabled=true"))

			myCnf := configDataMap.Data["my.cnf"]
			Expect(myCnf).To(
				ContainSubstring("[client]\nssl-ca=/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem\nssl=1"))
		})

		It("reconfigures the NovaNoVNCProxy pod when CA changes", func() {
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.VNCProxyVencryptCertSecretName))
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionTrue,
			)

			ss := th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)

			// Check the resulting deployment fields
			Expect(int(*ss.Spec.Replicas)).To(Equal(1))
			Expect(ss.Spec.Template.Spec.Volumes).To(HaveLen(3))
			Expect(ss.Spec.Template.Spec.Containers).To(HaveLen(1))

			// Grab the current config hash
			originalHash := GetEnvVarValue(
				th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			Expect(originalHash).NotTo(BeEmpty())

			// Change the content of the CA secret
			th.UpdateSecret(novaNames.CaBundleSecretName, "tls-ca-bundle.pem", []byte("DifferentCAData"))

			// Assert that the deployment is updated
			Eventually(func(g Gomega) {
				newHash := GetEnvVarValue(
					th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
				g.Expect(newHash).NotTo(BeEmpty())
				g.Expect(newHash).NotTo(Equal(originalHash))
			}, timeout, interval).Should(Succeed())
		})
	})

	When("NovaNoVNCProxy is created with both service, vencrypt and CA bundle cert secret", func() {
		BeforeEach(func() {
			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["tls"] = map[string]any{
				"service": map[string]any{
					"secretName": ptr.To(novaNames.InternalCertSecretName.Name),
				},
				"vencrypt": map[string]any{
					"secretName": ptr.To(novaNames.VNCProxyVencryptCertSecretName.Name),
				},
				"caBundleSecretName": novaNames.CaBundleSecretName.Name,
			}
			memcachedSpec := infra.GetDefaultMemcachedSpec()

			DeferCleanup(infra.DeleteMemcached, infra.CreateMemcached(novaNames.NovaName.Namespace, MemcachedInstance, memcachedSpec))
			infra.SimulateTLSMemcachedReady(novaNames.MemcachedNamespace)
			DeferCleanup(th.DeleteInstance, CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec))
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))
		})

		It("reports that the CA secret is missing", func() {
			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionFalse,
				condition.ErrorReason,
				fmt.Sprintf("TLSInput is missing: %s", novaNames.CaBundleSecretName.Name),
			)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
			)
		})

		It("reports that the service cert secret is missing", func() {
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))

			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionFalse,
				condition.RequestedReason,
				fmt.Sprintf("TLSInput is missing: secrets \"%s in namespace %s\" not found",
					novaNames.InternalCertSecretName.Name, novaNames.InternalCertSecretName.Namespace),
			)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
			)
		})

		It("reports that the vencrypt cert secret is missing", func() {
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.InternalCertSecretName))

			th.ExpectConditionWithDetails(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionFalse,
				condition.RequestedReason,
				fmt.Sprintf("TLSInput is missing: secrets \"%s in namespace %s\" not found",
					novaNames.VNCProxyVencryptCertSecretName.Name, novaNames.VNCProxyVencryptCertSecretName.Namespace),
			)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
			)
		})

		It("creates a StatefulSet for nova-novncproxy service with TLS CA cert attached", func() {
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.InternalCertSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.VNCProxyVencryptCertSecretName))
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionTrue,
			)

			ss := th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)

			// Check the resulting deployment fields
			Expect(int(*ss.Spec.Replicas)).To(Equal(1))
			Expect(ss.Spec.Template.Spec.Volumes).To(HaveLen(4))
			Expect(ss.Spec.Template.Spec.Containers).To(HaveLen(1))

			// cert deployment volumes
			th.AssertVolumeExists(novaNames.CaBundleSecretName.Name, ss.Spec.Template.Spec.Volumes)
			th.AssertVolumeExists("nova-novncproxy-tls-certs", ss.Spec.Template.Spec.Volumes)
			th.AssertVolumeExists("vencrypt-tls-certs", ss.Spec.Template.Spec.Volumes)

			// CA container certs
			apiContainer := ss.Spec.Template.Spec.Containers[0]
			th.AssertVolumeMountExists(novaNames.CaBundleSecretName.Name, "tls-ca-bundle.pem", apiContainer.VolumeMounts)
			th.AssertVolumeMountExists("nova-novncproxy-tls-certs", "tls.key", apiContainer.VolumeMounts)
			th.AssertVolumeMountExists("nova-novncproxy-tls-certs", "tls.crt", apiContainer.VolumeMounts)
			th.AssertVolumeMountExists("vencrypt-tls-certs", "tls.key", apiContainer.VolumeMounts)
			th.AssertVolumeMountExists("vencrypt-tls-certs", "tls.crt", apiContainer.VolumeMounts)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)

			configDataMap := th.GetSecret(
				types.NamespacedName{
					Namespace: cell1.NoVNCProxyName.Namespace,
					Name:      fmt.Sprintf("%s-config-data", cell1.NoVNCProxyName.Name),
				},
			)
			Expect(configDataMap).ShouldNot(BeNil())
			Expect(configDataMap.Data).Should(HaveKey("01-nova.conf"))
			configData := string(configDataMap.Data["01-nova.conf"])
			Expect(configData).Should(ContainSubstring("ssl_only=true"))
			Expect(configData).Should(ContainSubstring("cert=/etc/pki/tls/certs/nova-novncproxy.crt"))
			Expect(configData).Should(ContainSubstring("key=/etc/pki/tls/private/nova-novncproxy.key"))
			Expect(configData).Should(ContainSubstring("auth_schemes=vencrypt,none"))
			Expect(configData).Should(ContainSubstring("vencrypt_client_key=/etc/pki/tls/private/vencrypt.key"))
			Expect(configData).Should(ContainSubstring("vencrypt_client_cert=/etc/pki/tls/certs/vencrypt.crt"))
			Expect(configData).Should(ContainSubstring("vencrypt_ca_certs=/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem"))

			configData = string(configDataMap.Data["01-nova.conf"])
			Expect(configData).Should(
				ContainSubstring("backend = oslo_cache.memcache_pool"))
			Expect(configData).Should(
				ContainSubstring(fmt.Sprintf("memcache_servers=memcached-0.memcached.%s.svc:11211,memcached-1.memcached.%s.svc:11211,memcached-2.memcached.%s.svc:11211",
					novaNames.Namespace, novaNames.Namespace, novaNames.Namespace)))
			Expect(configData).Should(
				ContainSubstring(fmt.Sprintf("memcached_servers=memcached-0.memcached.%s.svc:11211,memcached-1.memcached.%s.svc:11211,memcached-2.memcached.%s.svc:11211",
					novaNames.Namespace, novaNames.Namespace, novaNames.Namespace)))
			Expect(configData).Should(
				ContainSubstring("tls_enabled=true"))

			myCnf := configDataMap.Data["my.cnf"]
			Expect(myCnf).To(
				ContainSubstring("[client]\nssl-ca=/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem\nssl=1"))
		})

		It("reconfigures the NovaNoVNCProxy pod when CA changes", func() {
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.InternalCertSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.VNCProxyVencryptCertSecretName))
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionTrue,
			)

			ss := th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName)

			// Check the resulting deployment fields
			Expect(int(*ss.Spec.Replicas)).To(Equal(1))
			Expect(ss.Spec.Template.Spec.Volumes).To(HaveLen(4))
			Expect(ss.Spec.Template.Spec.Containers).To(HaveLen(1))

			// Grab the current config hash
			originalHash := GetEnvVarValue(
				th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
			Expect(originalHash).NotTo(BeEmpty())

			// Change the content of the CA secret
			th.UpdateSecret(novaNames.CaBundleSecretName, "tls-ca-bundle.pem", []byte("DifferentCAData"))

			// Assert that the deployment is updated
			Eventually(func(g Gomega) {
				newHash := GetEnvVarValue(
					th.GetStatefulSet(cell1.NoVNCProxyStatefulSetName).Spec.Template.Spec.Containers[0].Env, "CONFIG_HASH", "")
				g.Expect(newHash).NotTo(BeEmpty())
				g.Expect(newHash).NotTo(Equal(originalHash))
			}, timeout, interval).Should(Succeed())
		})
	})

	When("NovaNoVNCProxy is created with a wrong topologyRef", func() {
		BeforeEach(func() {
			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			// We reference a topology that does not exist in the current namespace
			spec["topologyRef"] = map[string]any{"name": "foo"}

			memcachedSpec := infra.GetDefaultMemcachedSpec()
			DeferCleanup(infra.DeleteMemcached, infra.CreateMemcached(novaNames.NovaName.Namespace, MemcachedInstance, memcachedSpec))
			DeferCleanup(th.DeleteInstance, CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec))
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))
			infra.SimulateMemcachedReady(novaNames.MemcachedNamespace)
		})
		It("points to a non existing topology CR", func() {
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TopologyReadyCondition,
				corev1.ConditionFalse,
			)
			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionFalse,
			)
		})
	})

	When("NovaNoVNCProxy is created with topology", func() {
		var topologyRefNoVNC topologyv1.TopoRef
		var topologyRefAlt topologyv1.TopoRef
		var expectedTopologySpec []corev1.TopologySpreadConstraint
		BeforeEach(func() {
			// Build the topology Spec
			var topologySpec map[string]any
			topologySpec, expectedTopologySpec = GetSampleTopologySpec(cell1.NoVNCProxyName.Name)

			// Create Test Topologies
			_, topologyRefAlt = infra.CreateTopology(novaNames.NovaTopologies[0], topologySpec)
			_, topologyRefNoVNC = infra.CreateTopology(novaNames.NovaTopologies[5], topologySpec)

			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["topologyRef"] = map[string]any{"name": topologyRefNoVNC.Name}

			memcachedSpec := infra.GetDefaultMemcachedSpec()
			DeferCleanup(infra.DeleteMemcached, infra.CreateMemcached(novaNames.NovaName.Namespace, MemcachedInstance, memcachedSpec))
			infra.SimulateMemcachedReady(novaNames.MemcachedNamespace)
			DeferCleanup(th.DeleteInstance, CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec))
			DeferCleanup(
				k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))
		})
		It("sets lastAppliedTopology field in NovaNoVNCProxy topology .Status", func() {
			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)
			instance := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
			Expect(instance.Status.LastAppliedTopology).ToNot(BeNil())
			Expect(instance.Status.LastAppliedTopology).To(Equal(&topologyRefNoVNC))

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TopologyReadyCondition,
				corev1.ConditionTrue,
			)

			Eventually(func(g Gomega) {
				ss := th.GetStatefulSet(cell1.NoVNCProxyName)
				podTemplate := ss.Spec.Template.Spec
				g.Expect(podTemplate.TopologySpreadConstraints).ToNot(BeNil())
				g.Expect(podTemplate.Affinity).To(BeNil())
			}, timeout, interval).Should(Succeed())

			// Check finalizer is set to topologyRefNoVNC
			Eventually(func(g Gomega) {
				tp := infra.GetTopology(types.NamespacedName{
					Name:      topologyRefNoVNC.Name,
					Namespace: topologyRefNoVNC.Namespace,
				})
				finalizers := tp.GetFinalizers()
				g.Expect(finalizers).To(ContainElement(
					fmt.Sprintf("openstack.org/novanovncproxy-%s", cell1.NoVNCProxyName.Name)))
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				tpAlt := infra.GetTopology(types.NamespacedName{
					Name:      topologyRefAlt.Name,
					Namespace: topologyRefAlt.Namespace,
				})
				finalizers := tpAlt.GetFinalizers()
				g.Expect(finalizers).ToNot(ContainElement(
					fmt.Sprintf("openstack.org/novanovncproxy-%s", cell1.NoVNCProxyName.Name)))
			}, timeout, interval).Should(Succeed())
		})
		It("updates lastAppliedTopology in NovaNoVNCProxy .Status", func() {
			Eventually(func(g Gomega) {
				instance := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
				instance.Spec.TopologyRef = &topologyRefAlt
				g.Expect(k8sClient.Update(ctx, instance)).To(Succeed())
			}, timeout, interval).Should(Succeed())

			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyStatefulSetName)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TopologyReadyCondition,
				corev1.ConditionTrue,
			)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ReadyCondition,
				corev1.ConditionTrue,
			)

			Eventually(func(g Gomega) {
				instance := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
				g.Expect(instance.Status.LastAppliedTopology).ToNot(BeNil())
				g.Expect(instance.Status.LastAppliedTopology).To(Equal(&topologyRefAlt))
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				ss := th.GetStatefulSet(cell1.NoVNCProxyName)
				podTemplate := ss.Spec.Template.Spec
				g.Expect(podTemplate.TopologySpreadConstraints).ToNot(BeNil())
				g.Expect(podTemplate.Affinity).To(BeNil())
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				ss := th.GetStatefulSet(cell1.NoVNCProxyName)
				podTemplate := ss.Spec.Template.Spec
				g.Expect(podTemplate.TopologySpreadConstraints).To(Equal(expectedTopologySpec))
			}, timeout, interval).Should(Succeed())

			// Check finalizer is set to topologyRefAlt and is not set to
			// topologyRef
			Eventually(func(g Gomega) {
				tpAlt := infra.GetTopology(types.NamespacedName{
					Name:      topologyRefAlt.Name,
					Namespace: topologyRefAlt.Namespace,
				})
				finalizers := tpAlt.GetFinalizers()
				g.Expect(finalizers).To(ContainElement(
					fmt.Sprintf("openstack.org/novanovncproxy-%s", cell1.NoVNCProxyName.Name)))
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				tp := infra.GetTopology(types.NamespacedName{
					Name:      topologyRefNoVNC.Name,
					Namespace: topologyRefNoVNC.Namespace,
				})
				finalizers := tp.GetFinalizers()
				g.Expect(finalizers).ToNot(ContainElement(
					fmt.Sprintf("openstack.org/novanovncproxy-%s", cell1.NoVNCProxyName.Name)))
			}, timeout*10, interval).Should(Succeed())
		})
		It("removes topologyRef from NovaNoVNCProxy spec", func() {
			Eventually(func(g Gomega) {
				instance := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
				instance.Spec.TopologyRef = nil
				g.Expect(k8sClient.Update(ctx, instance)).To(Succeed())
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				instance := GetNovaNoVNCProxy(cell1.NoVNCProxyName)
				g.Expect(instance.Status.LastAppliedTopology).Should(BeNil())
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				ss := th.GetStatefulSet(cell1.NoVNCProxyName)
				podTemplate := ss.Spec.Template.Spec
				g.Expect(podTemplate.TopologySpreadConstraints).To(BeNil())
				// Default Pod AntiAffinity is applied in this case
				g.Expect(podTemplate.Affinity).ToNot(BeNil())
			}, timeout, interval).Should(Succeed())

			// Check finalizer is not set anymore
			Eventually(func(g Gomega) {
				tp := infra.GetTopology(types.NamespacedName{
					Name:      topologyRefNoVNC.Name,
					Namespace: topologyRefNoVNC.Namespace,
				})
				finalizers := tp.GetFinalizers()
				g.Expect(finalizers).ToNot(ContainElement(
					fmt.Sprintf("openstack.org/novanovncproxy-%s", cell1.NoVNCProxyName.Name)))
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				tpAlt := infra.GetTopology(types.NamespacedName{
					Name:      topologyRefAlt.Name,
					Namespace: topologyRefAlt.Namespace,
				})
				finalizers := tpAlt.GetFinalizers()
				g.Expect(finalizers).ToNot(ContainElement(
					fmt.Sprintf("openstack.org/novanovncproxy-%s", cell1.NoVNCProxyName.Name)))
			}, timeout, interval).Should(Succeed())
		})
	})
})

var _ = Describe("NovaNoVNCProxy controller", func() {
	BeforeEach(func() {
		mariadb.CreateMariaDBDatabase(cell1.MariaDBDatabaseName.Namespace, cell1.MariaDBDatabaseName.Name, mariadbv1.MariaDBDatabaseSpec{})
		DeferCleanup(k8sClient.Delete, ctx, mariadb.GetMariaDBDatabase(cell1.MariaDBDatabaseName))

		// only cell DB accounts are needed as novanovncproxy_controller does
		// not create configurations with the API DB account

		cell0Account, cell0Secret := mariadb.CreateMariaDBAccountAndSecret(
			cell0.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, cell0Account)
		DeferCleanup(k8sClient.Delete, ctx, cell0Secret)

		cell1Account, cell1Secret := mariadb.CreateMariaDBAccountAndSecret(
			cell1.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, cell1Account)
		DeferCleanup(k8sClient.Delete, ctx, cell1Secret)

		mariadb.SimulateMariaDBTLSDatabaseCompleted(cell1.MariaDBDatabaseName)

		memcachedSpec := infra.GetDefaultMemcachedSpec()
		// Create Memcached with MTLS auth
		DeferCleanup(infra.DeleteMemcached, infra.CreateMTLSMemcached(novaNames.NovaName.Namespace, MemcachedInstance, memcachedSpec))
		infra.SimulateMTLSMemcachedReady(novaNames.MemcachedNamespace)
	})

	When("NovaNoVNCProxy is configured for MTLS memcached auth", func() {
		BeforeEach(func() {
			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["tls"] = map[string]any{
				"service": map[string]any{
					"secretName": ptr.To(novaNames.InternalCertSecretName.Name),
				},
				"vencrypt": map[string]any{
					"secretName": ptr.To(novaNames.VNCProxyVencryptCertSecretName.Name),
				},
				"caBundleSecretName": novaNames.CaBundleSecretName.Name,
			}

			DeferCleanup(
				k8sClient.Delete, ctx, CreateCellInternalSecret(cell1, map[string][]byte{}))
			DeferCleanup(th.DeleteInstance, CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec))
		})

		It("creates a StatefulSet for nova-novncproxy service with MTLS certs attached", func() {
			format.MaxLength = 0
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCABundleSecret(novaNames.CaBundleSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.InternalCertSecretName))
			DeferCleanup(k8sClient.Delete, ctx, th.CreateCertSecret(novaNames.VNCProxyVencryptCertSecretName))

			th.SimulateStatefulSetReplicaReady(cell1.NoVNCProxyName)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.TLSInputReadyCondition,
				corev1.ConditionTrue,
			)

			ss := th.GetStatefulSet(cell1.NoVNCProxyName)
			// Check the resulting statefulset fields
			Expect(int(*ss.Spec.Replicas)).To(Equal(1))

			// MTLS additional volume
			Expect(ss.Spec.Template.Spec.Volumes).To(HaveLen(5))
			Expect(ss.Spec.Template.Spec.Containers).To(HaveLen(1))

			// MTLS additional volume
			th.AssertVolumeExists(novaNames.MTLSSecretName.Name, ss.Spec.Template.Spec.Volumes)

			// novncproxy container certs
			novncproxyContainer := ss.Spec.Template.Spec.Containers[0]

			// MTLS additional volumemounts
			th.AssertVolumeMountExists(novaNames.MTLSSecretName.Name, "tls.key", novncproxyContainer.VolumeMounts)
			th.AssertVolumeMountExists(novaNames.MTLSSecretName.Name, "tls.crt", novncproxyContainer.VolumeMounts)
			th.AssertVolumeMountExists(novaNames.MTLSSecretName.Name, "ca.crt", novncproxyContainer.VolumeMounts)

			configDataMap := th.GetSecret(cell1.CellNoVNCProxyNameConfigDataName)
			Expect(configDataMap).ShouldNot(BeNil())

			configData := string(configDataMap.Data["01-nova.conf"])

			// MTLS - [cache]
			Expect(configData).Should(
				ContainSubstring("tls_certfile=/etc/pki/tls/certs/mtls.crt"))
			Expect(configData).Should(
				ContainSubstring("tls_keyfile=/etc/pki/tls/private/mtls.key"))
			Expect(configData).Should(
				ContainSubstring("tls_cafile=/etc/pki/tls/certs/mtls-ca.crt"))
			// MTLS - [keystone_authtoken]
			Expect(configData).Should(
				ContainSubstring("memcache_tls_certfile = /etc/pki/tls/certs/mtls.crt"))
			Expect(configData).Should(
				ContainSubstring("memcache_tls_keyfile = /etc/pki/tls/private/mtls.key"))
			Expect(configData).Should(
				ContainSubstring("memcache_tls_cafile = /etc/pki/tls/certs/mtls-ca.crt"))
			Expect(configData).Should(
				ContainSubstring("memcache_tls_enabled = true"))
		})

	})
})

var _ = Describe("NovaNoVNCProxy controller", func() {
	BeforeEach(func() {
		mariadb.CreateMariaDBDatabase(cell1.MariaDBDatabaseName.Namespace, cell1.MariaDBDatabaseName.Name, mariadbv1.MariaDBDatabaseSpec{})
		DeferCleanup(k8sClient.Delete, ctx, mariadb.GetMariaDBDatabase(cell1.MariaDBDatabaseName))

		cell0Account, cell0Secret := mariadb.CreateMariaDBAccountAndSecret(
			cell0.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, cell0Account)
		DeferCleanup(k8sClient.Delete, ctx, cell0Secret)

		cell1Account, cell1Secret := mariadb.CreateMariaDBAccountAndSecret(
			cell1.MariaDBAccountName, mariadbv1.MariaDBAccountSpec{})
		DeferCleanup(k8sClient.Delete, ctx, cell1Account)
		DeferCleanup(k8sClient.Delete, ctx, cell1Secret)

		DeferCleanup(
			k8sClient.Delete, ctx, CreateDefaultCellInternalSecret(cell1))

		memcachedSpec := infra.GetDefaultMemcachedSpec()
		DeferCleanup(infra.DeleteMemcached, infra.CreateMemcached(novaNames.NovaName.Namespace, MemcachedInstance, memcachedSpec))
		infra.SimulateMemcachedReady(novaNames.MemcachedNamespace)
	})

	When("NovaNoVNCProxy is created with ApplicationCredential data in parent secret", func() {
		BeforeEach(func() {
			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			vnc := CreateNovaNoVNCProxy(cell1.NoVNCProxyName, spec)
			DeferCleanup(th.DeleteInstance, vnc)

			th.ExpectCondition(
				cell1.NoVNCProxyName,
				ConditionGetterFunc(NoVNCProxyConditionGetter),
				condition.ServiceConfigReadyCondition,
				corev1.ConditionTrue,
			)
		})

		It("should render ApplicationCredential auth in config when AC data is in parent secret", func() {
			acID := "test-ac-id"
			acSecret := "test-ac-secret"

			// Update parent secret with AC data (simulating what Nova controller does)
			Eventually(func(g Gomega) {
				sec := &corev1.Secret{}
				g.Expect(k8sClient.Get(ctx, cell1.InternalCellSecretName, sec)).To(Succeed())
				sec.Data["ACID"] = []byte(acID)
				sec.Data["ACSecret"] = []byte(acSecret)
				g.Expect(k8sClient.Update(ctx, sec)).To(Succeed())
			}, timeout, interval).Should(Succeed())

			Eventually(func(g Gomega) {
				cfgSecret := th.GetSecret(cell1.CellNoVNCProxyNameConfigDataName)
				g.Expect(cfgSecret).NotTo(BeNil())

				conf := string(cfgSecret.Data["01-nova.conf"])

				// AC auth is configured
				g.Expect(conf).To(ContainSubstring("auth_type = v3applicationcredential"))
				g.Expect(conf).To(ContainSubstring("application_credential_id = " + acID))
				g.Expect(conf).To(ContainSubstring("application_credential_secret = " + acSecret))
				// oslo_limit is configured
				g.Expect(conf).To(ContainSubstring("[oslo_limit]"))
				g.Expect(conf).NotTo(ContainSubstring("system_scope"))
			}, timeout, interval).Should(Succeed())
		})
	})
})
