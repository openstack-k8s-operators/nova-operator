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

// Package testhelpers provides envtest utilities shared between the
// functional test suites of the services this operator manages.
package testhelpers

import (
	"fmt"

	"github.com/onsi/gomega"

	common_test "github.com/openstack-k8s-operators/lib-common/modules/common/test/helpers"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// DeleteInstanceWithDependents emulates k8s' garbage collection for
// controller-owned CRs within the instance's test namespace as envtest does
// not run that garbage collector controller. The instance must have a UID.
// The kinds parameter lists the GroupVersionKinds that may appear in the
// ownership tree, owners first so their reconcilers cannot recreate
// dependent CRs.
func DeleteInstanceWithDependents(
	tc *common_test.TestHelper, instance client.Object, kinds []schema.GroupVersionKind,
) {
	uid := instance.GetUID()
	gomega.Expect(uid).NotTo(gomega.BeEmpty(), "cleanup requires the UID of the created instance")
	namespace := instance.GetNamespace()

	// Wait for each owner to disappear before looking for its dependents.
	// This picks up children created while the owner was still reconciling.
	owners := []client.Object{instance}
	const maxCleanupDepth = 10
	for depth := 0; len(owners) > 0 && depth < maxCleanupDepth; depth++ {
		deletedOwners := make(map[types.UID]struct{}, len(owners))
		for _, owner := range owners {
			ownerUID := owner.GetUID()
			current := owner.DeepCopyObject().(client.Object)
			err := tc.K8sClient.Get(tc.Ctx, client.ObjectKeyFromObject(owner), current)
			gomega.Expect(client.IgnoreNotFound(err)).To(gomega.Succeed())
			if err == nil && current.GetUID() == ownerUID {
				tc.DeleteInstance(current, client.Preconditions{UID: &ownerUID})
			}
			deletedOwners[ownerUID] = struct{}{}
		}

		owners = nil
		for _, gvk := range kinds {
			list, err := listResources(tc, namespace, gvk)
			gomega.Expect(err).NotTo(gomega.HaveOccurred(), "listing %s in %s", gvk, namespace)
			for i := range list.Items {
				item := &list.Items[i]
				owner := metav1.GetControllerOfNoCopy(item)
				if owner == nil {
					continue
				}
				if _, found := deletedOwners[owner.UID]; found {
					item.SetGroupVersionKind(gvk)
					owners = append(owners, item)
				}
			}
		}
	}
}

// listResources lists the PartialObjectMetadata of the CRs of the given kind
// in the namespace.
func listResources(
	tc *common_test.TestHelper, namespace string, gvk schema.GroupVersionKind,
) (*metav1.PartialObjectMetadataList, error) {
	list := &metav1.PartialObjectMetadataList{}
	list.SetGroupVersionKind(gvk.GroupVersion().WithKind(gvk.Kind + "List"))
	err := tc.K8sClient.List(tc.Ctx, list, client.InNamespace(namespace))
	return list, err
}

// AssertNoRemainingResources asserts that no CR of the given kinds remains in
// the namespace. Register it with DeferCleanup in a BeforeEach to detect
// leaked CRs after each test case. Leaking these CRs could trigger
// reconciles in the operator during later test cases causing interference or
// excessive logging that in turn leads to excessive memory usage.
func AssertNoRemainingResources(
	tc *common_test.TestHelper, namespace string, kinds []schema.GroupVersionKind,
) {
	var remaining []string
	for _, gvk := range kinds {
		list, err := listResources(tc, namespace, gvk)
		gomega.Expect(err).NotTo(gomega.HaveOccurred(), "listing %s in %s", gvk, namespace)
		for _, item := range list.Items {
			remaining = append(remaining, fmt.Sprintf("%s/%s", gvk.Kind, item.Name))
		}
	}
	gomega.Expect(remaining).To(gomega.BeEmpty(),
		"resources remain after cleanup in namespace %s", namespace)
}
