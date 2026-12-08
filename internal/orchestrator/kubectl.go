package orchestrator

import (
	"fmt"
	"os/exec"
	"strings"
)

func kubectl(stdin string, args ...string) (string, error) {
	args = append([]string{"--context", "kind-replan", "-n", "worker-lab"}, args...)
	cmd := exec.Command("kubectl", args...)
	cmd.Stdin = strings.NewReader(stdin)

	output, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(output))
	if err != nil {
		return "", fmt.Errorf("kubectl: %w: %s", err, text)
	}

	return text, nil
}
