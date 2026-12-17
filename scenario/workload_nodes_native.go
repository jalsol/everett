//go:build !sim

package scenario

import (
	"context"
	"errors"
	"sync"
)

type workloadNode struct {
	address string
	cancel  context.CancelFunc
}

type workloadNodes struct {
	mu    sync.Mutex
	nodes map[string]*workloadNode
}

func startWorkloadNodes(ctx context.Context, nodes []Node, _ []string, _ *workloadRun) (*workloadNodes, error) {
	manager := &workloadNodes{nodes: make(map[string]*workloadNode, len(nodes))}
	for _, node := range nodes {
		nodeCtx, cancel := context.WithCancel(ctx)
		manager.nodes[node.Name] = &workloadNode{address: node.Address, cancel: cancel}
		run := node.Run
		go func() {
			_ = run(nodeCtx)
		}()
	}
	return manager, nil
}

func (n *workloadNodes) Address(name string) string {
	if n == nil {
		return ""
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if node := n.nodes[name]; node != nil {
		return node.address
	}
	return ""
}

func (n *workloadNodes) machine(string) (any, bool) { return nil, false }

func (n *workloadNodes) observeExits() {}

func (n *workloadNodes) Close() {
	if n == nil {
		return
	}
	for _, node := range n.nodes {
		node.cancel()
	}
}

func (*workloadNodes) crashAtMutation(string) error {
	return errors.New("automatic crash points require GoSim")
}
