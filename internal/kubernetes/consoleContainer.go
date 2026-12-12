package kubernetes

import (
	"go.containerssh.io/containerssh/config"
	"go.containerssh.io/containerssh/message"
	core "k8s.io/api/core/v1"
)

// consoleContainerIndex returns the index of the container to attach the SSH connection to among the given
// containers, number consoleContainerNumber. In persistent mode the containers are those of the existing pod, which
// may have fewer containers than the configured pod spec.
func consoleContainerIndex(podConfig config.KubernetesPodConfig, containers []core.Container) (int, error) {
	if podConfig.ConsoleContainerNumber < 0 || podConfig.ConsoleContainerNumber >= len(containers) {
		return -1, message.UserMessage(
			message.EKubernetesConsoleContainerNotFound,
			"Cannot find the container for your session.",
			"The pod has %d containers, there is no container number %d (consoleContainerNumber).",
			len(containers),
			podConfig.ConsoleContainerNumber,
		)
	}
	return podConfig.ConsoleContainerNumber, nil
}

// consoleContainerName returns the name of the container to attach the SSH connection to in the given pod.
func consoleContainerName(podConfig config.KubernetesPodConfig, pod *core.Pod) (string, error) {
	i, err := consoleContainerIndex(podConfig, pod.Spec.Containers)
	if err != nil {
		return "", err
	}
	return pod.Spec.Containers[i].Name, nil
}
