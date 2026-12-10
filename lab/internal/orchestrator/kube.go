package orchestrator

import (
	"errors"
	"fmt"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

const (
	kubeContext  = "kind-replan"
	namespace    = "worker-lab"
	selector     = "app=test-worker"
	fieldManager = "worker-lab-orchestrator"
)

func NewClient() (kubernetes.Interface, error) {
	config, err := rest.InClusterConfig()
	if errors.Is(err, rest.ErrNotInCluster) {
		config, err = clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
			clientcmd.NewDefaultClientConfigLoadingRules(),
			&clientcmd.ConfigOverrides{CurrentContext: kubeContext},
		).ClientConfig()
	}
	if err != nil {
		return nil, fmt.Errorf("kubernetes config: %w", err)
	}

	config.QPS = 50
	config.Burst = 100

	return kubernetes.NewForConfig(config)
}
