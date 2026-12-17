package scenario

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// PropertyKind selects how an assertion is aggregated across a campaign.
type PropertyKind string

const (
	Always              PropertyKind = "always"
	AlwaysOrUnreachable PropertyKind = "always-or-unreachable"
	Sometimes           PropertyKind = "sometimes"
	Reachable           PropertyKind = "reachable"
	Unreachable         PropertyKind = "unreachable"
)

// Property declares one stable assertion identity before the workload runs.
type Property struct {
	ID   string
	Kind PropertyKind
}

// Node is an additional simulated machine the workload owns.
type Node struct {
	Name    string
	Address string
	Run     func(context.Context) error
	// Recover checks each restored image when automatic crash points are enabled.
	Recover func(context.Context, *WorkloadContext, CrashState) error
}

// Workload is an ordinary Go program evaluated under Everett or plain go test.
type Workload struct {
	Properties []Property
	Nodes      []Node
	Run        func(context.Context, *WorkloadContext) error
}

type GuidanceKind string

const (
	GuidanceNumber GuidanceKind = "number"
	GuidanceBool   GuidanceKind = "bool"
	GuidanceJSON   GuidanceKind = "json"
)

type GuidanceDirection string

const (
	Higher GuidanceDirection = "higher"
	Lower  GuidanceDirection = "lower"
	True   GuidanceDirection = "true"
	False  GuidanceDirection = "false"
	Change GuidanceDirection = "change"
)

// AssertionEvaluation is one recorded assertion outcome.
type AssertionEvaluation struct {
	Checkpoint, State uint64
	Property          string
	Kind              PropertyKind
	Condition         bool
	Detail            string
	At                time.Duration
}

// LifecycleEvent is a named workload event or setup boundary.
type LifecycleEvent struct {
	Name    string
	Fields  map[string]string
	Setup   bool
	At      time.Duration
	Virtual bool
}

// CoveragePoint is an explicitly declared point reached during a run.
type CoveragePoint struct {
	Name string
	At   time.Duration
}

// GuidanceValue is a non-property signal used only to prioritize runs.
type GuidanceValue struct {
	Name      string
	Kind      GuidanceKind
	Direction GuidanceDirection
	Number    float64
	Bool      bool
	JSON      json.RawMessage
	At        time.Duration
}

// FaultPause records a paused fault-injection interval.
type FaultPause struct {
	Start time.Duration
	End   time.Duration
	// Active names faults already in effect when the pause began.
	Active []string
}

type faultHook struct {
	Name string
	Run  func() error
}

// WorkloadContext exposes workload inputs, assertions and runtime controls.
// Methods are safe to call from application goroutines.
type WorkloadContext struct {
	run *workloadRun
}

type workloadRun struct {
	mu          sync.Mutex
	recovery    recoveryRun
	auto        *autoDriver
	catalog     []Property
	properties  map[string]PropertyKind
	evaluations []AssertionEvaluation
	events      []LifecycleEvent
	coverage    []CoveragePoint
	guidance    []GuidanceValue
	pauses      []FaultPause
	hooks       []faultHook
	paused      bool
	pauseStart  time.Duration
	pauseActive []string
	invalid     string
	local       bool
	tape        *decisionTape
	faults      *faultController
	start       time.Time
	t           *testing.T
	failures    []string
}

const maxWorkloadProperties = 256

func newWorkloadRun(workload Workload, local bool, t *testing.T) (*workloadRun, error) {
	if err := validateWorkload(workload); err != nil {
		return nil, err
	}
	run := &workloadRun{
		catalog:    slices.Clone(workload.Properties),
		properties: make(map[string]PropertyKind, len(workload.Properties)),
		local:      local,
		start:      time.Now(),
		t:          t,
	}
	for _, property := range workload.Properties {
		run.properties[property.ID] = property.Kind
	}
	return run, nil
}

func validateWorkload(workload Workload) error {
	if workload.Run == nil {
		return errors.New("workload requires a Run function")
	}
	if len(workload.Properties) > maxWorkloadProperties {
		return fmt.Errorf("workload declares more than %d properties", maxWorkloadProperties)
	}
	seen := make(map[string]PropertyKind, len(workload.Properties))
	for _, property := range workload.Properties {
		if err := validateProperty(property); err != nil {
			return err
		}
		if previous, exists := seen[property.ID]; exists {
			if previous != property.Kind {
				return fmt.Errorf("property %q declared with both %q and %q", property.ID, previous, property.Kind)
			}
			return fmt.Errorf("duplicate property %q", property.ID)
		}
		seen[property.ID] = property.Kind
	}
	nodes := make(map[string]bool, len(workload.Nodes))
	for _, node := range workload.Nodes {
		if node.Name == "" || strings.TrimSpace(node.Name) != node.Name || node.Run == nil {
			return fmt.Errorf("invalid workload node %q", node.Name)
		}
		if nodes[node.Name] {
			return fmt.Errorf("duplicate workload node %q", node.Name)
		}
		if node.Address != "" {
			address, err := netip.ParseAddr(node.Address)
			if err != nil || !address.Is4() {
				return fmt.Errorf("workload node %q needs an IPv4 address", node.Name)
			}
		}
		nodes[node.Name] = true
	}
	return nil
}

func validateProperty(property Property) error {
	if property.ID == "" || strings.TrimSpace(property.ID) != property.ID ||
		strings.ContainsAny(property.ID, "\r\n\x00") || len(property.ID) > 256 {
		return fmt.Errorf("invalid property id %q", property.ID)
	}
	switch property.Kind {
	case Always, AlwaysOrUnreachable, Sometimes, Reachable, Unreachable:
		return nil
	default:
		return fmt.Errorf("property %q has unknown kind %q", property.ID, property.Kind)
	}
}

func (r *workloadRun) elapsed() time.Duration { return time.Since(r.start) }

func (r *workloadRun) setInvalid(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.invalid == "" {
		r.invalid = fmt.Sprintf(format, args...)
	}
}

func (r *workloadRun) invalidErr() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.invalid == "" {
		return nil
	}
	return errors.New(r.invalid)
}

// Int requests one bounded integer decision.
func (c *WorkloadContext) Int(minimum, maximum int) int {
	if minimum > maximum {
		c.run.setInvalid("integer request has minimum %d above maximum %d", minimum, maximum)
		return 0
	}
	return c.run.inputInt(minimum, maximum)
}

// Choice requests one option from a nonempty declared set.
func (c *WorkloadContext) Choice(options []string) string {
	if len(options) == 0 {
		c.run.setInvalid("choice request has no options")
		return ""
	}
	return c.run.inputChoice(slices.Clone(options))
}

// Bytes requests one bounded byte sequence.
func (c *WorkloadContext) Bytes(maxBytes int) []byte {
	if maxBytes < 0 {
		c.run.setInvalid("byte request has negative maximum %d", maxBytes)
		return nil
	}
	return c.run.inputBytes(maxBytes)
}

func (c *WorkloadContext) assertion(property string, kind PropertyKind, condition bool, detail []string) {
	text := strings.Join(detail, " ")
	c.run.mu.Lock()
	defer c.run.mu.Unlock()
	declared, exists := c.run.properties[property]
	if !exists {
		if c.run.invalid == "" {
			c.run.invalid = fmt.Sprintf("assertion references undeclared property %q", property)
		}
		return
	}
	if declared != kind {
		if c.run.invalid == "" {
			c.run.invalid = fmt.Sprintf("assertion for %q uses %q but the catalog declares %q", property, kind, declared)
		}
		return
	}
	state := c.run.recovery.currentState()
	c.run.evaluations = append(c.run.evaluations, AssertionEvaluation{
		Checkpoint: state.Checkpoint, State: state.Index,
		Property: property, Kind: kind, Condition: condition, Detail: text, At: c.run.elapsed(),
	})
}

// Always records an assertion that must hold on every evaluation.
func (c *WorkloadContext) Always(property string, condition bool, detail ...string) {
	c.assertion(property, Always, condition, detail)
}

// AlwaysOrUnreachable records an assertion that must hold when its site runs.
func (c *WorkloadContext) AlwaysOrUnreachable(property string, condition bool, detail ...string) {
	c.assertion(property, AlwaysOrUnreachable, condition, detail)
}

// Sometimes records an assertion that must be satisfied at least once.
func (c *WorkloadContext) Sometimes(property string, condition bool, detail ...string) {
	c.assertion(property, Sometimes, condition, detail)
}

// Reachable records whether a declared site was reached.
func (c *WorkloadContext) Reachable(property string, reached bool, detail ...string) {
	c.assertion(property, Reachable, reached, detail)
}

// Unreachable records whether a declared site was reached. Reaching it violates it.
func (c *WorkloadContext) Unreachable(property string, reached bool, detail ...string) {
	c.assertion(property, Unreachable, reached, detail)
}

// Event records a named lifecycle event and copied details.
func (c *WorkloadContext) Event(name string, fields map[string]string) {
	if name == "" || strings.ContainsAny(name, "\r\n\x00") {
		c.run.setInvalid("invalid lifecycle event name %q", name)
		return
	}
	c.run.mu.Lock()
	defer c.run.mu.Unlock()
	c.run.events = append(c.run.events, LifecycleEvent{
		Name: name, Fields: maps.Clone(fields), At: c.run.elapsed(),
	})
}

// SetupComplete marks the boundary between setup and tested activity.
func (c *WorkloadContext) SetupComplete() {
	c.run.mu.Lock()
	defer c.run.mu.Unlock()
	c.run.events = append(c.run.events, LifecycleEvent{
		Name: "setup-complete", Setup: true, At: c.run.elapsed(),
	})
}

// Coverage records that an explicitly named coverage point was reached.
func (c *WorkloadContext) Coverage(name string) {
	if name == "" || strings.ContainsAny(name, "\r\n\x00") {
		c.run.setInvalid("invalid coverage point %q", name)
		return
	}
	c.run.mu.Lock()
	defer c.run.mu.Unlock()
	c.run.coverage = append(c.run.coverage, CoveragePoint{Name: name, At: c.run.elapsed()})
}

// GuidanceNumber reports a numeric search signal and its preferred direction.
func (c *WorkloadContext) GuidanceNumber(name string, value float64, direction GuidanceDirection) {
	if direction != Higher && direction != Lower {
		c.run.setInvalid("numeric guidance %q requires higher or lower direction", name)
		return
	}
	c.run.addGuidance(GuidanceValue{Name: name, Kind: GuidanceNumber, Direction: direction, Number: value})
}

// GuidanceBool reports a boolean search signal and its preferred value.
func (c *WorkloadContext) GuidanceBool(name string, value bool, direction GuidanceDirection) {
	if direction != True && direction != False {
		c.run.setInvalid("boolean guidance %q requires true or false direction", name)
		return
	}
	c.run.addGuidance(GuidanceValue{Name: name, Kind: GuidanceBool, Direction: direction, Bool: value})
}

// GuidanceJSON reports a JSON search signal. JSON guidance is only a priority hint.
func (c *WorkloadContext) GuidanceJSON(name string, value any, direction GuidanceDirection) {
	if direction != Change && direction != Higher && direction != Lower {
		c.run.setInvalid("JSON guidance %q requires change, higher or lower direction", name)
		return
	}
	data, err := json.Marshal(value)
	if err != nil {
		c.run.setInvalid("JSON guidance %q: %v", name, err)
		return
	}
	c.run.addGuidance(GuidanceValue{Name: name, Kind: GuidanceJSON, Direction: direction, JSON: data})
}

func (r *workloadRun) addGuidance(value GuidanceValue) {
	if value.Name == "" || strings.ContainsAny(value.Name, "\r\n\x00") {
		r.setInvalid("invalid guidance name %q", value.Name)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	value.At = r.elapsed()
	r.guidance = append(r.guidance, value)
}

// PauseFaults stops new environment faults from being scheduled.
func (c *WorkloadContext) PauseFaults() {
	c.run.mu.Lock()
	defer c.run.mu.Unlock()
	if c.run.paused {
		if c.run.invalid == "" {
			c.run.invalid = "faults paused twice without resuming"
		}
		return
	}
	c.run.paused = true
	c.run.pauseStart = c.run.elapsed()
	c.run.pauseActive = c.run.activeFaults()
}

// ResumeFaults resumes environment fault injection after a pause.
func (c *WorkloadContext) ResumeFaults() {
	c.run.mu.Lock()
	defer c.run.mu.Unlock()
	if !c.run.paused {
		if c.run.invalid == "" {
			c.run.invalid = "faults resumed without a pause"
		}
		return
	}
	c.run.paused = false
	active := append(slices.Clone(c.run.pauseActive), c.run.activeFaults()...)
	slices.Sort(active)
	active = slices.Compact(active)
	c.run.pauses = append(c.run.pauses, FaultPause{
		Start: c.run.pauseStart, End: c.run.elapsed(), Active: active,
	})
	c.run.pauseActive = nil
}

func (r *workloadRun) activeFaults() []string {
	var active []string
	for _, name := range r.activeInjected() {
		active = append(active, name)
	}
	return active
}

// activeInjected is replaced by the fault controller build. With no controller
// no fault is active during a pause.
func (r *workloadRun) activeInjected() []string {
	if r.faults == nil {
		return nil
	}
	return r.faults.activeNames()
}

// AddFaultHook registers a Go hook for the seeded fault controller.
func (c *WorkloadContext) AddFaultHook(name string, hook func() error) {
	if name == "" || hook == nil {
		c.run.setInvalid("invalid fault hook %q", name)
		return
	}
	c.run.mu.Lock()
	defer c.run.mu.Unlock()
	c.run.hooks = append(c.run.hooks, faultHook{Name: name, Run: hook})
}

func (r *workloadRun) activeHooks() []faultHook {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.hooks)
}

func (r *workloadRun) finish() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.paused {
		r.paused = false
		active := append(slices.Clone(r.pauseActive), r.activeFaults()...)
		slices.Sort(active)
		active = slices.Compact(active)
		r.pauses = append(r.pauses, FaultPause{
			Start: r.pauseStart, End: r.elapsed(), Active: active,
		})
		r.pauseActive = nil
	}
	var failures []string
	for _, evaluation := range r.evaluations {
		violation := false
		switch evaluation.Kind {
		case Always, AlwaysOrUnreachable:
			violation = !evaluation.Condition
		case Unreachable:
			violation = evaluation.Condition
		}
		if violation {
			detail := evaluation.Detail
			if detail == "" {
				detail = fmt.Sprintf("%s assertion failed", evaluation.Kind)
			}
			failures = append(failures, fmt.Sprintf("%s: %s", evaluation.Property, detail))
		}
	}
	r.failures = failures
	return failures
}

// RunWorkload runs an ordinary workload. Outside an Everett worker it runs once.
func RunWorkload(t *testing.T, workload Workload) {
	t.Helper()
	ctx := t.Context()
	request := os.Getenv("EVERETT_WORKLOAD_REQUEST")
	if request == "" {
		runWorkloadLocal(t, ctx, workload)
		return
	}
	runWorkloadPlatform(t, ctx, workload, request)
}
