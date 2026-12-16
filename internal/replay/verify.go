package replay

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
)

var (
	errIncompatible    = errors.New("incompatible replay")
	errMissingEvidence = errors.New("missing replay evidence")
	errReproducibility = errors.New("reproducibility failure")
)

func compatibleInput(reference, actual Artifact) bool {
	return reference.Identity.TestID == actual.Identity.TestID &&
		reference.Identity.Seed == actual.Identity.Seed &&
		reference.Identity.FixtureDigest == actual.Identity.FixtureDigest &&
		reflect.DeepEqual(reference.Scenario, actual.Scenario)
}

func verifyExact(reference, actual Artifact) error {
	if !compatibleInput(reference, actual) || !reflect.DeepEqual(reference.Identity, actual.Identity) {
		return fmt.Errorf("%w: identity or decisions changed", errIncompatible)
	}
	if reference.Expected.Frontier || actual.Expected.Frontier || reference.Expected.Invalid != "" || actual.Expected.Invalid != "" {
		return fmt.Errorf("%w: unfinished history", errMissingEvidence)
	}
	if reference.Expected.Checksum == "" || actual.Expected.Checksum == "" {
		return fmt.Errorf("%w: execution checksum", errMissingEvidence)
	}
	if len(reference.Expected.Records) == 0 || len(actual.Expected.Records) == 0 ||
		len(reference.Expected.Verdicts) == 0 || len(actual.Expected.Verdicts) == 0 {
		return fmt.Errorf("%w: semantic records or verdicts", errMissingEvidence)
	}
	if _, err := compareRecords(reference.Expected.Records, actual.Expected.Records); err != nil {
		return fmt.Errorf("%w: %w", errReproducibility, err)
	}
	if !reflect.DeepEqual(reference.Expected.Verdicts, actual.Expected.Verdicts) {
		return fmt.Errorf("%w: property verdicts changed", errReproducibility)
	}
	if reference.Expected.Checksum != actual.Expected.Checksum {
		return fmt.Errorf("%w: execution checksum changed", errReproducibility)
	}
	return nil
}

func verifyRegression(reference, actual Artifact) ([]Verdict, error) {
	if !compatibleInput(reference, actual) {
		return nil, fmt.Errorf("%w: test, fixture, seed or decisions changed", errIncompatible)
	}
	if len(actual.Expected.Records) == 0 || len(actual.Expected.Verdicts) == 0 {
		return nil, fmt.Errorf("%w: current semantic records or verdicts", errMissingEvidence)
	}
	for _, before := range reference.Expected.Verdicts {
		if before.Exercised && !before.Passed {
			if !slices.ContainsFunc(actual.Expected.Verdicts, func(after Verdict) bool {
				return before.Name == after.Name && after.Exercised
			}) {
				return nil, fmt.Errorf("%w: trigger for %s did not run", errMissingEvidence, before.Name)
			}
		}
	}
	return slices.Clone(actual.Expected.Verdicts), nil
}
