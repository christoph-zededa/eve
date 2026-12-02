// Copyright (c) 2026 Zededa, Inc.
// SPDX-License-Identifier: Apache-2.0

package components

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/lf-edge/eve/pkg/kube/kube-init/kubeclient"
	"github.com/lf-edge/eve/pkg/kube/kube-init/kubectlx"
	"github.com/lf-edge/eve/pkg/kube/kube-init/state"
	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

const (
	// virtOperatorContainer is the container in the virt-operator
	// Deployment, and virtLauncherImageEnv the variable on it that
	// names the virt-launcher image KubeVirt deploys.
	virtOperatorContainer = "virt-operator"
	virtLauncherImageEnv  = "VIRT_LAUNCHER_IMAGE"
)

// standardFeatureGates is the EVE-expected set of KubeVirt feature
// gates. Migration adds any gate missing from this list to the
// running CR.
var standardFeatureGates = []string{
	"HostDisk",
	"Snapshot",
	"HostDevices",
	"GPU",
	"VideoConfig",
}

// MigrateKubeVirtFeatureGates patches the running KubeVirt CR's
// featureGates list with the full standard set when the VideoConfig
// sentinel is missing. Idempotent via state.KubevirtFeatureGatesMigrated.
//
// VideoConfig is chosen as the sentinel because it is the newest
// gate; an older EVE release whose CR has the rest of the set will
// still need this migration on upgrade.
func MigrateKubeVirtFeatureGates(ctx context.Context) error {
	migrated, err := state.IsMarked(state.KubevirtFeatureGatesMigrated)
	if err != nil {
		return fmt.Errorf("check feature-gate migration marker: %w", err)
	}
	if migrated {
		return nil
	}

	obj, err := kubeclient.Default().Dynamic.Resource(kubectlx.KubeVirtGVR).
		Namespace(kubectlx.KubeVirtNamespace).Get(ctx, "kubevirt", metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("query kubevirt feature gates: %w", err)
	}
	// spec.configuration.developerConfiguration.featureGates: []string
	spec, _ := obj.Object["spec"].(map[string]any)
	config, _ := spec["configuration"].(map[string]any)
	dev, _ := config["developerConfiguration"].(map[string]any)
	rawGates, _ := dev["featureGates"].([]any)
	for _, rg := range rawGates {
		if g, _ := rg.(string); g == "VideoConfig" {
			log.Printf("KubeVirt feature gates already up to date, skipping migration")
			if err := state.Mark(state.KubevirtFeatureGatesMigrated); err != nil {
				return fmt.Errorf("mark feature-gate migrated: %w", err)
			}
			return nil
		}
	}

	log.Printf("KubeVirt VideoConfig feature gate missing, patching CR")
	patch := buildFeatureGatesPatch(standardFeatureGates)
	if _, err := kubeclient.Default().Dynamic.Resource(kubectlx.KubeVirtGVR).
		Namespace(kubectlx.KubeVirtNamespace).Patch(ctx, "kubevirt",
		types.MergePatchType, []byte(patch), metav1.PatchOptions{}); err != nil {
		return fmt.Errorf("patch kubevirt feature gates: %w", err)
	}
	log.Printf("KubeVirt feature gates migrated")
	if err := state.Mark(state.KubevirtFeatureGatesMigrated); err != nil {
		return fmt.Errorf("mark feature-gate migrated: %w", err)
	}
	return nil
}

// buildFeatureGatesPatch produces the merge-patch JSON for the
// KubeVirt CR's developerConfiguration.featureGates field. A nil
// or empty gates list still emits an empty array (never null) so
// the merge patch clears the field instead of leaving it untouched.
func buildFeatureGatesPatch(gates []string) string {
	if gates == nil {
		gates = []string{}
	}
	patch, _ := json.Marshal(map[string]any{
		"spec": map[string]any{
			"configuration": map[string]any{
				"developerConfiguration": map[string]any{
					"featureGates": gates,
				},
			},
		},
	})
	return string(patch)
}

// EnsureVirtLauncherImage points virt-operator at the virt-launcher
// image ref when its Deployment names another one. The operator
// manifest names the image too, but a node keeps the manifest it was
// installed with until the next KubeVirt upgrade. virt-operator
// restarts with the new value and rolls KubeVirt over to it; running
// VMs keep their launcher until they restart.
func EnsureVirtLauncherImage(ctx context.Context, ref string) error {
	deployments := kubeclient.Default().Clientset.AppsV1().Deployments(kubectlx.KubeVirtNamespace)
	d, err := deployments.Get(ctx, kubevirtOperatorDeployment, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("get %s: %w", kubevirtOperatorDeployment, err)
	}
	if launcherImageUpToDate(d, ref) {
		return nil
	}
	log.Printf("pointing %s at virt-launcher image %s", kubevirtOperatorDeployment, ref)
	if _, err := deployments.Patch(ctx, kubevirtOperatorDeployment, types.StrategicMergePatchType,
		buildLauncherImagePatch(ref), metav1.PatchOptions{}); err != nil {
		return fmt.Errorf("patch %s: %w", kubevirtOperatorDeployment, err)
	}
	return nil
}

// launcherImageUpToDate reports whether d's virt-operator container
// already names ref.
func launcherImageUpToDate(d *appsv1.Deployment, ref string) bool {
	for _, c := range d.Spec.Template.Spec.Containers {
		if c.Name != virtOperatorContainer {
			continue
		}
		for _, e := range c.Env {
			if e.Name == virtLauncherImageEnv {
				return e.Value == ref
			}
		}
	}
	return false
}

// buildLauncherImagePatch builds the strategic merge patch that sets
// VIRT_LAUNCHER_IMAGE on virt-operator. Containers and env entries
// merge by name, so the rest of the Deployment stays as it is.
func buildLauncherImagePatch(ref string) []byte {
	patch, _ := json.Marshal(map[string]any{
		"spec": map[string]any{
			"template": map[string]any{
				"spec": map[string]any{
					"containers": []map[string]any{{
						"name": virtOperatorContainer,
						"env": []map[string]string{{
							"name":  virtLauncherImageEnv,
							"value": ref,
						}},
					}},
				},
			},
		},
	})
	return patch
}
