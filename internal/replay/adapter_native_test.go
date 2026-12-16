//go:build !sim

package replay

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/neria-cloud/gosim/metatesting"
)

func runScenario(t *testing.T, worker *metatesting.MetaT, scenario Scenario, seed int64) (Artifact, error) {
	t.Helper()
	data, err := encodeScenario(scenario)
	if err != nil {
		return Artifact{}, err
	}
	result, err := worker.Run(t, &metatesting.RunConfig{
		Test: workerTestID, Seed: seed,
		ExtraEnv: []string{scenarioEnv + "=" + string(data)},
	})
	if err != nil {
		return Artifact{}, fmt.Errorf("incomplete worker run: %w", err)
	}
	if result.Failed || result.Err != "" {
		return Artifact{}, fmt.Errorf("incomplete worker run: %s", result.Err)
	}

	final, records, err := decodeFrames(result.LogOutput)
	if err != nil {
		return Artifact{}, fmt.Errorf("incomplete worker run: %w", err)
	}
	identity := final.Identity
	if identity.TestID != workerTestID || identity.BuildDigest != result.BuildDigest ||
		identity.ReplayRevision != result.ReplayRevision || identity.Seed != seed ||
		identity.FixtureDigest != scenario.Fixture.digest() {
		return Artifact{}, fmt.Errorf("incomplete worker run: terminal identity mismatch")
	}
	return Artifact{Identity: identity, Scenario: scenario, Expected: Evidence{
		Records: records, Verdicts: final.Verdicts, Checksum: hex.EncodeToString(result.Checksum),
	}}, nil
}

func decodeFrames(logs []byte) (terminal, []Record, error) {
	var last *terminal
	var records []Record
	seq := 0
	for _, line := range bytes.Split(logs, []byte{'\n'}) {
		text := strings.TrimSpace(string(line))
		if text == "" || strings.HasPrefix(text, "=== RUN   ") ||
			strings.HasPrefix(text, "--- PASS: ") || strings.HasPrefix(text, "--- FAIL: ") ||
			strings.HasPrefix(text, "--- SKIP: ") {
			continue
		}
		var entry struct {
			Message string          `json:"msg"`
			Payload json.RawMessage `json:"frame"`
		}
		if err := json.Unmarshal(line, &entry); err != nil {
			return terminal{}, nil, fmt.Errorf("malformed log line: %w", err)
		}
		if entry.Message != eventTag {
			continue
		}
		var payload string
		if err := json.Unmarshal(entry.Payload, &payload); err != nil {
			return terminal{}, nil, fmt.Errorf("malformed frame attribute: %w", err)
		}
		var current frame
		if err := decodeJSON([]byte(payload), &current); err != nil {
			return terminal{}, nil, fmt.Errorf("malformed replay frame: %w", err)
		}
		if last != nil {
			return terminal{}, nil, fmt.Errorf("replay frame after terminal")
		}
		seq++
		if current.Sequence != seq {
			return terminal{}, nil, fmt.Errorf("frame sequence %d; expected %d", current.Sequence, seq)
		}
		switch {
		case current.Terminal != nil && current.Record == nil:
			last = current.Terminal
			if len(last.Verdicts) == 0 {
				return terminal{}, nil, fmt.Errorf("missing terminal verdicts")
			}
		case current.Record != nil && current.Terminal == nil:
			record := *current.Record
			if record.Sequence != seq || record.VirtualNS < 0 || !oneRecordKind(record) {
				return terminal{}, nil, fmt.Errorf("malformed semantic record %d", seq)
			}
			records = append(records, record)
		default:
			return terminal{}, nil, fmt.Errorf("malformed frame %d", seq)
		}
	}
	if last == nil {
		return terminal{}, nil, fmt.Errorf("missing terminal frame")
	}
	return *last, records, nil
}

func oneRecordKind(record Record) bool {
	kinds := 0
	for _, set := range []bool{record.Boundary != nil, record.Chosen != nil, record.Observation != nil} {
		if set {
			kinds++
		}
	}
	return kinds == 1
}
