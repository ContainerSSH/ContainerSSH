package config_test

import (
	"encoding/json"
	"strings"
	"testing"

	"go.containerssh.io/containerssh/config"
	"gopkg.in/yaml.v3"
	v1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func kubernetesPodConfigFixture(mode config.KubernetesExecutionMode, containers ...string) config.KubernetesPodConfig {
	cfg := config.KubernetesPodConfig{
		Metadata:     metav1.ObjectMeta{Namespace: "default"},
		Mode:         mode,
		IdleCommand:  []string{"/bin/sleep", "infinity"},
		ShellCommand: []string{"/bin/sh"},
		AgentPath:    "/usr/bin/containerssh-agent",
	}
	for _, name := range containers {
		cfg.Spec.Containers = append(cfg.Spec.Containers, v1.Container{Name: name, Image: "busybox"})
	}
	return cfg
}

func TestKubernetesPodConfigConsoleContainer(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cfg     func() config.KubernetesPodConfig
		invalid string
	}{
		{
			name: "name in the pod spec",
			cfg: func() config.KubernetesPodConfig {
				c := kubernetesPodConfigFixture(config.KubernetesExecutionModeConnection, "sidecar", "shell")
				c.ConsoleContainerName = "shell"
				return c
			},
		},
		{
			name: "name not in the pod spec",
			cfg: func() config.KubernetesPodConfig {
				c := kubernetesPodConfigFixture(config.KubernetesExecutionModeSession, "sidecar")
				c.ConsoleContainerName = "shell"
				return c
			},
			invalid: "consoleContainerName",
		},
		{
			name: "name not in the pod spec, persistent mode looks it up in the existing pod",
			cfg: func() config.KubernetesPodConfig {
				c := kubernetesPodConfigFixture(config.KubernetesExecutionModePersistent, "sidecar")
				c.ConsoleContainerName = "shell"
				return c
			},
		},
		{
			name: "name not in the pod spec, persistent mode creates missing pods from it",
			cfg: func() config.KubernetesPodConfig {
				c := kubernetesPodConfigFixture(config.KubernetesExecutionModePersistent, "sidecar")
				c.CreateMissingPods = true
				c.ConsoleContainerName = "shell"
				return c
			},
			invalid: "consoleContainerName",
		},
		{
			name: "name takes precedence over an invalid number",
			cfg: func() config.KubernetesPodConfig {
				c := kubernetesPodConfigFixture(config.KubernetesExecutionModeConnection, "shell")
				c.ConsoleContainerName = "shell"
				c.ConsoleContainerNumber = 5
				return c
			},
		},
		{
			name: "negative number",
			cfg: func() config.KubernetesPodConfig {
				c := kubernetesPodConfigFixture(config.KubernetesExecutionModeConnection, "shell")
				c.ConsoleContainerNumber = -1
				return c
			},
			invalid: "consoleContainerNumber",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg().Validate()
			if tc.invalid == "" && err != nil {
				t.Fatalf("expected a valid configuration, got: %v", err)
			}
			if tc.invalid != "" && (err == nil || !strings.Contains(err.Error(), tc.invalid)) {
				t.Fatalf("expected an error about %s, got: %v", tc.invalid, err)
			}
		})
	}
}

// TestKubernetesPodConfigConsoleContainerNameDecoding checks that consoleContainerName is read from both YAML, which
// KubernetesPodConfig decodes with the Kubernetes YAML library, and JSON, which the configuration webhook sends.
func TestKubernetesPodConfigConsoleContainerNameDecoding(t *testing.T) {
	var fromYAML config.KubernetesPodConfig
	if err := yaml.Unmarshal([]byte("mode: persistent\nconsoleContainerName: shell\n"), &fromYAML); err != nil {
		t.Fatal(err)
	}
	var fromJSON config.KubernetesPodConfig
	if err := json.Unmarshal([]byte(`{"mode":"persistent","consoleContainerName":"shell"}`), &fromJSON); err != nil {
		t.Fatal(err)
	}
	for format, cfg := range map[string]config.KubernetesPodConfig{"YAML": fromYAML, "JSON": fromJSON} {
		if cfg.ConsoleContainerName != "shell" {
			t.Errorf("%s: expected consoleContainerName shell, got %q", format, cfg.ConsoleContainerName)
		}
	}
}
