package kubernetes_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"go.containerssh.io/containerssh/config"
	"go.containerssh.io/containerssh/internal/sshserver"
	"go.containerssh.io/containerssh/internal/test"
	"go.containerssh.io/containerssh/log"
	"go.containerssh.io/containerssh/metadata"
	core "k8s.io/api/core/v1"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	restclient "k8s.io/client-go/rest"
)

// The image of the test pods: each container writes its own name to /tmp/name, so a command run over SSH shows
// which container it ran in.
const consoleTestImage = "busybox:1.37"

// The image of a console container that runs the ContainerSSH Guest Agent.
const consoleGuestImage = "containerssh/containerssh-guest-image"

func consoleTestContainer(name string) core.Container {
	return core.Container{
		Name:    name,
		Image:   consoleTestImage,
		Command: []string{"/bin/sh", "-c", fmt.Sprintf("echo %s > /tmp/name && exec sleep 3600", name)},
	}
}

// TestPersistentConsoleContainerName runs a command over SSH in persistent mode against an existing pod whose first
// container is a sidecar, as a mutating admission webhook may leave it, with the console container chosen by name.
func TestPersistentConsoleContainerName(t *testing.T) {
	podName := createConsoleTestPod(t, consoleTestContainer("sidecar"), consoleTestContainer("shell"))

	cfg := consolePersistentConfig(t, podName)
	cfg.Pod.ConsoleContainerName = "shell"
	out, err := runOverSSH(t, cfg, "cat /tmp/name")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "shell" {
		t.Fatalf("expected the command to run in container shell, it ran in %q", strings.TrimSpace(out))
	}
}

// TestPersistentConsoleContainerNameMissing uses a consoleContainerName that the existing pod does not have.
func TestPersistentConsoleContainerNameMissing(t *testing.T) {
	podName := createConsoleTestPod(t, consoleTestContainer("sidecar"))

	cfg := consolePersistentConfig(t, podName)
	cfg.Pod.ConsoleContainerName = "shell"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("the configuration should pass validation: %v", err)
	}
	if _, err := runOverSSH(t, cfg, "cat /tmp/name"); err == nil {
		t.Fatalf("expected an error, the pod has no container named shell")
	}
}

// TestPersistentConsoleContainerNumberOutOfRange uses a consoleContainerNumber that the configured pod template has,
// but the existing pod does not.
func TestPersistentConsoleContainerNumberOutOfRange(t *testing.T) {
	podName := createConsoleTestPod(t, consoleTestContainer("shell"))

	cfg := consolePersistentConfig(t, podName)
	cfg.Pod.Spec.Containers = []core.Container{consoleTestContainer("shell"), consoleTestContainer("sidecar")}
	cfg.Pod.ConsoleContainerNumber = 1
	if err := cfg.Validate(); err != nil {
		t.Fatalf("the configuration should pass validation: %v", err)
	}
	_, err := runOverSSH(t, cfg, "cat /tmp/name")
	if err == nil {
		t.Fatalf("expected an error, the pod has no container number 1")
	}
	t.Logf("got the expected error: %v", err)
}

// TestSessionConsoleContainerExitCode reports the exit code of a command in session mode, with a sidecar whose name
// sorts before the console container's: the kubelet sorts container statuses by name.
func TestSessionConsoleContainerExitCode(t *testing.T) {
	cfg := getKubernetesConfig(t)
	cfg.Pod.Mode = config.KubernetesExecutionModeSession
	cfg.Pod.Spec.Containers = []core.Container{
		{Name: "shell", Image: consoleGuestImage},
		consoleTestContainer("audit"),
	}
	cfg.Pod.ShellCommand = []string{"/bin/sh"}
	_, err := runOverSSH(t, cfg, "echo done; exit 3")
	if err == nil || err.Error() != "the command exited with 3" {
		t.Fatalf("expected exit code 3, got: %v", err)
	}
}

func consolePersistentConfig(t *testing.T, podName string) config.KubernetesConfig {
	cfg := getKubernetesConfig(t)
	cfg.Pod.Mode = config.KubernetesExecutionModePersistent
	cfg.Pod.Metadata.Name = podName
	cfg.Pod.Metadata.Namespace = "default"
	cfg.Pod.Spec.Containers = []core.Container{consoleTestContainer("shell")}
	cfg.Pod.DisableAgent = true
	cfg.Pod.ShellCommand = []string{"/bin/sh"}
	return cfg
}

// createConsoleTestPod creates a pod with the given containers in the default namespace, waits until it runs, and
// deletes it at the end of the test.
func createConsoleTestPod(t *testing.T, containers ...core.Container) string {
	t.Helper()
	cli := consoleTestClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	pod, err := cli.CoreV1().Pods("default").Create(ctx, &core.Pod{
		ObjectMeta: meta.ObjectMeta{GenerateName: "containerssh-console-"},
		Spec: core.PodSpec{
			Containers:                    containers,
			TerminationGracePeriodSeconds: new(int64),
		},
	}, meta.CreateOptions{})
	if err != nil {
		t.Fatalf("failed to create the test pod: %v", err)
	}
	t.Cleanup(func() {
		_ = cli.CoreV1().Pods("default").Delete(context.Background(), pod.Name, meta.DeleteOptions{})
	})
	for {
		p, err := cli.CoreV1().Pods("default").Get(ctx, pod.Name, meta.GetOptions{})
		if err != nil {
			t.Fatalf("failed to get the test pod: %v", err)
		}
		ready := len(p.Status.ContainerStatuses) == len(containers)
		for _, s := range p.Status.ContainerStatuses {
			ready = ready && s.Ready
		}
		if ready {
			return pod.Name
		}
		select {
		case <-ctx.Done():
			t.Fatalf("the test pod %s did not start", pod.Name)
		case <-time.After(time.Second):
		}
	}
}

func consoleTestClient(t *testing.T) *kubernetes.Clientset {
	t.Helper()
	kube := test.Kubernetes(t)
	cli, err := kubernetes.NewForConfig(&restclient.Config{
		Host: kube.Host,
		TLSClientConfig: restclient.TLSClientConfig{
			ServerName: kube.ServerName,
			CertData:   []byte(kube.UserCert),
			KeyData:    []byte(kube.UserKey),
			CAData:     []byte(kube.CACert),
		},
	})
	if err != nil {
		t.Fatalf("failed to create a Kubernetes client: %v", err)
	}
	return cli
}

type consoleTestHandler struct {
	sshserver.AbstractHandler

	backend sshserver.NetworkConnectionHandler
}

func (h *consoleTestHandler) OnNetworkConnection(meta metadata.ConnectionMetadata) (
	sshserver.NetworkConnectionHandler,
	metadata.ConnectionMetadata,
	error,
) {
	return h.backend, meta, nil
}

// runOverSSH runs a command over SSH through the Kubernetes backend with the given configuration, and returns its
// standard output, or an error if the session could not run it.
func runOverSSH(t *testing.T, cfg config.KubernetesConfig, command string) (string, error) {
	t.Helper()
	logger := log.NewTestLogger(t)
	backend, err := getKubernetes(t, cfg, logger)
	if err != nil {
		return "", err
	}
	user := sshserver.NewTestUser("test")
	user.RandomPassword()
	srv := sshserver.NewTestServer(t, sshserver.NewTestAuthenticationHandler(
		&consoleTestHandler{backend: backend},
		user,
	), logger, nil)
	srv.Start()
	defer srv.Stop(1 * time.Minute)

	client := sshserver.NewTestClient(srv.GetListen(), srv.GetHostKey(), user, logger)
	connection, err := client.Connect()
	if err != nil {
		return "", err
	}
	defer func() {
		_ = connection.Close()
	}()
	session, err := connection.Session()
	if err != nil {
		return "", err
	}
	if err := session.Exec(command); err != nil {
		return "", err
	}
	// The commands print one line.
	stdout := &bytes.Buffer{}
	done := make(chan error, 1)
	go func() {
		buf := make([]byte, 1)
		for {
			n, err := session.Read(buf)
			stdout.Write(buf[:n])
			if err != nil || bytes.HasSuffix(stdout.Bytes(), []byte("\n")) {
				done <- err
				return
			}
		}
	}()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, io.EOF) {
			return stdout.String(), err
		}
	case <-time.After(2 * time.Minute):
		return stdout.String(), fmt.Errorf("timeout waiting for the output of the command")
	}
	if err := session.Wait(); err != nil {
		return stdout.String(), err
	}
	if session.ExitCode() != 0 {
		return stdout.String(), fmt.Errorf("the command exited with %d", session.ExitCode())
	}
	return stdout.String(), nil
}
