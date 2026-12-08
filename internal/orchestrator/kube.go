package orchestrator

import (
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

const (
	kubeContext  = "kind-replan"
	namespace    = "worker-lab"
	selector     = "app=test-worker"
	fieldManager = "worker-lab-orchestrator"
)

func NewClient() (kubernetes.Interface, error) {
	config, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(),
		&clientcmd.ConfigOverrides{CurrentContext: kubeContext},
	).ClientConfig()
	if err != nil {
		return nil, err
	}

	config.QPS = 50
	config.Burst = 100

	return kubernetes.NewForConfig(config)
}
