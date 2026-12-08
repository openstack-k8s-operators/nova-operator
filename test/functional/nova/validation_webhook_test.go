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
	"errors"
	"fmt"
	"strings"

	. "github.com/onsi/ginkgo/v2" //revive:disable:dot-imports
	. "github.com/onsi/gomega"    //revive:disable:dot-imports
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	k8s_errors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Entries used to test topology validation webhook at different levels
var (
	topLevelEntry = Entry("top-level topologyRef", func() (
		map[string]any, string, string) {
		spec := GetDefaultNovaSpec()
		cell0 := GetDefaultNovaCellTemplate()
		spec["cellTemplates"] = map[string]any{"cell0": cell0}
		return spec, "Nova", novaNames.NovaName.Name
	})
	apiEntry = Entry("api sub CR", func() (
		map[string]any, string, string) {
		spec := GetDefaultNovaAPISpec(novaNames)
		return spec, "NovaAPI", novaNames.APIName.Name
	})
	schedulerEntry = Entry("scheduler sub CR", func() (
		map[string]any, string, string) {
		spec := GetDefaultNovaSchedulerSpec(novaNames)
		return spec, "NovaScheduler", novaNames.SchedulerName.Name
	})
	metadataEntry = Entry("metadata sub CR", func() (
		map[string]any, string, string) {
		spec := GetDefaultNovaMetadataSpec(novaNames.MetadataName)
		return spec, "NovaMetadata", novaNames.MetadataName.Name
	})
	cellEntry = Entry("cell0 topologyRef", func() (
		map[string]any, string, string) {
		spec := GetDefaultNovaCellTemplate()
		return spec, "NovaCell", cell0.CellName
	})
	cell0MetadataEntry = Entry("cell0 metadata topologyRef", func() (
		map[string]any, string, string) {
		spec := GetDefaultNovaMetadataSpec(cell0.MetadataName)
		return spec, "NovaMetadata", cell0.ConductorName.Name
	})
	cell0ConductorEntry = Entry("cell0 conductor topologyRef", func() (
		map[string]any, string, string) {
		spec := GetDefaultNovaConductorSpec(cell0)
		return spec, "NovaConductor", cell0.ConductorName.Name
	})
	cell0NoVNCProxyEntry = Entry("cell0 NoVNCProxy topologyRef", func() (
		map[string]any, string, string) {
		spec := GetDefaultNovaNoVNCProxySpec(cell0)
		return spec, "NovaNoVNCProxy", cell0.NoVNCProxyName.Name
	})
	cell0ComputeEntry = Entry("cell0 compute topologyRef", func() (
		map[string]any, string, string) {
		spec := GetDefaultNovaComputeSpec(cell0)
		return spec, "NovaCompute", cell0.NovaComputeName.Name
	})
)

var _ = Describe("Nova validation", func() {
	It("rejects Nova with metadata in cell0", func() {
		spec := GetDefaultNovaSpec()
		spec["metadataServiceTemplate"] = map[string]any{
			"enabled": false,
		}
		cell0Template := GetDefaultNovaCellTemplate()
		cell0Template["metadataServiceTemplate"] = map[string]any{
			"enabled": true,
		}

		spec["cellTemplates"] = map[string]any{
			"cell0": cell0Template,
			// note that this is intentional to test that metadata 1 is allowed
			// in cell1 but not in cell0
			"cell1": cell0Template,
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates[cell0].metadataServiceTemplate.enabled: " +
					"Invalid value: true: should be false for cell0"),
		)
	})
	It("rejects NovaCell with metadata in cell0", func() {
		spec := GetDefaultNovaCellSpec(cell0)
		spec["metadataServiceTemplate"] = map[string]any{
			"enabled": true,
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaCell",
			"metadata": map[string]any{
				"name":      cell0.CellCRName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaCell"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.metadataServiceTemplate.enabled: " +
					"Invalid value: true: should be false for cell0"),
		)
	})
	It("rejects Nova with NoVNCProxy in cell0", func() {
		spec := GetDefaultNovaSpec()
		cell0Template := GetDefaultNovaCellTemplate()
		cell0Template["noVNCProxyServiceTemplate"] = map[string]any{
			"enabled": true,
		}

		spec["cellTemplates"] = map[string]any{
			"cell0": cell0Template,
			// note that this is intentional to test that novncproxy is allowed
			// in cell1 but not in cell0
			"cell1": cell0Template,
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates[cell0].noVNCProxyServiceTemplate.enabled: " +
					"Invalid value: true: should be false for cell0"),
		)
	})
	It("rejects NovaCell with NoVNCProxy in cell0", func() {
		spec := GetDefaultNovaCellSpec(cell0)
		spec["noVNCProxyServiceTemplate"] = map[string]any{
			"enabled": true,
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaCell",
			"metadata": map[string]any{
				"name":      cell0.CellCRName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaCell"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.noVNCProxyServiceTemplate.enabled: " +
					"Invalid value: true: should be false for cell0"),
		)
	})
	It("rejects Nova with too long cell name", func() {
		spec := GetDefaultNovaSpec()
		cell0Template := GetDefaultNovaCellTemplate()
		spec["cellTemplates"] = map[string]any{
			"cell0": cell0Template,
			// the limit is 35 chars, this is 5 + 31
			"cell1" + strings.Repeat("x", 31): cell0Template,
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates[cell1xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx]: " +
					"Invalid value: \"cell1xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\": " +
					"should be shorter than 36 characters"),
		)
	})
	DescribeTable("rejects Nova with wrong cell name format", func(cellName string) {
		spec := GetDefaultNovaSpec()
		cell0Template := GetDefaultNovaCellTemplate()
		spec["cellTemplates"] = map[string]any{
			"cell0": cell0Template,
			// the limit is 35 chars, this is 5 + 31
			cellName: cell0Template,
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				fmt.Sprintf(
					"invalid: spec.cellTemplates[%s]: Invalid value: "+
						"\"%s\": should match with the regex", cellName, cellName),
			),
		)
	},
		Entry("cell name starts with a capital letter", "Cell1xx"),
		Entry("cell name contain wrong signs", "cell1$xx__"),
		Entry("cell name contain upper case", "cellMy"),
	)
	It("rejects NovaCell with too long cell name", func() {
		cell := GetCellNames(novaNames.NovaName, "cell1"+strings.Repeat("x", 31))
		spec := GetDefaultNovaCellSpec(cell)
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaCell",
			"metadata": map[string]any{
				"name":      cell0.CellCRName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}
		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaCell"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellName: " +
					"Invalid value: \"cell1xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\": " +
					"should be shorter than 36 characters"),
		)
	})
	It("rejects Nova with multiple errors", func() {
		spec := GetDefaultNovaSpec()
		spec["metadataServiceTemplate"] = map[string]any{
			"enabled": false,
		}
		cell0Template := GetDefaultNovaCellTemplate()
		cell0Template["metadataServiceTemplate"] = map[string]any{
			"enabled": true,
		}

		spec["cellTemplates"] = map[string]any{
			// error: this is cell0 with metadata
			"cell0": cell0Template,
			// error: this is a too long cell name
			"cell1" + strings.Repeat("x", 31): cell0Template,
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Details.Causes).To(HaveLen(2))
		Expect(statusError.ErrStatus.Details.Causes).To(
			ContainElement(metav1.StatusCause{
				Type:    "FieldValueInvalid",
				Message: "Invalid value: true: should be false for cell0",
				Field:   "spec.cellTemplates[cell0].metadataServiceTemplate.enabled",
			}),
		)
		Expect(statusError.ErrStatus.Details.Causes).To(
			ContainElement(metav1.StatusCause{
				Type: "FieldValueInvalid",
				Message: "Invalid value: \"cell1xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\": " +
					"should be shorter than 36 characters",
				Field: "spec.cellTemplates[cell1xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx]",
			}),
		)
	})
	It("rejects Nova if cell0 is missing", func() {
		spec := GetDefaultNovaSpec()
		cell1Template := GetDefaultNovaCellTemplate()

		spec["cellTemplates"] = map[string]any{
			// We explicitly not define cell0 template to trigger the
			// validation
			"cell1": cell1Template,
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates: Required value: " +
					"cell0 specification is missing, cell0 key is required in cellTemplates"),
		)
	})
	It("rejects Nova if cell0 contains novacomputetemplates", func() {
		spec := GetDefaultNovaSpec()
		cell0 := GetDefaultNovaCellTemplate()
		cell0["novaComputeTemplates"] = map[string]any{
			ironicComputeName: GetDefaultNovaComputeTemplate(),
		}
		spec["cellTemplates"] = map[string]any{"cell0": cell0}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates[cell0].novaComputeTemplates: " +
					"Invalid value: \"novaComputeTemplates\": should have zero elements for cell0",
			),
		)
	})
	It("rejects Nova with too long compute name", func() {
		spec := GetDefaultNovaSpec()
		cell0 := GetDefaultNovaCellTemplate()
		cell1 := GetDefaultNovaCellTemplate()
		cell1["novaComputeTemplates"] = map[string]any{
			ironicComputeName + strings.Repeat("x", 31): GetDefaultNovaComputeTemplate(),
		}
		spec["cellTemplates"] = map[string]any{"cell0": cell0, "cell1": cell1}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}
		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates[cell1]." +
					"novaComputeTemplates[ironic-computexxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx]: " +
					"Invalid value: \"ironic-computexxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\": " +
					"should be shorter than 20 characters",
			),
		)
	})
	It("check NovaCompute validation with replicas = nil", func() {
		spec := GetDefaultNovaSpec()
		cell0 := GetDefaultNovaCellTemplate()
		cell1 := GetDefaultNovaCellTemplate()
		novaCompute := GetDefaultNovaComputeTemplate()
		novaCompute["replicas"] = nil
		cell1["novaComputeTemplates"] = map[string]any{
			ironicComputeName: novaCompute,
		}
		spec["cellTemplates"] = map[string]any{"cell0": cell0, "cell1": cell1}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}
		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(Succeed())
		DeferCleanup(th.DeleteInstance, unstructuredObj)
	})
	It("rejects ironic NovaCompute with replicas > 1", func() {
		spec := GetDefaultNovaSpec()
		cell0 := GetDefaultNovaCellTemplate()
		cell1 := GetDefaultNovaCellTemplate()
		novaCompute := GetDefaultNovaComputeTemplate()
		novaCompute["replicas"] = 2
		cell1["novaComputeTemplates"] = map[string]any{
			ironicComputeName: novaCompute,
		}
		spec["cellTemplates"] = map[string]any{"cell0": cell0, "cell1": cell1}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))

		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates[cell1]." +
					"novaComputeTemplates[ironic-compute].replicas: " +
					"Invalid value: 2: should be max 1 for ironic.IronicDriver",
			),
		)
	})
	It("rejects NovaCell - cell0 contains novacomputetemplates", func() {
		spec := GetDefaultNovaCellSpec(cell0)
		spec["novaComputeTemplates"] = map[string]any{
			ironicComputeName: GetDefaultNovaComputeTemplate(),
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaCell",
			"metadata": map[string]any{
				"name":      cell0.CellCRName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}
		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaCell"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.novaComputeTemplates: " +
					"Invalid value: \"novaComputeTemplates\": should have zero elements for cell0",
			),
		)
	})
	It("rejects NovaCell with too long compute name", func() {
		spec := GetDefaultNovaCellSpec(cell1)
		spec["novaComputeTemplates"] = map[string]any{
			ironicComputeName + strings.Repeat("x", 31): GetDefaultNovaComputeTemplate(),
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaCell",
			"metadata": map[string]any{
				"name":      cell1.CellCRName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}
		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaCell"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.novaComputeTemplates[ironic-computexxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx]: " +
					"Invalid value: \"ironic-computexxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\": " +
					"should be shorter than 20 characters",
			),
		)
	})
	DescribeTable("rejects NovaCell with wrong compute name", func(computeName string) {
		spec := GetDefaultNovaCellSpec(cell1)
		spec["novaComputeTemplates"] = map[string]any{
			computeName: GetDefaultNovaComputeTemplate(),
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaCell",
			"metadata": map[string]any{
				"name":      cell1.CellCRName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}
		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaCell"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				fmt.Sprintf(
					"invalid: spec.novaComputeTemplates[%s]: Invalid value: "+
						"\"%s\": should match with the regex", computeName, computeName),
			),
		)
	},
		Entry("compute name starts with a capital letter", "Compute1xx"),
		Entry("compute name contain wrong signs", "compute1-xx__"),
		Entry("compute name contain upper case", "computeFake1"),
	)
	It("rejects Nova with metadata both on top and in cells", func() {
		spec := GetDefaultNovaSpec()
		spec["metadataServiceTemplate"] = map[string]any{
			"enabled": true,
		}
		cell0Template := GetDefaultNovaCellTemplate()
		cell1Template := GetDefaultNovaCellTemplate()
		cell1Template["metadataServiceTemplate"] = map[string]any{
			"enabled": true,
		}

		spec["cellTemplates"] = map[string]any{
			"cell0": cell0Template,
			"cell1": cell1Template,
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates[cell1].metadataServiceTemplate.enabled: " +
					"Invalid value: true: should be false " +
					"as metadata is enabled on the top level too. " +
					"The metadata service can be either enabled on top " +
					"or in the cells but not in both places at the same time.",
			),
		)
	})
	It("check Cell validation with duplicate messagingBus.cluster", func() {
		spec := GetDefaultNovaSpec()
		cell0 := GetDefaultNovaCellTemplate()
		cell1 := GetDefaultNovaCellTemplate()
		cell2 := GetDefaultNovaCellTemplate()
		cell1["messagingBus"] = map[string]any{
			"cluster": "rabbitmq-of-caerbannog",
		}
		cell2["messagingBus"] = map[string]any{
			"cluster": "rabbitmq-of-caerbannog",
		}
		spec["cellTemplates"] = map[string]any{"cell0": cell0, "cell1": cell1, "cell2": cell2}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}
		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"Invalid value: \"rabbitmq-of-caerbannog\": RabbitMqCluster " +
					"CR need to be uniq per cell. It's duplicated with cell:",
			),
		)
	})
	It("rejects NovaAPI with wrong defaultConfigOverwrite", func() {
		spec := GetDefaultNovaAPISpec(novaNames)
		spec["defaultConfigOverwrite"] = map[string]any{
			"policy.yaml":   "custom policy",
			"api-paste.ini": "custom paste config",
			"foo.conf":      "wrong custom config",
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaAPI",
			"metadata": map[string]any{
				"name":      novaNames.APIName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaAPI"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.defaultConfigOverwrite: " +
					"Invalid value: \"foo.conf\": Only the following keys " +
					"are valid: policy.yaml, api-paste.ini, nova_api_audit_map.conf",
			),
		)
	})
	It("rejects Nova with wrong defaultConfigOverwrite in NovaAPI", func() {
		spec := GetDefaultNovaSpec()
		spec["cellTemplates"] = map[string]any{
			"cell0": GetDefaultNovaCellTemplate(),
		}
		spec["apiServiceTemplate"] = map[string]any{
			"defaultConfigOverwrite": map[string]any{
				"policy.yaml":   "custom policy",
				"api-paste.ini": "custom paste config",
				"provider.yaml": "provider.yaml not supported here",
			},
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.apiServiceTemplate.defaultConfigOverwrite: " +
					"Invalid value: \"provider.yaml\": Only the following " +
					"keys are valid: policy.yaml, api-paste.ini, nova_api_audit_map.conf"),
		)
	})

	It("rejects NovaMetadata with wrong defaultConfigOverwrite", func() {
		spec := GetDefaultNovaMetadataSpec(novaNames.InternalTopLevelSecretName)
		spec["defaultConfigOverwrite"] = map[string]any{
			"policy.yaml":   "custom policy not supported",
			"api-paste.ini": "custom paste config",
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaMetadata",
			"metadata": map[string]any{
				"name":      novaNames.MetadataName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaMetadata"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.defaultConfigOverwrite: " +
					"Invalid value: \"policy.yaml\": Only the following keys " +
					"are valid: api-paste.ini",
			),
		)
	})
	It("rejects Nova with wrong defaultConfigOverwrite in top level NovaMetadata", func() {
		spec := GetDefaultNovaSpec()
		spec["cellTemplates"] = map[string]any{
			"cell0": GetDefaultNovaCellTemplate(),
		}
		spec["metadataServiceTemplate"] = map[string]any{
			"defaultConfigOverwrite": map[string]any{
				"policy.yaml":   "custom policy not supported",
				"api-paste.ini": "custom paste config",
			},
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.metadataServiceTemplate.defaultConfigOverwrite: " +
					"Invalid value: \"policy.yaml\": Only the following " +
					"keys are valid: api-paste.ini"),
		)
	})
	It("rejects Nova with wrong defaultConfigOverwrite in cell level NovaMetadata", func() {
		spec := GetDefaultNovaSpec()
		cell1 := GetDefaultNovaCellTemplate()
		cell1["metadataServiceTemplate"] = map[string]any{
			"defaultConfigOverwrite": map[string]any{
				"policy.yaml":   "custom policy not supported",
				"api-paste.ini": "custom paste config",
			},
		}
		spec["cellTemplates"] = map[string]any{
			"cell0": GetDefaultNovaCellTemplate(),
			"cell1": cell1,
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates[cell1].metadataServiceTemplate.defaultConfigOverwrite: " +
					"Invalid value: \"policy.yaml\": Only the following " +
					"keys are valid: api-paste.ini"),
		)
	})
	It("rejects NovaCompute with wrong defaultConfigOverwrite", func() {
		spec := GetDefaultNovaComputeSpec(cell1)
		spec["defaultConfigOverwrite"] = map[string]any{
			"policy.yaml":      "custom policy not supported",
			"provider123.yaml": "provider*.yaml is supported",
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaCompute",
			"metadata": map[string]any{
				"name":      cell1.NovaComputeName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaCompute"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.defaultConfigOverwrite: " +
					"Invalid value: \"policy.yaml\": " +
					"Only the following keys are valid: provider*.yaml",
			),
		)
	})
	It("rejects NovaCell with wrong defaultConfigOverwrite in computeTemplates", func() {
		spec := GetDefaultNovaCellSpec(cell1)
		novaCompute := GetDefaultNovaComputeTemplate()
		novaCompute["defaultConfigOverwrite"] = map[string]any{
			"policy.yaml":      "custom policy not supported",
			"provider123.yaml": "provider*.yaml is supported",
		}
		spec["novaComputeTemplates"] = map[string]any{
			ironicComputeName: novaCompute,
		}

		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaCell",
			"metadata": map[string]any{
				"name":      cell1.CellCRName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaCell"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.novaComputeTemplates[ironic-compute].defaultConfigOverwrite: " +
					"Invalid value: \"policy.yaml\": " +
					"Only the following keys are valid: provider*.yaml",
			),
		)
	})
	It("rejects Nova with wrong defaultConfigOverwrite in computeTemplates", func() {
		spec := GetDefaultNovaSpec()
		cell0 := GetDefaultNovaCellTemplate()
		cell1 := GetDefaultNovaCellTemplate()
		novaCompute := GetDefaultNovaComputeTemplate()
		novaCompute["defaultConfigOverwrite"] = map[string]any{
			"policy.yaml":      "custom policy not supported",
			"provider123.yaml": "provider*.yaml is supported",
		}
		cell1["novaComputeTemplates"] = map[string]any{
			ironicComputeName: novaCompute,
		}
		spec["cellTemplates"] = map[string]any{"cell0": cell0, "cell1": cell1}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}
		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates[cell1]." +
					"novaComputeTemplates[ironic-compute].defaultConfigOverwrite: " +
					"Invalid value: \"policy.yaml\": " +
					"Only the following keys are valid: provider*.yaml",
			),
		)
	})
	It("rejects NovaConductor with wrong dbPurge.Schedule", func() {
		spec := GetDefaultNovaConductorSpec(cell1)
		spec["dbPurge"] = map[string]any{
			"schedule": "* * * *",
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaConductor",
			"metadata": map[string]any{
				"name":      cell1.ConductorName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaConductor"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.dbPurge.schedule: " +
					"Invalid value: \"* * * *\": " +
					"expected exactly 5 fields, found 4: [* * * *]",
			),
		)
	})
	It("rejects NovaCell with wrong dbPurge.Schedule", func() {
		spec := GetDefaultNovaCellSpec(cell1)

		spec["dbPurge"] = map[string]any{
			"schedule": "* * * * * 1",
		}

		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaCell",
			"metadata": map[string]any{
				"name":      cell1.CellCRName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaCell"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.dbPurge.schedule: " +
					"Invalid value: \"* * * * * 1\": " +
					"expected exactly 5 fields, found 6: [* * * * * 1]",
			),
		)
	})
	It("rejects Nova with wrong dbPurge.Schedule in cellTemplate", func() {
		spec := GetDefaultNovaSpec()
		cell0 := GetDefaultNovaCellTemplate()
		cell1 := GetDefaultNovaCellTemplate()
		cell1["dbPurge"] = map[string]any{
			"schedule": "@dailyX",
		}
		spec["cellTemplates"] = map[string]any{"cell0": cell0, "cell1": cell1}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}
		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).Should(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.cellTemplates[cell1]." +
					"dbPurge.schedule: " +
					"Invalid value: \"@dailyX\": " +
					"unrecognized descriptor: @dailyX",
			),
		)
	})

	It("rejects NovaAPI wrong service override endpoint type", func() {
		spec := GetDefaultNovaAPISpec(novaNames)
		spec["override"] = map[string]any{
			"service": map[string]any{
				"internal": map[string]any{},
				"wrooong":  map[string]any{},
			},
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "NovaAPI",
			"metadata": map[string]any{
				"name":      novaNames.APIName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).To(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("NovaAPI"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.override.service[wrooong]: " +
					"Invalid value: \"wrooong\": invalid endpoint type: wrooong"),
		)
	})
	It("rejects Nova with wrong service override endpoint type in NovaAPI", func() {
		spec := GetDefaultNovaSpec()
		spec["cellTemplates"] = map[string]any{
			"cell0": GetDefaultNovaCellTemplate(),
		}
		spec["apiServiceTemplate"] = map[string]any{
			"override": map[string]any{
				"service": map[string]any{
					"internal": map[string]any{},
					"wrooong":  map[string]any{},
				},
			},
		}
		raw := map[string]any{
			"apiVersion": "nova.openstack.org/v1beta1",
			"kind":       "Nova",
			"metadata": map[string]any{
				"name":      novaNames.NovaName.Name,
				"namespace": novaNames.Namespace,
			},
			"spec": spec,
		}

		unstructuredObj := &unstructured.Unstructured{Object: raw}
		_, err := controllerutil.CreateOrPatch(
			ctx, k8sClient, unstructuredObj, func() error { return nil })

		Expect(err).To(HaveOccurred())
		var statusError *k8s_errors.StatusError
		Expect(errors.As(err, &statusError)).To(BeTrue())
		Expect(statusError.ErrStatus.Details.Kind).To(Equal("Nova"))
		Expect(statusError.ErrStatus.Message).To(
			ContainSubstring(
				"invalid: spec.apiServiceTemplate.override.service[wrooong]: " +
					"Invalid value: \"wrooong\": invalid endpoint type: wrooong"),
		)
	})
	DescribeTable("validates public and internal API port names on create and update",
		func(kind string, update bool) {
			namePrefix := novaNames.APIName.Name
			servicePath := []string{"spec", "override", "service"}
			if kind == "Nova" {
				namePrefix = novaNames.NovaName.Name
				servicePath = []string{"spec", "apiServiceTemplate", "override", "service"}
			}

			newObject := func(name string, overrides map[string]any) *unstructured.Unstructured {
				spec := GetDefaultNovaAPISpec(novaNames)
				if kind == "Nova" {
					spec = GetDefaultNovaSpec()
					spec["cellTemplates"] = map[string]any{"cell0": GetDefaultNovaCellTemplate()}
					spec["apiServiceTemplate"] = map[string]any{
						"override": map[string]any{"service": overrides},
					}
				} else {
					spec["override"] = map[string]any{"service": overrides}
				}

				return &unstructured.Unstructured{Object: map[string]any{
					"apiVersion": "nova.openstack.org/v1beta1",
					"kind":       kind,
					"metadata": map[string]any{
						"name":      name,
						"namespace": novaNames.Namespace,
					},
					"spec": spec,
				}}
			}

			for _, endpoint := range []string{"public", "internal"} {
				for _, valid := range []bool{true, false} {
					portName := "wrong"
					if valid {
						portName = endpoint
					}
					name := fmt.Sprintf("%s-%s-%t", namePrefix, endpoint, valid)
					portOverride := map[string]any{
						endpoint: map[string]any{
							"spec": map[string]any{
								"ports": []any{map[string]any{"name": portName, "port": int64(8774)}},
							},
						},
					}
					obj := newObject(name, map[string]any{})
					var err error
					if update {
						_, err = controllerutil.CreateOrPatch(ctx, k8sClient, obj, func() error { return nil })
						Expect(err).NotTo(HaveOccurred())
						DeferCleanup(th.DeleteInstance, obj)
						err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
							if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
								return err
							}
							if err := unstructured.SetNestedMap(obj.Object, portOverride, servicePath...); err != nil {
								return err
							}
							return k8sClient.Update(ctx, obj)
						})
					} else {
						obj = newObject(name, portOverride)
						_, err = controllerutil.CreateOrPatch(ctx, k8sClient, obj, func() error { return nil })
						if valid && err == nil {
							DeferCleanup(th.DeleteInstance, obj)
						}
					}

					if valid {
						Expect(err).NotTo(HaveOccurred())
					} else {
						Expect(err).To(HaveOccurred())
						path := strings.Join(servicePath, ".") + "[" + endpoint + "].spec.ports[0].name"
						Expect(err.Error()).To(ContainSubstring(
							fmt.Sprintf("invalid: %s: Invalid value: %q: must be %q", path, portName, endpoint),
						))
					}
				}
			}
		},
		Entry("NovaAPI create", "NovaAPI", false),
		Entry("NovaAPI update", "NovaAPI", true),
		Entry("embedded Nova API template create", "Nova", false),
		Entry("embedded Nova API template update", "Nova", true),
	)
	DescribeTable("validates NoVNCProxy service port name on create and update",
		func(kind string, update bool) {
			namePrefix := cell1.NoVNCProxyName.Name
			servicePath := []string{"spec", "override", "service"}
			errPath := "spec.override.service.spec.ports[0].name"
			if kind == "Nova" {
				namePrefix = novaNames.NovaName.Name
				servicePath = []string{"spec", "cellTemplates", "cell1", "noVNCProxyServiceTemplate", "override", "service"}
				errPath = "spec.cellTemplates[cell1].noVNCProxyServiceTemplate.override.service.spec.ports[0].name"
			}

			newObject := func(name string, overrides map[string]any) *unstructured.Unstructured {
				spec := GetDefaultNovaNoVNCProxySpec(cell1)
				if kind == "Nova" {
					spec = GetDefaultNovaSpec()
					cell1Template := GetDefaultNovaCellTemplate()
					cell1Template["noVNCProxyServiceTemplate"] = map[string]any{
						"enabled":  true,
						"override": map[string]any{"service": overrides},
					}
					spec["cellTemplates"] = map[string]any{
						"cell0": GetDefaultNovaCellTemplate(),
						"cell1": cell1Template,
					}
				} else {
					spec["override"] = map[string]any{"service": overrides}
				}

				return &unstructured.Unstructured{Object: map[string]any{
					"apiVersion": "nova.openstack.org/v1beta1",
					"kind":       kind,
					"metadata": map[string]any{
						"name":      name,
						"namespace": novaNames.Namespace,
					},
					"spec": spec,
				}}
			}

			// NoVNCProxy exposes a single public endpoint, so "public" is the only valid port name.
			for _, valid := range []bool{true, false} {
				portName := "wrong"
				if valid {
					portName = "public"
				}
				name := fmt.Sprintf("%s-%t", namePrefix, valid)
				portOverride := map[string]any{
					"spec": map[string]any{
						"ports": []any{map[string]any{"name": portName, "port": int64(6080)}},
					},
				}
				obj := newObject(name, map[string]any{})
				var err error
				if update {
					_, err = controllerutil.CreateOrPatch(ctx, k8sClient, obj, func() error { return nil })
					Expect(err).NotTo(HaveOccurred())
					DeferCleanup(th.DeleteInstance, obj)
					err = retry.RetryOnConflict(retry.DefaultRetry, func() error {
						if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(obj), obj); err != nil {
							return err
						}
						if err := unstructured.SetNestedMap(obj.Object, portOverride, servicePath...); err != nil {
							return err
						}
						return k8sClient.Update(ctx, obj)
					})
				} else {
					obj = newObject(name, portOverride)
					_, err = controllerutil.CreateOrPatch(ctx, k8sClient, obj, func() error { return nil })
					if valid && err == nil {
						DeferCleanup(th.DeleteInstance, obj)
					}
				}

				if valid {
					Expect(err).NotTo(HaveOccurred())
				} else {
					Expect(err).To(HaveOccurred())
					Expect(err.Error()).To(ContainSubstring(
						fmt.Sprintf("invalid: %s: Invalid value: %q: must be %q", errPath, portName, "public"),
					))
				}
			}
		},
		Entry("NovaNoVNCProxy create", "NovaNoVNCProxy", false),
		Entry("NovaNoVNCProxy update", "NovaNoVNCProxy", true),
		Entry("embedded Nova cell NoVNCProxy template create", "Nova", false),
		Entry("embedded Nova cell NoVNCProxy template update", "Nova", true),
	)
	DescribeTable("validates NoVNCProxy service endpointURL on create",
		func(serviceOverride map[string]any, expectedErr string) {
			spec := GetDefaultNovaNoVNCProxySpec(cell1)
			spec["override"] = map[string]any{"service": serviceOverride}
			obj := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "nova.openstack.org/v1beta1",
				"kind":       "NovaNoVNCProxy",
				"metadata": map[string]any{
					"name":      cell1.NoVNCProxyName.Name + "-url",
					"namespace": novaNames.Namespace,
				},
				"spec": spec,
			}}
			_, err := controllerutil.CreateOrPatch(ctx, k8sClient, obj, func() error { return nil })
			if expectedErr == "" {
				Expect(err).NotTo(HaveOccurred())
				DeferCleanup(th.DeleteInstance, obj)
			} else {
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(ContainSubstring(expectedErr))
			}
		},
		Entry("accepts an FQDN endpointURL",
			map[string]any{"endpointURL": "http://nova-novncproxy-cell1.example.org"}, ""),
		Entry("rejects an IP-literal endpointURL",
			map[string]any{"endpointURL": "http://1.2.3.4"},
			`spec.override.service.endpointURL: Invalid value: "http://1.2.3.4": host must not be an IP literal`),
		Entry("rejects an endpointURL port that disagrees with the service port",
			map[string]any{
				"endpointURL": "http://nova-novncproxy-cell1.example.org:1234",
				"spec":        map[string]any{"ports": []any{map[string]any{"name": "public", "port": int64(6080)}}},
			},
			"spec.override.service.spec.ports[0].port: Invalid value: 6080: must match the port in endpointURL"),
	)
	DescribeTable("rejects wrong topology for",
		func(serviceNameFunc func() (map[string]any, string, string)) {
			expectedErrorMessage := "spec.topologyRef.namespace: Invalid value: \"namespace\": Customizing namespace field is not supported"

			spec, kind, name := serviceNameFunc()
			spec["topologyRef"] = map[string]any{"name": "foo", "namespace": "bar"}
			raw := map[string]any{
				"apiVersion": "nova.openstack.org/v1beta1",
				"kind":       kind,
				"metadata": map[string]any{
					"name":      name,
					"namespace": novaNames.Namespace,
				},
				"spec": spec,
			}
			unstructuredObj := &unstructured.Unstructured{Object: raw}
			_, err := controllerutil.CreateOrPatch(
				ctx, k8sClient, unstructuredObj, func() error { return nil })
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(expectedErrorMessage))
		},
		topLevelEntry,
		apiEntry,
		schedulerEntry,
		metadataEntry,
		cellEntry,
		cell0MetadataEntry,
		cell0ConductorEntry,
		cell0NoVNCProxyEntry,
		cell0ComputeEntry,
	)
})
