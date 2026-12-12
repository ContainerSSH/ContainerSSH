package config_test

import (
	"strings"
	"testing"

	"go.containerssh.io/containerssh/config"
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
