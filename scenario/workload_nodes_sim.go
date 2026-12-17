//go:build sim

package scenario

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
	"github.com/jalsol/everett/scenario/crashpoint"
	"github.com/neria-cloud/gosim"
	simfs "github.com/neria-cloud/gosim/fs"
	simnet "github.com/neria-cloud/gosim/net"
)

type simNode struct {
	machine    gosim.Machine
	address    string
	name       string
	generation int
	run        *workloadRun
	exited     chan nodeReturn
	down       bool
}

type simWorkloadNodes struct {
	mu    sync.Mutex
	nodes map[string]*simNode
	order []*simNode
}

type workloadNodes = simWorkloadNodes

func startWorkloadNodes(ctx context.Context, nodes []Node, features []string, owner *workloadRun) (*workloadNodes, error) {
	enabled := make(map[string]bool, len(features))
	for _, feature := range features {
		enabled[feature] = true
	}
	manager := &workloadNodes{nodes: make(map[string]*simNode, len(nodes))}
	for _, node := range nodes {
		n := &simNode{name: node.Name, generation: 1, run: owner, exited: make(chan nodeReturn, 1)}
		run := node.Run
		machine, err := gosim.NewMachine(gosim.MachineConfig{
			Label: node.Name,
			Main: func() {
				// Crash discards goroutines even inside context operations. Keep the
				// machine cancellation tree separate from the surviving test.
				nodeCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
				if owner.auto != nil && node.Recover != nil {
					crashpoint.Install(func(site, op string) { owner.auto.observe(node.Name, site, op) })
				}
				err := run(nodeCtx)
				cancel()
				n.exited <- nodeReturn{err: err, at: owner.elapsed()}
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
		n.machine, n.address = machine, address
		manager.nodes[node.Name] = n
		manager.order = append(manager.order, n)
		n.record("start", "", owner.elapsed())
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
	for _, node := range n.order {
		_ = node.machine.Destroy()
	}
}

type nodeReturn struct {
	err error
	at  time.Duration
}

func (n *simNode) record(action, reason string, at time.Duration) {
	fields := map[string]string{"node": n.name, "generation": strconv.Itoa(n.generation)}
	if reason != "" {
		fields["reason"] = reason
	}
	n.run.mu.Lock()
	defer n.run.mu.Unlock()
	n.run.events = append(n.run.events, LifecycleEvent{Name: "node-" + action, Fields: fields, At: at, Virtual: true})
}

func (n *simNode) terminate(class string) error {
	n.observeExit()
	action, stop := "crash", n.machine.Crash
	if class == testprotocol.FaultNodeStop {
		action, stop = "stop", n.machine.Stop
	}
	if err := stop(); err != nil {
		return err
	}
	n.down = true
	n.record(action, class, n.run.elapsed())
	return nil
}

func (n *simNode) restart() error {
	n.observeExit()
	if err := n.machine.Restart(); err != nil {
		n.record("restart-failed", err.Error(), n.run.elapsed())
		return fmt.Errorf("restart %s: %w", n.name, err)
	}
	n.generation++
	n.down = false
	n.record("restart", "", n.run.elapsed())
	return nil
}

func (n *simNode) observeExit() {
	if n.down {
		return
	}
	at := n.run.elapsed()
	reason := "unexpected return"
	select {
	case result := <-n.exited:
		at = result.at
		if result.err != nil {
			reason = result.err.Error()
		}
	default:
		state, err := n.machine.State()
		if err != nil {
			n.run.setInvalid("observe %s: %v", n.name, err)
			return
		}
		if state != gosim.Stopped && state != gosim.Crashed {
			return
		}
		reason = "unexpected stop"
		if state == gosim.Crashed {
			reason = "unexpected crash"
		}
	}
	n.down = true
	n.record("exit", reason, at)
	n.run.setInvalid("node %s generation %d exited at %s: %s", n.name, n.generation, at, reason)
}

func (n *workloadNodes) observeExits() {
	for _, node := range n.order {
		node.observeExit()
	}
}

func (n *workloadNodes) crashAtMutation(name string) error {
	node := n.nodes[name]
	if node == nil || node.down {
		return fmt.Errorf("automatic crash target %q unavailable", name)
	}
	return node.terminate("automatic")
}
