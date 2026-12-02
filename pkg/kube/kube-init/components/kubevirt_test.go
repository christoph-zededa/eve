// Copyright (c) 2026 Zededa, Inc.
// SPDX-License-Identifier: Apache-2.0

package components

import (
	"encoding/json"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/util/strategicpatch"
)

const testLauncherRef = "docker.io/lfedge/eve-kubevirt-virt-launcher:v1.7.3-0123456789ab"

var testOperatorImageEnv = corev1.EnvVar{
	Name:  "VIRT_OPERATOR_IMAGE",
	Value: "quay.io/kubevirt/virt-operator:v1.7.3",
}

func operatorDeployment(containers ...corev1.Container) *appsv1.Deployment {
	d := &appsv1.Deployment{}
	d.Spec.Template.Spec.Containers = containers
	return d
}

func operatorContainer(env ...corev1.EnvVar) corev1.Container {
	return corev1.Container{
		Name:  "virt-operator",
		Image: "quay.io/kubevirt/virt-operator:v1.7.3",
		Env:   env,
	}
}

func TestLauncherImageUpToDate(t *testing.T) {
	for _, tc := range []struct {
		name string
		d    *appsv1.Deployment
		want bool
	}{
		{"same image", operatorDeployment(operatorContainer(testOperatorImageEnv,
			corev1.EnvVar{Name: "VIRT_LAUNCHER_IMAGE", Value: testLauncherRef})), true},
		{"other image", operatorDeployment(operatorContainer(
			corev1.EnvVar{Name: "VIRT_LAUNCHER_IMAGE",
				Value: "docker.io/lfedge/eve-kubevirt-virt-launcher:v1.7.3-ffffffffffff"})), false},
		{"no launcher env", operatorDeployment(operatorContainer(testOperatorImageEnv)), false},
		{"env on another container", operatorDeployment(corev1.Container{Name: "sidecar",
			Env: []corev1.EnvVar{{Name: "VIRT_LAUNCHER_IMAGE", Value: testLauncherRef}}}), false},
		{"no containers", operatorDeployment(), false},
	} {
		if got := launcherImageUpToDate(tc.d, testLauncherRef); got != tc.want {
			t.Errorf("%s: launcherImageUpToDate = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestBuildLauncherImagePatch(t *testing.T) {
	got := buildLauncherImagePatch(testLauncherRef)

	var top map[string]any
	if err := json.Unmarshal(got, &top); err != nil {
		t.Fatalf("patch is not valid JSON: %v (%s)", err, got)
	}
	if len(top) != 1 || top["spec"] == nil {
		t.Errorf("patch touches %v at the top level, want only \"spec\": %s", top, got)
	}

	var doc appsv1.Deployment
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("patch does not decode as a Deployment: %v (%s)", err, got)
	}
	cs := doc.Spec.Template.Spec.Containers
	if len(cs) != 1 || cs[0].Name != "virt-operator" || cs[0].Image != "" {
		t.Fatalf("patch containers = %+v, want only virt-operator by name: %s", cs, got)
	}
	want := corev1.EnvVar{Name: "VIRT_LAUNCHER_IMAGE", Value: testLauncherRef}
	if len(cs[0].Env) != 1 || cs[0].Env[0] != want {
		t.Errorf("patch env = %+v, want only %+v", cs[0].Env, want)
	}
}

// TestLauncherImagePatchMerge applies the patch the way the API
// server does: the launcher variable changes, everything else on the
// container stays.
func TestLauncherImagePatchMerge(t *testing.T) {
	orig := operatorDeployment(operatorContainer(testOperatorImageEnv,
		corev1.EnvVar{Name: "VIRT_LAUNCHER_IMAGE", Value: "quay.io/kubevirt/virt-launcher:v1.7.3"}))
	origJSON, err := json.Marshal(orig)
	if err != nil {
		t.Fatal(err)
	}
	merged, err := strategicpatch.StrategicMergePatch(origJSON,
		buildLauncherImagePatch(testLauncherRef), appsv1.Deployment{})
	if err != nil {
		t.Fatalf("StrategicMergePatch: %v", err)
	}
	var out appsv1.Deployment
	if err := json.Unmarshal(merged, &out); err != nil {
		t.Fatal(err)
	}

	cs := out.Spec.Template.Spec.Containers
	if len(cs) != 1 || cs[0].Image != "quay.io/kubevirt/virt-operator:v1.7.3" {
		t.Fatalf("containers after patch = %+v, want the operator container unchanged", cs)
	}
	env := map[string]string{}
	for _, e := range cs[0].Env {
		env[e.Name] = e.Value
	}
	if len(env) != 2 || env["VIRT_OPERATOR_IMAGE"] != testOperatorImageEnv.Value ||
		env["VIRT_LAUNCHER_IMAGE"] != testLauncherRef {
		t.Errorf("env after patch = %v, want VIRT_OPERATOR_IMAGE kept and VIRT_LAUNCHER_IMAGE=%s",
			env, testLauncherRef)
	}
	if !launcherImageUpToDate(&out, testLauncherRef) {
		t.Errorf("patched Deployment is not up to date")
	}
}
