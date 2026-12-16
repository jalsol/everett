package scenario

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/jalsol/everett/internal/testprotocol"
)

// decisionTape supplies and records one ordered list of input decisions.
type decisionTape struct {
	mu         sync.Mutex
	decisions  []testprotocol.Decision
	used       int
	byteBudget int
	mode       string
	inputSeed  uint64
}

func newDecisionTape(decisions []testprotocol.Decision, mode string, inputSeed uint64) *decisionTape {
	return &decisionTape{
		decisions:  slices.Clone(decisions),
		byteBudget: testprotocol.MaxWorkloadByteLength,
		mode:       mode,
		inputSeed:  inputSeed,
	}
}

func (t *decisionTape) recorded() []testprotocol.Decision {
	return slices.Clone(t.decisions[:t.used])
}

func (t *decisionTape) fail(run *workloadRun, format string, args ...any) {
	t.mu.Unlock()
	run.setInvalid(format, args...)
}

func (t *decisionTape) next(run *workloadRun, kind string, minimum, maximum int64, options []string, maxBytes int) (testprotocol.Decision, bool) {
	t.mu.Lock()
	index := t.used
	if index < len(t.decisions) {
		recorded := t.decisions[index]
		if err := matchRequest(recorded, kind, minimum, maximum, options, maxBytes); err != nil {
			t.fail(run, "decision %d: %v", index+1, err)
			return testprotocol.Decision{}, false
		}
		t.used++
		t.mu.Unlock()
		return recorded, true
	}
	if t.mode == testprotocol.ModeReplay {
		t.fail(run, "saved input tape exhausted at decision %d", index+1)
		return testprotocol.Decision{}, false
	}
	if t.used >= testprotocol.MaxWorkloadDecisions {
		t.fail(run, "workload requested more than %d decisions", testprotocol.MaxWorkloadDecisions)
		return testprotocol.Decision{}, false
	}
	remaining := t.byteBudget
	if remaining < 0 {
		remaining = 0
	}
	generated := generateDecision(kind, minimum, maximum, options, maxBytes, remaining, t.rngFor(index))
	if len(generated.Bytes) > remaining {
		t.fail(run, "workload byte decisions exceed %d bytes", testprotocol.MaxWorkloadByteLength)
		return testprotocol.Decision{}, false
	}
	t.byteBudget -= len(generated.Bytes)
	t.decisions = append(t.decisions, generated)
	t.used++
	t.mu.Unlock()
	return generated, true
}

func (t *decisionTape) rngFor(index int) *rand.Rand {
	return rand.New(rand.NewPCG(t.inputSeed, uint64(index+1)))
}

func generateDecision(kind string, minimum, maximum int64, options []string, maxBytes, remaining int, rng *rand.Rand) testprotocol.Decision {
	limit := maxBytes
	if kind == testprotocol.InputBytes && limit > remaining {
		limit = remaining
	}
	generated := testprotocol.GenerateDecision(kind, minimum, maximum, options, limit, rng)
	if kind == testprotocol.InputBytes {
		generated.MaxBytes = maxBytes
	}
	return generated
}

func matchRequest(recorded testprotocol.Decision, kind string, minimum, maximum int64, options []string, maxBytes int) error {
	if recorded.Kind != kind {
		return fmt.Errorf("requested %s input but recorded decision is %s", kind, recorded.Kind)
	}
	switch kind {
	case testprotocol.InputInt:
		if recorded.Min != minimum || recorded.Max != maximum {
			return fmt.Errorf("integer range %d..%d differs from recorded %d..%d", minimum, maximum, recorded.Min, recorded.Max)
		}
	case testprotocol.InputChoice:
		if !slices.Equal(recorded.Options, options) {
			return fmt.Errorf("choice options differ from the recorded options")
		}
	case testprotocol.InputBytes:
		if recorded.MaxBytes != maxBytes {
			return fmt.Errorf("byte maximum %d differs from recorded %d", maxBytes, recorded.MaxBytes)
		}
	}
	return nil
}

func (r *workloadRun) inputInt(minimum, maximum int) int {
	if r.tape == nil {
		return minimum
	}
	decision, ok := r.tape.next(r, testprotocol.InputInt, int64(minimum), int64(maximum), nil, 0)
	if !ok {
		return 0
	}
	return int(decision.Int)
}

func (r *workloadRun) inputChoice(options []string) string {
	if r.tape == nil {
		return options[0]
	}
	decision, ok := r.tape.next(r, testprotocol.InputChoice, 0, 0, options, 0)
	if !ok {
		return ""
	}
	return decision.Choice
}

func (r *workloadRun) inputBytes(maxBytes int) []byte {
	if r.tape == nil {
		return nil
	}
	decision, ok := r.tape.next(r, testprotocol.InputBytes, 0, 0, nil, maxBytes)
	if !ok {
		return nil
	}
	return slices.Clone(decision.Bytes)
}

func (r *workloadRun) finishTape() string {
	if r.tape == nil {
		return ""
	}
	r.tape.mu.Lock()
	defer r.tape.mu.Unlock()
	if r.tape.mode == testprotocol.ModeReplay && r.tape.used != len(r.tape.decisions) {
		return fmt.Sprintf("saved input tape has %d unused decisions", len(r.tape.decisions)-r.tape.used)
	}
	return ""
}
