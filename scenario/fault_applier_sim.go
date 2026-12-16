//go:build sim

package scenario

import (
	"fmt"
	"net/netip"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
	"github.com/neria-cloud/gosim"
	simfs "github.com/neria-cloud/gosim/fs"
	simnet "github.com/neria-cloud/gosim/net"
)

type simFaultApplier struct {
	nodes    *workloadNodes
	features map[string]bool
}

func newFaultApplier(nodes *workloadNodes, features []string) faultApplier {
	enabled := make(map[string]bool, len(features))
	for _, feature := range features {
		enabled[feature] = true
	}
	return &simFaultApplier{nodes: nodes, features: enabled}
}

func (a *simFaultApplier) apply(class testprotocol.FaultClass, target string) (func() error, string, error) {
	switch class.Class {
	case testprotocol.FaultNetworkDelay:
		if !a.features["net"] {
			return nil, "", fmt.Errorf("network fault requires the net feature")
		}
		link, err := parseFaultLink(target)
		if err != nil {
			return nil, "", err
		}
		policy := simnet.LinkPolicy{Latency: &simnet.LatencyConfig{
			Min: time.Duration(class.MinLatencyNS), Max: time.Duration(class.MaxLatencyNS), Lambda: class.Lambda,
		}}
		if err := simnet.SetLinkPolicy(link, policy); err != nil {
			return nil, "", err
		}
		return func() error { return simnet.ResetLinkPolicy(link) }, "link latency", nil
	case testprotocol.FaultNetworkLoss:
		if !a.features["net"] {
			return nil, "", fmt.Errorf("network fault requires the net feature")
		}
		link, err := parseFaultLink(target)
		if err != nil {
			return nil, "", err
		}
		policy := simnet.LinkPolicy{Loss: &simnet.LossConfig{
			FailProbability: class.FailProbability, RepairProbability: class.RepairProbability,
		}}
		if err := simnet.SetLinkPolicy(link, policy); err != nil {
			return nil, "", err
		}
		return func() error { return simnet.ResetLinkPolicy(link) }, "link loss", nil
	case testprotocol.FaultNetworkPartition:
		if !a.features["net"] {
			return nil, "", fmt.Errorf("network fault requires the net feature")
		}
		link, err := parseFaultLink(target)
		if err != nil {
			return nil, "", err
		}
		if err := simnet.Partition(link); err != nil {
			return nil, "", err
		}
		return func() error { return simnet.Repair(link) }, "partition", nil
	case testprotocol.FaultNodeStop, testprotocol.FaultNodeCrash, testprotocol.FaultNodeRestart:
		machine, ok := a.nodes.machine(target)
		if !ok {
			return nil, "", fmt.Errorf("unknown machine target %q", target)
		}
		var err error
		detail := class.Class
		switch class.Class {
		case testprotocol.FaultNodeStop:
			err = machine.Stop()
		case testprotocol.FaultNodeCrash:
			err = machine.Crash()
		case testprotocol.FaultNodeRestart:
			err = machine.Restart()
		}
		return nil, detail, err
	case testprotocol.FaultFilesystemCrash:
		if !a.features["fs"] {
			return nil, "", fmt.Errorf("filesystem fault requires the fs feature")
		}
		machine, ok := a.nodes.machine(target)
		if !ok {
			return nil, "", fmt.Errorf("unknown machine target %q", target)
		}
		if err := simfs.SetCrashMode(machine, simfs.SamplePending); err != nil {
			return nil, "", err
		}
		if err := machine.Crash(); err != nil {
			return nil, "", err
		}
		return nil, "filesystem crash", nil
	case testprotocol.FaultFilesystemReadOnly:
		if !a.features["fs"] {
			return nil, "", fmt.Errorf("filesystem fault requires the fs feature")
		}
		machine, ok := a.nodes.machine(target)
		if !ok {
			return nil, "", fmt.Errorf("unknown machine target %q", target)
		}
		if err := simfs.SetReadOnly(machine, true); err != nil {
			return nil, "", err
		}
		return func() error { return simfs.SetReadOnly(machine, false) }, "read-only filesystem", nil
	case testprotocol.FaultFilesystemSync:
		if !a.features["fs"] {
			return nil, "", fmt.Errorf("filesystem fault requires the fs feature")
		}
		machine, ok := a.nodes.machine(target)
		if !ok {
			return nil, "", fmt.Errorf("unknown machine target %q", target)
		}
		fault := simfs.SyncFault{Probability: class.FailProbability, BeforeProbability: class.RepairProbability}
		if err := simfs.SetSyncFault(machine, fault); err != nil {
			return nil, "", err
		}
		return func() error { return simfs.SetSyncFault(machine, simfs.SyncFault{}) }, "sync fault", nil
	case testprotocol.FaultHook:
		return nil, "hook", nil
	default:
		return nil, "", fmt.Errorf("unsupported fault class %q", class.Class)
	}
}

func parseFaultLink(target string) (simnet.Link, error) {
	from, to, ok := splitTarget(target)
	if !ok {
		return simnet.Link{}, fmt.Errorf("invalid link target %q", target)
	}
	fromAddr, fromErr := netip.ParseAddr(from)
	toAddr, toErr := netip.ParseAddr(to)
	if fromErr != nil || toErr != nil || !fromAddr.Is4() || !toAddr.Is4() {
		return simnet.Link{}, fmt.Errorf("invalid link target %q", target)
	}
	return simnet.Link{From: fromAddr, To: toAddr}, nil
}

func splitTarget(target string) (string, string, bool) {
	for i := 0; i+1 < len(target); i++ {
		if target[i] == '-' && target[i+1] == '>' {
			return target[:i], target[i+2:], true
		}
	}
	return "", "", false
}

var _ = gosim.Machine{}
