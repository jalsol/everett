//go:build sim

package scenario

import (
	"context"
	"fmt"
	"net/netip"
	"sync"

	"github.com/neria-cloud/gosim"
	simfs "github.com/neria-cloud/gosim/fs"
	simnet "github.com/neria-cloud/gosim/net"
)

type simNode struct {
	machine gosim.Machine
	address string
}

type simWorkloadNodes struct {
	mu    sync.Mutex
	nodes map[string]*simNode
}

type workloadNodes = simWorkloadNodes

func startWorkloadNodes(ctx context.Context, nodes []Node, features []string) (*workloadNodes, error) {
	enabled := make(map[string]bool, len(features))
	for _, feature := range features {
		enabled[feature] = true
	}
	manager := &workloadNodes{nodes: make(map[string]*simNode, len(nodes))}
	for _, node := range nodes {
		nodeCtx, cancel := context.WithCancel(ctx)
		run := node.Run
		machine, err := gosim.NewMachine(gosim.MachineConfig{
			Label: node.Name,
			Main: func() {
				_ = run(nodeCtx)
				cancel()
			},
		})
		if err != nil {
			return nil, fmt.Errorf("create workload machine %q: %w", node.Name, err)
		}
		if enabled["net"] {
			config := simnet.MachineConfig{}
			if node.Address != "" {
				address, err := netip.ParseAddr(node.Address)
				if err != nil || !address.Is4() {
					return nil, fmt.Errorf("node %q address %q must be IPv4", node.Name, node.Address)
				}
				config.Addr = address
			}
			if err := simnet.ConfigureMachine(machine, config); err != nil {
				return nil, fmt.Errorf("configure network for %q: %w", node.Name, err)
			}
		}
		if enabled["fs"] {
			if err := simfs.ConfigureMachine(machine, simfs.DefaultConfig()); err != nil {
				return nil, fmt.Errorf("configure filesystem for %q: %w", node.Name, err)
			}
		}
		address := node.Address
		if enabled["net"] && address == "" {
			if resolved, err := simnet.Address(machine); err == nil {
				address = resolved.String()
			}
		}
		if err := machine.Start(); err != nil {
			return nil, fmt.Errorf("start workload machine %q: %w", node.Name, err)
		}
		manager.nodes[node.Name] = &simNode{machine: machine, address: address}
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

func (n *workloadNodes) machine(name string) (gosim.Machine, bool) {
	if n == nil {
		return gosim.Machine{}, false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	node := n.nodes[name]
	if node == nil {
		return gosim.Machine{}, false
	}
	return node.machine, true
}

func (n *workloadNodes) Close() {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, node := range n.nodes {
		_ = node.machine.Destroy()
	}
}
