//go:build !sim

package replay

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/neria-cloud/gosim/metatesting"
)

const nativeLimit = 2 * time.Second

type adapter struct {
	worker *metatesting.MetaT
}

func (a *adapter) discard() {
	if a.worker != nil {
		// MetaT registers cleanup with the test, which also checks Close's result.
		_ = a.worker.Close()
		a.worker = nil
	}
}

func (a *adapter) run(t *testing.T, scenario Scenario, seed int64) (Artifact, error) {
	t.Helper()
	return a.runContext(t.Context(), t, scenario, seed)
}

func (a *adapter) warm(t *testing.T) {
	t.Helper()
	if a.worker == nil {
		a.worker = metatesting.ForPackage(t, metatesting.Options{})
	}
}

func (a *adapter) runContext(ctx context.Context, t *testing.T, scenario Scenario, seed int64) (Artifact, error) {
	t.Helper()
	if err := ctx.Err(); err != nil {
		return Artifact{}, err
	}
	data, err := encodeScenario(scenario)
	if err != nil {
		return Artifact{}, err
	}
	a.warm(t)
	if err := ctx.Err(); err != nil {
		return Artifact{}, err
	}
	worker := a.worker
	type response struct {
		result *metatesting.RunResult
		err    error
	}
	replies := make(chan response, 1)
	go func() {
		defer close(replies)
		result, err := workerRequest(t, worker, data, seed)
		replies <- response{result, err}
	}()

	var reply response
	select {
	case reply = <-replies:
	case <-ctx.Done():
	}
	// Cancellation wins even if the reply became ready at the same time.
	if err := ctx.Err(); err != nil {
		// Closing MetaT mid-response closes its output pipe and can abort the
		// process with SIGPIPE. Discard ownership now and drain within the
		// native watchdog before reaping the worker.
		a.worker = nil
		reaped := make(chan struct{})
		go func() {
			defer close(reaped)
			for range replies {
				// Discard any response not already received by the select.
			}
			_ = worker.Close()
		}()
		t.Cleanup(func() { <-reaped })
		return Artifact{}, err
	}
	result, err := reply.result, reply.err
	if err != nil {
		a.discard()
		return Artifact{}, fmt.Errorf("incomplete worker run: %w", err)
	}
	if result.Failed || result.Err != "" {
		a.discard()
		return Artifact{}, fmt.Errorf("incomplete worker run: %s", result.Err)
	}

	final, records, err := decodeFrames(result.LogOutput)
	if err != nil {
		a.discard()
		return Artifact{}, fmt.Errorf("incomplete worker run: %w", err)
	}
	identity := final.Identity
	wantTrace := ""
	if scenario.Overlap != nil {
		wantTrace = overlapTrace
	}
	if identity.TestID != workerTestID || identity.BuildDigest != result.BuildDigest ||
		identity.ReplayRevision != result.ReplayRevision || identity.Seed != seed ||
		identity.FixtureDigest != scenario.fixtureDigest() || identity.Trace != wantTrace {
		a.discard()
		return Artifact{}, fmt.Errorf("incomplete worker run: terminal identity mismatch")
	}
	scenario.Decisions = slices.Clone(scenario.Decisions)
	if scenario.Overlap != nil {
		config := *scenario.Overlap
		scenario.Overlap = &config
	}
	scenario.Frontier = final.Frontier || final.Invalid != ""
	return Artifact{Identity: identity, Scenario: scenario, Expected: Evidence{
		Frontier: final.Frontier, Invalid: final.Invalid,
		Records: records, Verdicts: final.Verdicts, Checksum: hex.EncodeToString(result.Checksum),
	}}, nil
}

func workerRequest(t *testing.T, worker *metatesting.MetaT, data []byte, seed int64) (*metatesting.RunResult, error) {
	closed := make(chan struct{})
	watchdog := time.AfterFunc(nativeLimit, func() {
		defer close(closed)
		_ = worker.Close()
	})
	result, err := worker.Run(t, &metatesting.RunConfig{
		Test: workerTestID, Seed: seed,
		ExtraEnv: []string{scenarioEnv + "=" + string(data)},
	})
	if !watchdog.Stop() {
		<-closed
		return nil, fmt.Errorf("native worker deadline exceeded: %w", context.DeadlineExceeded)
	}
	return result, err
}

func decodeFrames(logs []byte) (terminal, []Record, error) {
	if len(logs) > maxLogBytes {
		return terminal{}, nil, fmt.Errorf("worker log exceeds %d bytes", maxLogBytes)
	}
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
			if len(last.Verdicts) == 0 && !last.Frontier && last.Invalid == "" {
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
