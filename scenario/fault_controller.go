package scenario

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/jalsol/everett/internal/testprotocol"
)

const faultTickInterval = 10 * time.Millisecond

type faultApplier interface {
	apply(class testprotocol.FaultClass, target string) (revert func() error, detail string, err error)
}

type activeFault struct {
	index  int
	revert func() error
}

type faultController struct {
	run     *workloadRun
	profile testprotocol.FaultProfile
	seed    int64
	digest  string
	applier faultApplier
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup

	mu         sync.Mutex
	injections []testprotocol.FaultInjection
	active     map[int]activeFault
	done       map[string]bool
	lastSlot   time.Duration
}

func newFaultController(run *workloadRun, profile *testprotocol.FaultProfile, seed int64, nodes *workloadNodes, features []string) *faultController {
	if profile == nil || len(profile.Classes) == 0 {
		return nil
	}
	return &faultController{
		run:     run,
		profile: *profile,
		seed:    seed,
		digest:  profile.Digest(),
		applier: newFaultApplier(nodes, features),
		active:  make(map[int]activeFault),
		done:    make(map[string]bool),
	}
}

func (c *faultController) start() {
	c.ctx, c.cancel = context.WithCancel(context.Background())
	c.applyPersistent()
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		ticker := time.NewTicker(faultTickInterval)
		defer ticker.Stop()
		slot := 0
		for {
			select {
			case <-c.ctx.Done():
				return
			case <-ticker.C:
				slot++
				c.tick(slot)
			}
		}
	}()
}

func (c *faultController) applyPersistent() {
	for _, class := range c.profile.Classes {
		switch class.Class {
		case testprotocol.FaultNetworkDelay, testprotocol.FaultNetworkLoss, testprotocol.FaultFilesystemSync:
		default:
			continue
		}
		for _, target := range class.Targets {
			revert, detail, err := c.applier.apply(class, target)
			if err != nil {
				c.run.setInvalid("fault %s: %v", class.Class, err)
				continue
			}
			c.mu.Lock()
			index := len(c.injections)
			c.injections = append(c.injections, testprotocol.FaultInjection{
				Version: c.profile.Version, Class: class.Class, Target: target,
				StartNS: 0, EndNS: 0, Detail: detail,
			})
			if revert != nil {
				c.active[index] = activeFault{index: index, revert: revert}
			}
			c.mu.Unlock()
		}
	}
}

func (c *faultController) tick(slot int) {
	now := time.Duration(slot) * faultTickInterval
	c.mu.Lock()
	c.lastSlot = now
	c.mu.Unlock()
	c.expire(now)
	if c.isPaused() {
		return
	}
	for index, class := range c.profile.Classes {
		switch class.Class {
		case testprotocol.FaultNetworkDelay, testprotocol.FaultNetworkLoss, testprotocol.FaultFilesystemSync:
			continue
		}
		rate := class.Rate
		if rate <= 0 {
			rate = 1
		}
		rng := c.rngFor(slot, index)
		if rng.Float64() >= rate {
			continue
		}
		if !c.profile.AllowOverlap && c.hasActiveTimed() {
			continue
		}
		if class.Class == testprotocol.FaultHook {
			c.invokeHook(class, rng, now)
			continue
		}
		target := ""
		if len(class.Targets) != 0 {
			target = class.Targets[rng.IntN(len(class.Targets))]
		}
		if c.inOutage(target) || isOneShotFault(class.Class) && c.isDone(class.Class, target) {
			continue
		}
		duration, keep := c.duration(class, rng)
		revert, detail, err := c.applier.apply(class, target)
		if err != nil {
			c.run.setInvalid("fault %s: %v", class.Class, err)
			continue
		}
		if !keep {
			revert = nil
		}
		injection := testprotocol.FaultInjection{
			Version: c.profile.Version, Class: class.Class, Target: target,
			StartNS: now.Nanoseconds(), EndNS: now.Nanoseconds(), Detail: detail,
		}
		if duration > 0 && revert != nil {
			injection.EndNS = (now + duration).Nanoseconds()
		}
		c.mu.Lock()
		index := len(c.injections)
		c.injections = append(c.injections, injection)
		if isOneShotFault(class.Class) {
			c.done[class.Class+"@"+target] = true
		}
		if duration > 0 && revert != nil {
			c.active[index] = activeFault{index: index, revert: revert}
		}
		c.mu.Unlock()
	}
}

func (c *faultController) duration(class testprotocol.FaultClass, rng *rand.Rand) (time.Duration, bool) {
	switch class.Class {
	case testprotocol.FaultNodeCrashRestart, testprotocol.FaultFilesystemCrashRestart, testprotocol.FaultNetworkPartition, testprotocol.FaultFilesystemReadOnly:
		minimum, maximum := class.MinDurationNS, class.MaxDurationNS
		if maximum == 0 {
			minimum, maximum = int64(20*time.Millisecond), int64(20*time.Millisecond)
		}
		span := maximum - minimum
		if span > 0 {
			minimum += rng.Int64N(span + 1)
		}
		return time.Duration(minimum), true
	default:
		return 0, false
	}
}

func (c *faultController) invokeHook(class testprotocol.FaultClass, rng *rand.Rand, now time.Duration) {
	hooks := c.run.activeHooks()
	if len(hooks) == 0 {
		return
	}
	hook := hooks[rng.IntN(len(hooks))]
	err := callFaultHook(hook)
	detail := "ok"
	if err != nil {
		detail = err.Error()
		c.run.setInvalid("fault hook %q failed: %v", hook.Name, err)
	}
	c.mu.Lock()
	c.injections = append(c.injections, testprotocol.FaultInjection{
		Version: c.profile.Version, Class: class.Class, Target: hook.Name,
		StartNS: now.Nanoseconds(), EndNS: now.Nanoseconds(), Detail: detail,
	})
	c.mu.Unlock()
}

func callFaultHook(hook faultHook) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return hook.Run()
}

func (c *faultController) expire(now time.Duration) {
	c.finishActive(now, false)
}

// Run callbacks outside the controller lock. Lifecycle events take the run
// lock, which PauseFaults holds while reading active faults.
func (c *faultController) finishActive(now time.Duration, stopping bool) {
	c.mu.Lock()
	var due []int
	for i := range c.active {
		f := c.injections[i]
		if stopping || (f.EndNS > f.StartNS && f.EndNS <= now.Nanoseconds()) {
			due = append(due, i)
		}
	}
	c.mu.Unlock()
	slices.Sort(due)
	for _, i := range due {
		c.mu.Lock()
		f, active := c.injections[i], c.active[i]
		delete(c.active, i)
		if stopping || testprotocol.IsPairedCrash(f.Class) {
			c.injections[i].EndNS = now.Nanoseconds()
		}
		c.mu.Unlock()
		if stopping && testprotocol.IsPairedCrash(f.Class) {
			c.run.setInvalid("workload ended before restart of %s", f.Target)
		} else if active.revert != nil {
			if err := active.revert(); err != nil {
				c.run.setInvalid("revert fault %s on %s: %v", f.Class, f.Target, err)
			}
		}
	}
}

func isOneShotFault(class string) bool {
	switch class {
	case testprotocol.FaultNodeCrashRestart, testprotocol.FaultFilesystemCrashRestart, testprotocol.FaultNodeStop, testprotocol.FaultNodeCrash, testprotocol.FaultNodeRestart, testprotocol.FaultFilesystemCrash:
		return true
	}
	return false
}

func (c *faultController) inOutage(target string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.active {
		f := c.injections[i]
		if f.Target == target && testprotocol.IsPairedCrash(f.Class) {
			return true
		}
	}
	return false
}

func (c *faultController) isDone(class, target string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.done[class+"@"+target]
}

func (c *faultController) hasActiveTimed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.active) != 0
}

func (c *faultController) isPaused() bool {
	c.run.mu.Lock()
	defer c.run.mu.Unlock()
	return c.run.paused
}

func (c *faultController) activeNames() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	var names []string
	for index := range c.active {
		injection := c.injections[index]
		names = append(names, injection.Class+"@"+injection.Target)
	}
	slices.Sort(names)
	return names
}

func (c *faultController) faults() []testprotocol.FaultInjection {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.injections)
}

func (c *faultController) stop() {
	if c.cancel != nil {
		c.cancel()
	}
	c.wg.Wait()
	c.finishActive(c.lastSlot, true)
}

func (c *faultController) rngFor(slot, class int) *rand.Rand {
	key := fmt.Sprintf("%s:%d:%d", c.digest, slot, class)
	sum := sha256.Sum256([]byte(key))
	seed2 := binary.BigEndian.Uint64(sum[:8])
	return rand.New(rand.NewPCG(uint64(c.seed), seed2))
}
