package testprotocol

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
)

const (
	FaultProfileVersion  = 1
	MaxFaultProfileBytes = 16 * 1024

	FaultNetworkDelay           = "network-delay"
	FaultNetworkLoss            = "network-loss"
	FaultNetworkPartition       = "network-partition"
	FaultNodeCrashRestart       = "node-crash-restart"
	FaultFilesystemCrashRestart = "filesystem-crash-restart"
	FaultNodeStop               = "node-stop"
	FaultNodeCrash              = "node-crash"
	FaultNodeRestart            = "node-restart"
	FaultFilesystemCrash        = "filesystem-crash"
	FaultFilesystemReadOnly     = "filesystem-read-only"
	FaultFilesystemSync         = "filesystem-sync"
	FaultHook                   = "hook"
)

// FaultClass enables one kind of seeded environment fault.
type FaultClass struct {
	Class             string   `json:"class"`
	Rate              float64  `json:"rate,omitempty"`
	MinDurationNS     int64    `json:"min_duration_ns,omitempty"`
	MaxDurationNS     int64    `json:"max_duration_ns,omitempty"`
	MinLatencyNS      int64    `json:"min_latency_ns,omitempty"`
	MaxLatencyNS      int64    `json:"max_latency_ns,omitempty"`
	Lambda            float64  `json:"lambda,omitempty"`
	FailProbability   float64  `json:"fail_probability,omitempty"`
	RepairProbability float64  `json:"repair_probability,omitempty"`
	Targets           []string `json:"targets,omitempty"`
}

// FaultProfile is the versioned set of enabled fault classes.
type FaultProfile struct {
	Version      int          `json:"version"`
	AllowOverlap bool         `json:"allow_overlap,omitempty"`
	Classes      []FaultClass `json:"classes,omitempty"`
}

func IsPairedCrash(name string) bool {
	return name == FaultNodeCrashRestart || name == FaultFilesystemCrashRestart
}

func validFaultClass(name string) bool {
	switch name {
	case FaultNetworkDelay, FaultNetworkLoss, FaultNetworkPartition,
		FaultNodeCrashRestart, FaultFilesystemCrashRestart, FaultNodeStop, FaultNodeCrash, FaultNodeRestart,
		FaultFilesystemCrash, FaultFilesystemReadOnly, FaultFilesystemSync, FaultHook:
		return true
	}
	return false
}

func (f FaultProfile) Validate() error {
	if f.Version != FaultProfileVersion {
		return fmt.Errorf("unsupported fault profile version %d", f.Version)
	}
	seen := make(map[string]bool, len(f.Classes))
	for i, class := range f.Classes {
		if !validFaultClass(class.Class) {
			return fmt.Errorf("fault profile class %q is unknown", class.Class)
		}
		if seen[class.Class] {
			return fmt.Errorf("fault profile repeats class %q", class.Class)
		}
		seen[class.Class] = true
		if class.Rate < 0 || class.Rate > 1 {
			return fmt.Errorf("%s rate %v is outside 0..1", class.Class, class.Rate)
		}
		if class.MinDurationNS < 0 || class.MaxDurationNS < class.MinDurationNS {
			return fmt.Errorf("%s duration bounds are invalid", class.Class)
		}
		if IsPairedCrash(class.Class) && class.MaxDurationNS > 0 && class.MinDurationNS == 0 {
			return fmt.Errorf("%s requires positive downtime bounds", class.Class)
		}
		if class.MinLatencyNS < 0 || class.MaxLatencyNS < class.MinLatencyNS {
			return fmt.Errorf("%s latency bounds are invalid", class.Class)
		}
		if class.Lambda < 0 {
			return fmt.Errorf("%s lambda %v is negative", class.Class, class.Lambda)
		}
		for _, probability := range []float64{class.FailProbability, class.RepairProbability} {
			if probability < 0 || probability > 1 {
				return fmt.Errorf("%s probability %v is outside 0..1", class.Class, probability)
			}
		}
		for _, target := range class.Targets {
			if target == "" || strings.ContainsAny(target, "\r\n\x00") {
				return fmt.Errorf("%s has an invalid target", class.Class)
			}
			if strings.HasPrefix(class.Class, "network-") {
				from, to, ok := strings.Cut(target, "->")
				if !ok {
					return fmt.Errorf("%s target %q must be from->to IPv4 addresses", class.Class, target)
				}
				addrFrom, fromErr := netip.ParseAddr(from)
				addrTo, toErr := netip.ParseAddr(to)
				if fromErr != nil || toErr != nil || !addrFrom.Is4() || !addrTo.Is4() {
					return fmt.Errorf("%s target %q must be from->to IPv4 addresses", class.Class, target)
				}
			}
		}
		if strings.HasPrefix(class.Class, "network-") && len(class.Targets) == 0 {
			return fmt.Errorf("%s requires a target link", class.Class)
		}
		if (strings.HasPrefix(class.Class, "node-") || strings.HasPrefix(class.Class, "filesystem-")) && len(class.Targets) == 0 {
			return fmt.Errorf("%s requires a machine target", class.Class)
		}
		_ = i
	}
	return nil
}

// ValidateFeatures rejects classes the worker's enabled GoSim features cannot provide.
func (f FaultProfile) ValidateFeatures(features []string) error {
	if err := f.Validate(); err != nil {
		return err
	}
	has := make(map[string]bool, len(features))
	for _, feature := range features {
		has[feature] = true
	}
	for _, class := range f.Classes {
		switch {
		case strings.HasPrefix(class.Class, "network-") && !has["net"]:
			return fmt.Errorf("fault class %q requires the GoSim net feature", class.Class)
		case strings.HasPrefix(class.Class, "filesystem-") && !has["fs"]:
			return fmt.Errorf("fault class %q requires the GoSim fs feature", class.Class)
		}
	}
	if !has["rt"] && len(f.Classes) > 0 {
		return fmt.Errorf("environment faults require the GoSim rt feature")
	}
	return nil
}

func (f FaultProfile) Digest() string {
	data, _ := json.Marshal(f)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func DecodeFaultProfile(data []byte) (FaultProfile, error) {
	var profile FaultProfile
	if len(data) > MaxFaultProfileBytes {
		return profile, fmt.Errorf("fault profile exceeds %d bytes", MaxFaultProfileBytes)
	}
	if err := decodeStrict(data, &profile); err != nil {
		return profile, fmt.Errorf("fault profile: %w", err)
	}
	return profile, profile.Validate()
}

func EncodeFaultProfile(profile FaultProfile) ([]byte, error) {
	if err := profile.Validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(profile)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxFaultProfileBytes {
		return nil, fmt.Errorf("fault profile exceeds %d bytes", MaxFaultProfileBytes)
	}
	return data, nil
}
