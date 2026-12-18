package testprotocol

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
)

const (
	WorkloadVersion          = 1
	WorkloadRequestEnv       = "EVERETT_WORKLOAD_REQUEST"
	WorkloadResponseMarker   = "EVERETT_WORKLOAD_RESPONSE "
	MaxWorkloadRequestBytes  = 16 * 1024
	MaxWorkloadResponseBytes = 128 * 1024
	MaxWorkloadDecisions     = 128
	MaxWorkloadProperties    = 256
	MaxWorkloadByteLength    = 8 * 1024
)

const (
	InputInt    = "int"
	InputChoice = "choice"
	InputBytes  = "bytes"

	ModeSearch = "search"
	ModeReplay = "replay"
)

// Property declares one assertion identity before a workload runs.
type Property struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

// Decision is one recorded workload input and the request that consumed it.
type Decision struct {
	Kind     string   `json:"kind"`
	Min      int64    `json:"min,omitempty"`
	Max      int64    `json:"max,omitempty"`
	Options  []string `json:"options,omitempty"`
	MaxBytes int      `json:"max_bytes,omitempty"`
	Int      int64    `json:"int,omitempty"`
	Choice   string   `json:"choice,omitempty"`
	Bytes    []byte   `json:"bytes,omitempty"`
}

// CrashCheck describes one explicit crash checkpoint in execution order.
type CrashCheck struct {
	Node      string `json:"node"`
	MaxStates uint64 `json:"max_states"`
	Checked   uint64 `json:"checked"`
	Exhausted bool   `json:"exhausted"`
}

type Evaluation struct {
	Checkpoint uint64 `json:"checkpoint,omitempty"`
	State      uint64 `json:"state,omitempty"`
	Property   string `json:"property"`
	Kind       string `json:"kind"`
	Condition  bool   `json:"condition"`
	Detail     string `json:"detail,omitempty"`
	AtNS       int64  `json:"at_ns,omitempty"`
}

type LifecycleEvent struct {
	Name   string            `json:"name"`
	Fields map[string]string `json:"fields,omitempty"`
	Setup  bool              `json:"setup,omitempty"`
	AtNS   int64             `json:"at_ns,omitempty"`
}

type CoveragePoint struct {
	Name string `json:"name"`
	AtNS int64  `json:"at_ns,omitempty"`
}

type GuidanceValue struct {
	Name      string          `json:"name"`
	Kind      string          `json:"kind"`
	Direction string          `json:"direction"`
	Number    float64         `json:"number,omitempty"`
	Bool      bool            `json:"bool,omitempty"`
	JSON      json.RawMessage `json:"json,omitempty"`
	AtNS      int64           `json:"at_ns,omitempty"`
}

type FaultPause struct {
	StartNS int64    `json:"start_ns"`
	EndNS   int64    `json:"end_ns"`
	Active  []string `json:"active,omitempty"`
}

type FaultInjection struct {
	Version int    `json:"version,omitempty"`
	Class   string `json:"class"`
	Target  string `json:"target,omitempty"`
	StartNS int64  `json:"start_ns"`
	EndNS   int64  `json:"end_ns"`
	Detail  string `json:"detail,omitempty"`
}

const MaxAutoPoints = 256

// AutoPlan selects discovery (Target zero) or a one-based occurrence.
type AutoPlan struct {
	Target    int    `json:"target"`
	MaxPoints int    `json:"max_points"`
	MaxStates uint64 `json:"max_states"`
}

type Mutation struct {
	Node      string `json:"node"`
	Operation string `json:"operation"`
	Site      string `json:"site"`
}
type AutoTrace struct {
	Plan      AutoPlan   `json:"plan"`
	Points    []Mutation `json:"points"`
	Truncated bool       `json:"truncated,omitempty"`
}

func (p AutoPlan) Validate() error {
	if p.MaxPoints < 1 || p.MaxPoints > MaxAutoPoints || p.Target < 0 || p.Target > p.MaxPoints || p.MaxStates == 0 {
		return fmt.Errorf("invalid automatic crash point or budget")
	}
	return nil
}

type WorkloadRequest struct {
	Auto         *AutoPlan     `json:"auto,omitempty"`
	Version      int           `json:"version"`
	Test         string        `json:"test"`
	Seed         int64         `json:"seed"`
	InputSeed    uint64        `json:"input_seed"`
	Mode         string        `json:"mode"`
	Properties   []Property    `json:"properties,omitempty"`
	Decisions    []Decision    `json:"decisions,omitempty"`
	Features     []string      `json:"features,omitempty"`
	FaultProfile *FaultProfile `json:"fault_profile,omitempty"`
}

type WorkloadResponse struct {
	Auto         *AutoTrace       `json:"auto,omitempty"`
	Version      int              `json:"version"`
	Test         string           `json:"test"`
	Properties   []Property       `json:"properties"`
	Decisions    []Decision       `json:"decisions,omitempty"`
	Evaluations  []Evaluation     `json:"evaluations,omitempty"`
	CrashChecks  []CrashCheck     `json:"crash_checks,omitempty"`
	Events       []LifecycleEvent `json:"events,omitempty"`
	Coverage     []CoveragePoint  `json:"coverage,omitempty"`
	Guidance     []GuidanceValue  `json:"guidance,omitempty"`
	Pauses       []FaultPause     `json:"pauses,omitempty"`
	FaultProfile *FaultProfile    `json:"fault_profile,omitempty"`
	Faults       []FaultInjection `json:"faults,omitempty"`
	Invalid      string           `json:"invalid,omitempty"`
}

func decodeStrict(data []byte, dst any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return fmt.Errorf("expected exactly one JSON value")
	}
	return nil
}

func EncodeWorkloadRequest(request WorkloadRequest) ([]byte, error) {
	if err := request.Validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxWorkloadRequestBytes {
		return nil, fmt.Errorf("workload request exceeds %d bytes", MaxWorkloadRequestBytes)
	}
	return data, nil
}

func DecodeWorkloadRequest(data []byte) (WorkloadRequest, error) {
	var request WorkloadRequest
	if len(data) > MaxWorkloadRequestBytes {
		return request, fmt.Errorf("workload request exceeds %d bytes", MaxWorkloadRequestBytes)
	}
	if err := decodeStrict(data, &request); err != nil {
		return request, fmt.Errorf("workload request: %w", err)
	}
	return request, request.Validate()
}

func (r WorkloadRequest) Validate() error {
	if r.Auto != nil {
		if err := r.Auto.Validate(); err != nil {
			return err
		}
		if !slices.Contains(r.Features, "fs") || r.FaultProfile != nil && len(r.FaultProfile.Classes) > 0 {
			return fmt.Errorf("automatic crash points require fs and no scheduled faults")
		}
	}
	if r.Version != WorkloadVersion {
		return fmt.Errorf("unsupported workload request version %d", r.Version)
	}
	if r.Test == "" || strings.ContainsAny(r.Test, "/\r\n\x00") {
		return fmt.Errorf("workload request requires one test name")
	}
	if r.Mode != ModeSearch && r.Mode != ModeReplay {
		return fmt.Errorf("workload mode must be %q or %q", ModeSearch, ModeReplay)
	}
	if err := validateProperties(r.Properties); err != nil {
		return err
	}
	if len(r.Decisions) > MaxWorkloadDecisions {
		return fmt.Errorf("workload decision count exceeds %d", MaxWorkloadDecisions)
	}
	totalBytes := 0
	for i, decision := range r.Decisions {
		if err := decision.Validate(); err != nil {
			return fmt.Errorf("decisions[%d]: %w", i, err)
		}
		totalBytes += len(decision.Bytes)
	}
	if totalBytes > MaxWorkloadByteLength {
		return fmt.Errorf("workload byte decisions exceed %d bytes", MaxWorkloadByteLength)
	}
	for _, feature := range r.Features {
		if feature != "rt" && feature != "fs" && feature != "net" {
			return fmt.Errorf("workload request has unknown feature %q", feature)
		}
	}
	if r.FaultProfile != nil {
		if err := r.FaultProfile.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func EncodeWorkloadResponse(response WorkloadResponse) ([]byte, error) {
	if err := response.Validate(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(response)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxWorkloadResponseBytes {
		return nil, fmt.Errorf("workload response exceeds %d bytes", MaxWorkloadResponseBytes)
	}
	return data, nil
}

func DecodeWorkloadResponse(data []byte) (WorkloadResponse, error) {
	var response WorkloadResponse
	if len(data) > MaxWorkloadResponseBytes {
		return response, fmt.Errorf("workload response exceeds %d bytes", MaxWorkloadResponseBytes)
	}
	if err := decodeStrict(data, &response); err != nil {
		return response, fmt.Errorf("workload response: %w", err)
	}
	return response, response.Validate()
}

// FrameWorkloadResponse makes one marked response line that a worker can print.
func FrameWorkloadResponse(response WorkloadResponse) ([]byte, error) {
	data, err := EncodeWorkloadResponse(response)
	if err != nil {
		return nil, err
	}
	line := WorkloadResponseMarker + base64.StdEncoding.EncodeToString(data) + "\n"
	if len(line) > MaxWorkloadResponseBytes*2 {
		return nil, fmt.Errorf("framed workload response exceeds its bound")
	}
	return []byte(line), nil
}

// MarkedWorkloadResponse finds one marked response in worker output.
func MarkedWorkloadResponse(output []byte) (WorkloadResponse, error) {
	var found []byte
	for _, line := range bytes.Split(output, []byte{'\n'}) {
		line = bytes.TrimSpace(line)
		if !bytes.HasPrefix(line, []byte(WorkloadResponseMarker)) {
			var entry struct {
				Message string `json:"msg"`
			}
			if json.Unmarshal(line, &entry) != nil ||
				!strings.HasPrefix(entry.Message, WorkloadResponseMarker) {
				continue
			}
			line = []byte(strings.TrimSpace(entry.Message))
		}
		if found != nil {
			return WorkloadResponse{}, fmt.Errorf("multiple workload response frames")
		}
		found = line
	}
	if found == nil {
		return WorkloadResponse{}, fmt.Errorf("missing workload response frame")
	}
	encoded := bytes.TrimPrefix(found, []byte(WorkloadResponseMarker))
	data, err := base64.StdEncoding.DecodeString(string(encoded))
	if err != nil {
		return WorkloadResponse{}, fmt.Errorf("malformed workload response frame: %w", err)
	}
	if len(data) > MaxWorkloadResponseBytes {
		return WorkloadResponse{}, fmt.Errorf("workload response exceeds %d bytes", MaxWorkloadResponseBytes)
	}
	return DecodeWorkloadResponse(data)
}

func (r WorkloadResponse) Validate() error {
	if r.Version != WorkloadVersion {
		return fmt.Errorf("unsupported workload response version %d", r.Version)
	}
	if r.Test == "" || strings.ContainsAny(r.Test, "/\r\n\x00") {
		return fmt.Errorf("workload response requires one test name")
	}
	if err := validateProperties(r.Properties); err != nil {
		return err
	}
	properties := make(map[string]string, len(r.Properties))
	for _, property := range r.Properties {
		properties[property.ID] = property.Kind
	}
	if len(r.Decisions) > MaxWorkloadDecisions {
		return fmt.Errorf("workload response decision count exceeds %d", MaxWorkloadDecisions)
	}
	for i, decision := range r.Decisions {
		if err := decision.Validate(); err != nil {
			return fmt.Errorf("decisions[%d]: %w", i, err)
		}
	}
	if a := r.Auto; a != nil && r.Invalid == "" {
		if err := a.Plan.Validate(); err != nil {
			return err
		}
		if len(a.Points) == 0 || len(a.Points) > a.Plan.MaxPoints || a.Truncated && len(a.Points) != a.Plan.MaxPoints {
			return fmt.Errorf("invalid automatic mutation trace")
		}
		for _, p := range a.Points {
			if p.Node == "" || p.Operation == "" || p.Site == "" {
				return fmt.Errorf("missing automatic mutation identity")
			}
		}
		if target := a.Plan.Target; target != 0 {
			if a.Truncated || target != len(a.Points) || len(r.CrashChecks) != 1 || r.CrashChecks[0].Node != a.Points[target-1].Node || r.CrashChecks[0].MaxStates != a.Plan.MaxStates {
				return fmt.Errorf("missing targeted recovery evidence")
			}
		} else if len(r.CrashChecks) != 0 {
			return fmt.Errorf("unexpected recovery during discovery")
		}
	}
	for i, check := range r.CrashChecks {
		if check.Node == "" || check.Checked == 0 || check.Checked > check.MaxStates || (!check.Exhausted && check.Checked != check.MaxStates) {
			return fmt.Errorf("crash_checks[%d] has invalid target or coverage", i)
		}
	}
	for i, evaluation := range r.Evaluations {
		cp, state := evaluation.Checkpoint, evaluation.State
		if (cp == 0) != (state == 0) || cp > uint64(len(r.CrashChecks)) || (cp > 0 && state > r.CrashChecks[cp-1].Checked) {
			return fmt.Errorf("evaluations[%d] has invalid crash state", i)
		}
		kind, exists := properties[evaluation.Property]
		if !exists {
			return fmt.Errorf("evaluations[%d] references undeclared property %q", i, evaluation.Property)
		}
		if evaluation.Kind != kind {
			return fmt.Errorf("evaluations[%d] kind %q does not match catalog %q", i, evaluation.Kind, kind)
		}
	}
	for i, event := range r.Events {
		if event.Name == "" || strings.ContainsAny(event.Name, "\r\n\x00") {
			return fmt.Errorf("events[%d] has invalid name", i)
		}
	}
	for i, point := range r.Coverage {
		if point.Name == "" || strings.ContainsAny(point.Name, "\r\n\x00") {
			return fmt.Errorf("coverage[%d] has invalid name", i)
		}
	}
	for i, guidance := range r.Guidance {
		if err := guidance.Validate(); err != nil {
			return fmt.Errorf("guidance[%d]: %w", i, err)
		}
	}
	for i, pause := range r.Pauses {
		if pause.StartNS < 0 || pause.EndNS < pause.StartNS {
			return fmt.Errorf("pauses[%d] has invalid interval", i)
		}
	}
	for i, injection := range r.Faults {
		if injection.Class == "" || !validFaultClass(injection.Class) {
			return fmt.Errorf("faults[%d] has unknown class %q", i, injection.Class)
		}
		if injection.EndNS < injection.StartNS {
			return fmt.Errorf("faults[%d] has invalid interval", i)
		}
	}
	if r.FaultProfile != nil {
		if err := r.FaultProfile.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func validateProperties(properties []Property) error {
	if len(properties) > MaxWorkloadProperties {
		return fmt.Errorf("property catalog exceeds %d entries", MaxWorkloadProperties)
	}
	seen := make(map[string]string, len(properties))
	for _, property := range properties {
		if property.ID == "" || strings.TrimSpace(property.ID) != property.ID ||
			strings.ContainsAny(property.ID, "\r\n\x00") || len(property.ID) > 256 {
			return fmt.Errorf("invalid property id %q", property.ID)
		}
		if !validPropertyKind(property.Kind) {
			return fmt.Errorf("property %q has unknown kind %q", property.ID, property.Kind)
		}
		if previous, exists := seen[property.ID]; exists {
			if previous != property.Kind {
				return fmt.Errorf("property %q declared with conflicting kinds %q and %q", property.ID, previous, property.Kind)
			}
			return fmt.Errorf("duplicate property %q", property.ID)
		}
		seen[property.ID] = property.Kind
	}
	return nil
}

func validPropertyKind(kind string) bool {
	switch kind {
	case "always", "always-or-unreachable", "sometimes", "reachable", "unreachable":
		return true
	}
	return false
}

func (g GuidanceValue) Validate() error {
	if g.Name == "" || strings.ContainsAny(g.Name, "\r\n\x00") {
		return fmt.Errorf("invalid name %q", g.Name)
	}
	switch g.Kind {
	case "number":
		if math.IsNaN(g.Number) || math.IsInf(g.Number, 0) {
			return fmt.Errorf("numeric value is not finite")
		}
		if g.Direction != "higher" && g.Direction != "lower" {
			return fmt.Errorf("numeric direction %q is invalid", g.Direction)
		}
	case "bool":
		if g.Direction != "true" && g.Direction != "false" {
			return fmt.Errorf("boolean direction %q is invalid", g.Direction)
		}
	case "json":
		if len(g.JSON) == 0 || !json.Valid(g.JSON) {
			return fmt.Errorf("invalid JSON value")
		}
		if g.Direction != "change" && g.Direction != "higher" && g.Direction != "lower" {
			return fmt.Errorf("JSON direction %q is invalid", g.Direction)
		}
	default:
		return fmt.Errorf("unknown guidance kind %q", g.Kind)
	}
	return nil
}

func (d Decision) Validate() error {
	switch d.Kind {
	case InputInt:
		if d.Max < d.Min {
			return fmt.Errorf("integer range %d..%d is invalid", d.Min, d.Max)
		}
		if d.Int < d.Min || d.Int > d.Max {
			return fmt.Errorf("integer value %d is outside %d..%d", d.Int, d.Min, d.Max)
		}
		if len(d.Options) != 0 || d.MaxBytes != 0 || len(d.Bytes) != 0 || d.Choice != "" {
			return fmt.Errorf("integer decision carries another kind's fields")
		}
	case InputChoice:
		if len(d.Options) == 0 {
			return fmt.Errorf("choice has no options")
		}
		seen := make(map[string]bool, len(d.Options))
		for _, option := range d.Options {
			if option == "" || seen[option] {
				return fmt.Errorf("choice options must be nonempty and distinct")
			}
			seen[option] = true
		}
		if !seen[d.Choice] {
			return fmt.Errorf("choice %q is not in the declared options", d.Choice)
		}
		if d.Min != 0 || d.Max != 0 || d.MaxBytes != 0 || len(d.Bytes) != 0 || d.Int != 0 {
			return fmt.Errorf("choice decision carries another kind's fields")
		}
	case InputBytes:
		if d.MaxBytes < 0 || d.MaxBytes > MaxWorkloadByteLength {
			return fmt.Errorf("byte maximum %d is invalid", d.MaxBytes)
		}
		if len(d.Bytes) > d.MaxBytes {
			return fmt.Errorf("byte decision length %d exceeds maximum %d", len(d.Bytes), d.MaxBytes)
		}
		if d.Min != 0 || d.Max != 0 || len(d.Options) != 0 || d.Choice != "" || d.Int != 0 {
			return fmt.Errorf("byte decision carries another kind's fields")
		}
	default:
		return fmt.Errorf("unknown input kind %q", d.Kind)
	}
	return nil
}

// GenerateDecision makes a bounded decision for one input request.
func GenerateDecision(kind string, minimum, maximum int64, options []string, maxBytes int, rng *rand.Rand) Decision {
	switch kind {
	case InputInt:
		d := Decision{Kind: InputInt, Min: minimum, Max: maximum}
		span := uint64(maximum - minimum)
		if span == math.MaxUint64 {
			d.Int = int64(rng.Uint64())
		} else {
			d.Int = minimum + int64(rng.Uint64N(span+1))
		}
		return d
	case InputChoice:
		d := Decision{Kind: InputChoice, Options: slices.Clone(options)}
		if len(options) > 0 {
			d.Choice = options[rng.IntN(len(options))]
		}
		return d
	case InputBytes:
		d := Decision{Kind: InputBytes, MaxBytes: maxBytes}
		if maxBytes > 0 {
			n := rng.IntN(maxBytes + 1)
			d.Bytes = make([]byte, n)
			for i := range d.Bytes {
				d.Bytes[i] = byte(rng.Uint32())
			}
		}
		return d
	}
	return Decision{}
}

// MutateDecision replaces one recorded value while preserving its request type.
func MutateDecision(decision Decision, rng *rand.Rand) Decision {
	mutated := decision
	switch decision.Kind {
	case InputInt:
		span := uint64(decision.Max - decision.Min)
		if span == math.MaxUint64 {
			mutated.Int = int64(rng.Uint64())
		} else {
			mutated.Int = decision.Min + int64(rng.Uint64N(span+1))
		}
	case InputChoice:
		mutated.Choice = decision.Options[rng.IntN(len(decision.Options))]
	case InputBytes:
		mutated.Bytes = slices.Clone(decision.Bytes)
		if len(mutated.Bytes) == 0 && decision.MaxBytes > 0 {
			mutated.Bytes = make([]byte, 1)
		}
		if len(mutated.Bytes) > 0 {
			for i := range mutated.Bytes {
				mutated.Bytes[i] = byte(rng.Uint32())
			}
		}
	}
	return mutated
}

func DecisionDigest(decisions []Decision) string {
	data, _ := json.Marshal(decisions)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
