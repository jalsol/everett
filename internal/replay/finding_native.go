//go:build !sim

package replay

import (
	"context"
	"fmt"
	"reflect"
	"slices"
)

type ViolationSignature struct {
	Property string   `json:"property"`
	Trigger  string   `json:"trigger,omitempty"`
	Affected []string `json:"affected,omitempty"`
	Detail   string   `json:"detail,omitempty"`
}

type Finding struct {
	Signature  ViolationSignature `json:"signature"`
	Discovery  Artifact           `json:"discovery"`
	Replays    []Artifact         `json:"replays,omitempty"`
	Confirmed  bool               `json:"confirmed"`
	Diagnostic string             `json:"diagnostic,omitempty"`
}

func violations(a Artifact) []ViolationSignature {
	var result []ViolationSignature
	for _, verdict := range a.Expected.Verdicts {
		if !verdict.Exercised || verdict.Passed || (verdict.Property != nil && verdict.Property.Status != "violation") {
			continue
		}
		signature := ViolationSignature{Property: verdict.Name}
		if verdict.Property != nil {
			signature.Trigger = verdict.Property.Trigger
			signature.Affected = slices.Clone(verdict.Property.Affected)
			slices.Sort(signature.Affected)
			if len(signature.Affected) == 0 {
				signature.Detail = verdict.Property.Detail
			}
		}
		result = append(result, signature)
	}
	return result
}

func hasViolation(a Artifact, want ViolationSignature) bool {
	return slices.ContainsFunc(violations(a), func(signature ViolationSignature) bool {
		return signature.Property == want.Property && signature.Trigger == want.Trigger &&
			signature.Detail == want.Detail && slices.Equal(signature.Affected, want.Affected)
	})
}

func compareDiscovery(discovered, replayed Artifact) error {
	if !compatibleInput(discovered, replayed) || !reflect.DeepEqual(discovered.Identity, replayed.Identity) {
		return fmt.Errorf("%w: discovery and replay identities differ", errIncompatible)
	}
	if discovered.Expected.Frontier || replayed.Expected.Frontier ||
		discovered.Expected.Invalid != "" || replayed.Expected.Invalid != "" ||
		len(discovered.Expected.Records) == 0 || len(replayed.Expected.Records) == 0 {
		return fmt.Errorf("%w: unfinished discovery or replay", errMissingEvidence)
	}
	if _, err := compareRecords(discovered.Expected.Records, replayed.Expected.Records); err != nil {
		return err
	}
	if !reflect.DeepEqual(discovered.Expected.Verdicts, replayed.Expected.Verdicts) {
		return fmt.Errorf("%w: discovery and replay verdicts differ", errReproducibility)
	}
	return nil
}

func confirmFinding(ctx context.Context, run historyRunner, discovery Artifact, signature ViolationSignature) Finding {
	finding := Finding{Discovery: discovery, Signature: signature}
	if !hasViolation(discovery, signature) {
		finding.Diagnostic = "discovery did not exercise the requested violation"
		return finding
	}
	for attempt := 1; attempt <= 2; attempt++ {
		a, err := run(ctx, discovery.Scenario, discovery.Identity.Seed)
		if err != nil {
			finding.Diagnostic = fmt.Sprintf("confirmation %d: %v", attempt, err)
			return finding
		}
		finding.Replays = append(finding.Replays, a)
		if err := compareDiscovery(discovery, a); err != nil {
			finding.Diagnostic = fmt.Sprintf("confirmation %d: %v", attempt, err)
			return finding
		}
	}
	if err := verifyExact(finding.Replays[0], finding.Replays[1]); err != nil {
		finding.Diagnostic = err.Error()
		return finding
	}
	finding.Confirmed = true
	return finding
}
