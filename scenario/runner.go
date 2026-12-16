// Package scenario coordinates application actions at declared test boundaries.
package scenario

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ID identifies an operation within a machine epoch.
type ID struct {
	Machine string
	Epoch   uint64
	Number  uint64
}

// Action declares work and an optional availability predicate. The predicate
// must be safe to call concurrently with previously started actions.
type Action struct {
	Available func(argument string) bool
	Run       func(ctx context.Context, op *Operation, argument string) error
}

type Runner struct {
	mu         sync.Mutex
	actions    map[string]Action
	machine    string
	epoch      uint64
	next       uint64
	holds      bool
	trace      []Event
	started    time.Time
	now        func() time.Time
	active     map[ID]*Operation
	closed     bool
	restarting bool
	waitLimit  time.Duration
}

func New(machine string) *Runner {
	return &Runner{actions: make(map[string]Action), machine: machine, epoch: 1, started: time.Now(), now: time.Now, active: make(map[ID]*Operation), waitLimit: time.Second}
}

func (r *Runner) Register(name string, action Action) error {
	if name == "" || action.Run == nil {
		return errors.New("action requires a name and implementation")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.actions[name]; exists {
		return fmt.Errorf("action %q already registered", name)
	}
	r.actions[name] = action
	return nil
}

// Operation exposes identity to work and holds the lifecycle observed by the runner.
type Operation struct {
	ctx            context.Context
	changed        chan struct{}
	milestones     map[string][]milestone
	id             ID
	runner         *Runner
	cancel         context.CancelFunc
	done           chan struct{}
	returned       chan struct{}
	result         Result
	last, terminal uint64
}

func (op *Operation) ID() ID { return op.id }

// Result distinguishes a cancellation request from the action's terminal error.
type Result struct {
	CancelRequested bool
	Interrupted     bool
	Err             error
}

// Start registers the operation before launching its action.
func (r *Runner) Start(name, argument string) (*Operation, error) {
	r.mu.Lock()
	action, found := r.actions[name]
	r.mu.Unlock()
	if !found {
		return nil, fmt.Errorf("unknown action %q", name)
	}
	if action.Available != nil && !action.Available(argument) {
		return nil, fmt.Errorf("action %q is unavailable", name)
	}
	ctx, cancel := context.WithCancel(context.Background())
	r.mu.Lock()
	if r.closed || r.restarting {
		r.mu.Unlock()
		cancel()
		return nil, errors.New("scenario is closed or restarting")
	}
	r.next++
	op := &Operation{id: ID{r.machine, r.epoch, r.next}, runner: r, ctx: ctx, cancel: cancel, done: make(chan struct{}), returned: make(chan struct{}), changed: make(chan struct{}), milestones: make(map[string][]milestone)}
	op.last = r.record(Event{Kind: "start", Occurrence: Occurrence{Operation: op.id, Name: name}}).Sequence
	r.active[op.id] = op
	r.mu.Unlock()
	go func() {
		defer cancel()
		err := action.Run(ctx, op, argument)
		r.mu.Lock()
		if !op.result.Interrupted {
			op.result.Err = err
			r.finish(op, "complete")
		}
		delete(r.active, op.id)
		close(op.returned)
		r.mu.Unlock()
	}()
	return op, nil
}

func (r *Runner) Cancel(op *Operation) error {
	if op == nil || op.runner != r {
		return errors.New("unknown operation")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case <-op.done:
		return errors.New("operation already terminated")
	default:
		op.result.CancelRequested = true
		r.record(Event{Kind: "cancel", Occurrence: Occurrence{Operation: op.id}, Predecessors: []uint64{op.last}})
		op.cancel()
		return nil
	}
}

func (r *Runner) Join(ctx context.Context, op *Operation) (Result, error) {
	if op == nil || op.runner != r {
		return Result{}, errors.New("unknown operation")
	}
	ctx, cancel := r.waitContext(ctx)
	defer cancel()
	for {
		r.mu.Lock()
		select {
		case <-op.done:
			result := op.result
			r.record(Event{Kind: "join", Occurrence: Occurrence{Operation: op.id}, Predecessors: []uint64{op.terminal}})
			r.mu.Unlock()
			return result, nil
		default:
		}
		hold, blocked := op.blockingHold()
		changed := op.changed
		r.mu.Unlock()
		if blocked {
			return Result{}, fmt.Errorf("%w: join requires releasing %+v", ErrDeadlock, hold)
		}
		select {
		case <-op.done:
		case <-changed:
		case <-ctx.Done():
			return Result{}, waitError(ctx.Err())
		}
	}
}
