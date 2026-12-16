//go:build !sim

package replay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"sort"
	"strings"
	"time"
)

const repoPreparationWallLimit = 5 * time.Minute

type RepositoryRequest struct {
	Pattern      string
	Runs         int
	WallTime     time.Duration
	Seeds        []int64
	CampaignSeed uint64
	Output       string
	Policy       Policy
	DiscoverOnly bool
	Progress     io.Writer
}

type repoCaseParent struct {
	data  RepoCaseData
	score int
}

type repoTargetState struct {
	target       RepoTarget
	reportIndex  int
	attempts     int
	seeds        []int64
	status       string
	reason       string
	routes       map[string]*RepoRouteReport
	corpus       []repoCaseParent
	seen         map[string]bool
	confirmed    bool
	workerFailed bool
}

type repoCampaign struct {
	ctx          context.Context
	request      RepositoryRequest
	report       *RepoCampaignReport
	workspace    *repoWorkspace
	inventory    RepoInventory
	states       []*repoTargetState
	workers      map[string]*repoWorker
	workerErrors map[string]string
	findings     []FindingReport
	findingDir   string
	runs         int
	runsLeft     int
	started      time.Time
	deadline     time.Time
	stop         string
	err          error
}

func RunRepository(ctx context.Context, request RepositoryRequest) (Summary, error) {
	started := time.Now()
	if strings.TrimSpace(request.Pattern) == "" {
		return Summary{}, errors.New("repository exploration requires a Go package pattern")
	}
	if request.DiscoverOnly {
		inventory, err := DiscoverRepository(ctx, request.Pattern)
		if err != nil {
			return Summary{}, err
		}
		report := repoDiscoveryReport(inventory, request)
		summary := NewSummary("discover", 0, "")
		summary.Repository = &report
		return summary, nil
	}
	if request.Runs < 1 || request.WallTime <= 0 || len(request.Seeds) == 0 {
		return Summary{}, errors.New("repository fuzzing requires positive run and wall budgets and a simulation seed")
	}
	if request.Policy == "" {
		request.Policy = Guided
	}
	if request.Output == "" {
		request.Output = ".gosim/findings"
	}
	prepareCtx, cancelPrepare := context.WithTimeout(ctx, repoPreparationWallLimit)
	defer cancelPrepare()
	discoveryStart := time.Now()
	inventory, err := DiscoverRepository(prepareCtx, request.Pattern)
	if err != nil {
		return Summary{}, err
	}
	report := repoDiscoveryReport(inventory, request)
	report.DiscoverOnly = false
	report.DiscoveryNS = time.Since(discoveryStart).Nanoseconds()
	repoProgress(request, "discovered %d packages and %d targets in %s",
		len(inventory.Packages), len(inventory.Targets), time.Since(discoveryStart).Round(time.Millisecond))
	if len(inventory.Targets) == 0 {
		report.Stop = "no-targets"
		report.ElapsedNS = time.Since(started).Nanoseconds()
		summary := NewSummary("fuzz", 2, "no repository targets were discovered")
		summary.Repository = &report
		return summary, nil
	}
	repoProgress(request, "preparing module copy")
	preparationStart := time.Now()
	workspace, err := prepareRepoWorkspace(prepareCtx, inventory, inventory.Targets, request.Output)
	if err != nil {
		report.PreparationNS = time.Since(preparationStart).Nanoseconds()
		report.Stop = "preparation-failed"
		reason := "prepare repository copy: " + err.Error()
		if prepareCtx.Err() != nil && ctx.Err() == nil {
			report.Stop = "preparation-time-limit"
			reason = fmt.Sprintf("preparation time limit reached after %s", repoPreparationWallLimit)
		}
		markTargetsUnattempted(&report, reason)
		report.ElapsedNS = time.Since(started).Nanoseconds()
		summary := NewSummary("fuzz", 2, reason)
		summary.Repository = &report
		return summary, nil
	}
	defer workspace.close()
	if prepareCtx.Err() != nil {
		report.PreparationNS = time.Since(preparationStart).Nanoseconds()
		report.Stop = "preparation-time-limit"
		reason := fmt.Sprintf("preparation time limit reached after %s", repoPreparationWallLimit)
		markTargetsUnattempted(&report, reason)
		report.ElapsedNS = time.Since(started).Nanoseconds()
		summary := NewSummary("fuzz", 2, reason)
		summary.Repository = &report
		return summary, nil
	}
	campaign := &repoCampaign{
		request: request, report: &report, workspace: workspace, inventory: inventory,
		workers: make(map[string]*repoWorker), workerErrors: make(map[string]string),
		runsLeft: request.Runs, started: started,
	}
	campaign.prepareWorkers(prepareCtx)
	report.PreparationNS = time.Since(preparationStart).Nanoseconds()
	if prepareCtx.Err() != nil {
		report.Stop = "preparation-time-limit"
		reason := fmt.Sprintf("preparation time limit reached after %s", repoPreparationWallLimit)
		markTargetsUnattempted(&report, reason)
		report.ElapsedNS = time.Since(started).Nanoseconds()
		summary := NewSummary("fuzz", 2, reason)
		summary.Repository = &report
		return summary, nil
	}
	runCtx, cancel := context.WithTimeout(ctx, request.WallTime)
	defer cancel()
	campaign.ctx = runCtx
	campaign.deadline = time.Now().Add(request.WallTime)
	repoProgress(request, "exploring %d targets with %d runs and %s wall time",
		len(inventory.Targets), request.Runs, request.WallTime)
	campaign.setupStates()
	campaign.start()
	campaign.finish()
	summary := campaign.summary()
	return summary, campaign.err
}

func repoProgress(request RepositoryRequest, format string, args ...any) {
	if request.Progress == nil {
		return
	}
	_, _ = fmt.Fprintf(request.Progress, "everett: "+format+"\n", args...)
}

func repoDiscoveryReport(inventory RepoInventory, request RepositoryRequest) RepoCampaignReport {
	report := RepoCampaignReport{
		Pattern: inventory.Pattern, ModulePath: inventory.ModulePath, Generator: repoGeneratorVersion,
		CampaignSeed: request.CampaignSeed, Seeds: append([]int64(nil), request.Seeds...),
		Budget: request.Runs, DiscoverOnly: request.DiscoverOnly,
		Gaps: append([]RepoGap(nil), inventory.Gaps...),
	}
	for _, target := range inventory.Targets {
		targetReport := RepoTargetReport{
			ID: target.ID, Origin: target.Origin, Package: target.Package, Name: target.Name,
			Status: "discovered",
		}
		for _, route := range target.Routes {
			packagePath := route.Package
			if packagePath == "" {
				packagePath = target.Package
			}
			routeReport := RepoRouteReport{
				Route: route.Pattern, Method: route.Method, Path: route.Path,
				Package: packagePath, Target: target.ID,
			}
			targetReport.Routes = append(targetReport.Routes, routeReport)
			report.Routes = append(report.Routes, routeReport)
		}
		report.Targets = append(report.Targets, targetReport)
	}
	return report
}

func markTargetsUnattempted(report *RepoCampaignReport, reason string) {
	for index := range report.Targets {
		if report.Targets[index].Status == "discovered" || report.Targets[index].Status == "pending" || report.Targets[index].Status == "" {
			report.Targets[index].Status = "unattempted"
			report.Targets[index].Reason = reason
		}
	}
}

func (c *repoCampaign) setupStates() {
	for index := range c.report.Targets {
		c.report.Targets[index].Status = "pending"
	}
	for index, target := range c.inventory.Targets {
		state := &repoTargetState{
			target: target, reportIndex: index, status: "pending",
			routes: make(map[string]*RepoRouteReport), seen: make(map[string]bool),
		}
		for _, route := range target.Routes {
			packagePath := route.Package
			if packagePath == "" {
				packagePath = target.Package
			}
			report := &RepoRouteReport{
				Route: route.Pattern, Method: route.Method, Path: route.Path,
				Package: packagePath, Target: target.ID,
			}
			state.routes[route.Pattern] = report
		}
		c.states = append(c.states, state)
	}
}

func (c *repoCampaign) prepareWorkers(ctx context.Context) {
	packageSet := make(map[string]bool)
	for _, target := range c.inventory.Targets {
		packageSet[target.Package] = true
	}
	packages := make([]string, 0, len(packageSet))
	for packagePath := range packageSet {
		packages = append(packages, packagePath)
	}
	sort.Strings(packages)
	for index, packagePath := range packages {
		if ctx.Err() != nil {
			return
		}
		repoProgress(c.request, "building worker for %s (%d/%d)", packagePath, index+1, len(packages))
		worker, err := prepareRepoWorker(ctx, c.workspace, packagePath)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			c.workerErrors[packagePath] = "build failed: " + err.Error()
			continue
		}
		c.workers[packagePath] = worker
	}
}

func (c *repoCampaign) start() {
	groups := make([][]*repoTargetState, 3)
	for _, state := range c.states {
		switch state.target.Origin {
		case RepoApplication:
			groups[0] = append(groups[0], state)
		case RepoTest:
			groups[1] = append(groups[1], state)
		case RepoComponent:
			groups[2] = append(groups[2], state)
		}
	}
	cursors := make([]int, len(groups))
	for {
		if c.runsLeft <= 0 {
			c.stop = "run-limit"
			return
		}
		if c.ctx.Err() != nil {
			c.stop = "wall-time-limit"
			return
		}
		progressed := false
		for groupIndex, group := range groups {
			if len(group) == 0 {
				continue
			}
			tried := 0
			for tried < len(group) {
				state := group[cursors[groupIndex]%len(group)]
				cursors[groupIndex]++
				tried++
				if !c.canRun(state) {
					continue
				}
				if c.ctx.Err() != nil || c.runsLeft <= 0 {
					break
				}
				c.runTargetAttempt(state)
				progressed = true
				break
			}
			if c.ctx.Err() != nil || c.runsLeft <= 0 || c.err != nil {
				break
			}
		}
		if !progressed {
			c.stop = "targets-exhausted"
			return
		}
	}
}

func (c *repoCampaign) canRun(state *repoTargetState) bool {
	if state.confirmed || state.workerFailed {
		return false
	}
	return state.status == "pending" || state.status == "completed"
}

func (c *repoCampaign) runTargetAttempt(state *repoTargetState) {
	worker, ok := c.workerFor(state)
	if !ok {
		return
	}
	seed := c.request.Seeds[state.attempts%len(c.request.Seeds)]
	caseData := c.nextCase(state, seed)
	c.runsLeft--
	c.runs++
	state.attempts++
	state.seeds = append(state.seeds, seed)
	timeout := c.runTimeout()
	if timeout <= 0 {
		state.status = "incomplete"
		state.reason = "wall time limit reached before the attempt"
		c.addGap(RepoGap{Origin: state.target.Origin, Package: state.target.Package, Target: state.target.ID, Reason: state.reason})
		return
	}
	attempt := executeRepoAttempt(c.ctx, worker, state.target, caseData, timeout)
	c.updateRoutes(state, attempt)
	score := 0
	for _, event := range attempt.Events {
		if event.Kind != "entry" || event.Route == "" {
			continue
		}
		if !state.seen[event.Route] {
			state.seen[event.Route] = true
			score++
		}
	}
	score += len(attempt.Failures)
	state.corpus = append(state.corpus, repoCaseParent{data: caseData, score: score})
	switch attempt.Status {
	case "completed":
		state.status = "completed"
	case "blocked", "incomplete", "skipped":
		state.status = attempt.Status
		state.reason = attempt.Reason
		c.addGap(RepoGap{
			Origin: state.target.Origin, Package: state.target.Package, Target: state.target.ID,
			Reason: attempt.Reason,
		})
	default:
		state.status = "incomplete"
		state.reason = "unrecognized attempt status " + attempt.Status
	}
	if len(attempt.Failures) > 0 {
		c.confirmFailures(state, worker, caseData, attempt)
	}
}

func (c *repoCampaign) workerFor(state *repoTargetState) (*repoWorker, bool) {
	packagePath := state.target.Package
	if worker, ok := c.workers[packagePath]; ok && worker != nil {
		return worker, true
	}
	if message, bad := c.workerErrors[packagePath]; bad {
		state.workerFailed = true
		state.status = "blocked"
		state.reason = message
		c.addGap(RepoGap{Origin: state.target.Origin, Package: packagePath, Target: state.target.ID, Reason: message})
		return nil, false
	}
	worker, err := prepareRepoWorker(c.ctx, c.workspace, packagePath)
	if err != nil {
		message := "build failed: " + err.Error()
		c.workerErrors[packagePath] = message
		state.workerFailed = true
		state.status = "blocked"
		state.reason = message
		c.addGap(RepoGap{Origin: state.target.Origin, Package: packagePath, Target: state.target.ID, Reason: message})
		return nil, false
	}
	c.workers[packagePath] = worker
	return worker, true
}

func (c *repoCampaign) nextCase(state *repoTargetState, seed int64) RepoCaseData {
	attemptIndex := state.attempts
	if len(state.corpus) > 0 && attemptIndex > 0 && attemptIndex%4 != 0 {
		rng := rand.New(rand.NewPCG(repoTargetSeed(c.request.CampaignSeed, state.target.ID, attemptIndex), uint64(seed+1)))
		parentIndex := 0
		if c.request.Policy == Uniform {
			parentIndex = rng.IntN(len(state.corpus))
		} else {
			for index := range state.corpus {
				if state.corpus[index].score > state.corpus[parentIndex].score {
					parentIndex = index
				}
			}
			if attemptIndex%5 == 0 {
				parentIndex = rng.IntN(len(state.corpus))
			}
		}
		parent := state.corpus[parentIndex]
		mutated := mutateRepoCase(parent.data, rng, state.target)
		mutated.Seed = seed
		return mutated
	}
	return generateRepoCase(state.target, c.request.CampaignSeed, attemptIndex, seed)
}

func (c *repoCampaign) runTimeout() time.Duration {
	timeout := repoRunWallLimit
	if !c.deadline.IsZero() {
		remaining := time.Until(c.deadline)
		if remaining <= 0 {
			return 0
		}
		if remaining < timeout {
			timeout = remaining
		}
	}
	return timeout
}

func (c *repoCampaign) updateRoutes(state *repoTargetState, attempt repoAttemptResult) {
	if len(state.routes) == 0 {
		return
	}
	for _, request := range attempt.Requests {
		if request.Skipped {
			continue
		}
		for _, route := range state.target.Routes {
			if route.Method != "" && request.Method != route.Method {
				continue
			}
			if repoPathMatchesPattern(route.Path, request.Path) {
				state.routes[route.Pattern].Attempted++
			}
		}
	}
	for _, event := range attempt.Events {
		if event.Kind != "entry" {
			continue
		}
		if route, ok := state.routes[event.Route]; ok {
			route.Reached++
		}
	}
}

func (c *repoCampaign) confirmFailures(state *repoTargetState, worker *repoWorker, caseData RepoCaseData, discovery repoAttemptResult) {
	if c.err != nil {
		return
	}
	var confirmations []repoAttemptResult
	diagnostic := ""
	if c.runsLeft < 2 {
		diagnostic = "confirmation budget exhausted"
	} else {
		for attempt := 0; attempt < 2; attempt++ {
			if c.runsLeft <= 0 || c.ctx.Err() != nil {
				diagnostic = "confirmation budget exhausted"
				break
			}
			c.runsLeft--
			c.runs++
			timeout := c.runTimeout()
			if timeout <= 0 {
				diagnostic = "confirmation budget exhausted"
				break
			}
			confirmation := executeRepoAttempt(c.ctx, worker, state.target, caseData, timeout)
			confirmations = append(confirmations, confirmation)
			if confirmation.Status != "completed" {
				diagnostic = "confirmation rerun did not complete: " + confirmation.Reason
				break
			}
		}
	}
	for _, failure := range discovery.Failures {
		candidateDiagnostic := diagnostic
		confirmed := candidateDiagnostic == "" && len(confirmations) == 2
		if confirmed {
			for _, confirmation := range confirmations {
				if !containsRepoFailure(confirmation.Failures, failure) {
					confirmed = false
					candidateDiagnostic = "confirmation reruns diverged"
					break
				}
			}
		}
		discoveryArtifact := repoArtifactFor(state.target, caseData, c.workspace, worker, discovery, &failure)
		var replayArtifacts []Artifact
		for index := range confirmations {
			replayArtifacts = append(replayArtifacts, repoArtifactFor(state.target, caseData, c.workspace, worker, confirmations[index], &failure))
		}
		finding := RepoFinding{
			Origin: failure.Origin, Target: failure.Target, FailureClass: failure.Class,
			Signature: ViolationSignature{Property: failure.Class, Detail: failure.Detail},
			Discovery: discoveryArtifact, Replays: replayArtifacts,
			Confirmed: confirmed, Diagnostic: candidateDiagnostic,
		}
		if c.findingDir == "" {
			directory, err := findingDirectory(c.request.Output)
			if err != nil {
				c.err = err
				return
			}
			c.findingDir = directory
		}
		report, err := saveRepoFinding(finding, c.findingDir, len(c.findings)+1)
		if err != nil {
			c.err = err
			return
		}
		c.findings = append(c.findings, report)
		if confirmed {
			state.confirmed = true
			state.status = "completed"
			state.reason = "confirmed finding retained"
		} else {
			if candidateDiagnostic == "" {
				candidateDiagnostic = "confirmation reruns diverged"
			}
			state.status = "incomplete"
			state.reason = candidateDiagnostic
			c.addGap(RepoGap{
				Origin: state.target.Origin, Package: state.target.Package, Target: state.target.ID,
				Reason: candidateDiagnostic,
			})
		}
	}
}

func (c *repoCampaign) addGap(gap RepoGap) {
	c.report.Gaps = append(c.report.Gaps, gap)
}

func (c *repoCampaign) runTimeoutExpired() bool {
	return c.ctx.Err() != nil || (!c.deadline.IsZero() && time.Now().After(c.deadline))
}

func (c *repoCampaign) finish() {
	if c.stop == "" {
		if c.runsLeft <= 0 {
			c.stop = "run-limit"
		} else if c.runTimeoutExpired() {
			c.stop = "wall-time-limit"
		} else {
			c.stop = "targets-exhausted"
		}
	}
	c.report.Stop = c.stop
	for _, state := range c.states {
		record := &c.report.Targets[state.reportIndex]
		record.Attempts = state.attempts
		record.Seeds = append([]int64(nil), state.seeds...)
		record.Status = state.status
		record.Reason = state.reason
		if state.status == "pending" {
			record.Status = "unattempted"
			if c.stop == "wall-time-limit" {
				record.Reason = "wall time limit reached before the target was attempted"
			} else {
				record.Reason = "run budget exhausted before the target was attempted"
			}
			c.addGap(RepoGap{
				Origin: state.target.Origin, Package: state.target.Package, Target: state.target.ID,
				Reason: record.Reason,
			})
		}
		if len(state.routes) > 0 {
			keys := make([]string, 0, len(state.routes))
			for key := range state.routes {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			record.Routes = nil
			for _, key := range keys {
				route := *state.routes[key]
				record.Routes = append(record.Routes, route)
			}
		}
	}
	c.report.Routes = nil
	for _, record := range c.report.Targets {
		c.report.Routes = append(c.report.Routes, record.Routes...)
	}
	c.report.Runs = c.runs
	c.report.Budget = c.request.Runs
	c.report.ElapsedNS = time.Since(c.started).Nanoseconds()
	c.report.CampaignNS = c.report.ElapsedNS - c.report.DiscoveryNS - c.report.PreparationNS
}

func (c *repoCampaign) summary() Summary {
	code := 0
	reason := ""
	confirmed := false
	for _, finding := range c.findings {
		if finding.Confirmed {
			confirmed = true
		}
	}
	incomplete := false
	for _, target := range c.report.Targets {
		switch target.Status {
		case "blocked", "incomplete", "unattempted":
			incomplete = true
		}
	}
	switch {
	case confirmed:
		code, reason = 1, ""
	case c.runs == 0:
		code, reason = 2, "no repository target was attempted"
	case incomplete:
		code, reason = 2, "repository campaign incomplete"
	}
	summary := NewSummary("fuzz", code, reason)
	summary.Repository = c.report
	summary.Findings = c.findings
	return summary
}

func repoPathMatchesPattern(pattern, path string) bool {
	pattern = strings.TrimPrefix(pattern, "/")
	path = strings.TrimPrefix(path, "/")
	patternSegments := strings.Split(pattern, "/")
	pathSegments := strings.Split(path, "/")
	for index, segment := range patternSegments {
		if segment == "{$}" {
			return index == len(pathSegments)-1
		}
		if strings.HasPrefix(segment, "{") && strings.HasSuffix(segment, "}") {
			if strings.HasSuffix(segment, "...}") {
				return index < len(pathSegments)
			}
			if index >= len(pathSegments) || pathSegments[index] == "" {
				return false
			}
			continue
		}
		if index >= len(pathSegments) || segment != pathSegments[index] {
			return false
		}
	}
	return len(patternSegments) == len(pathSegments)
}

// repoRequestPattern is retained for tests that inspect the request shape.
func repoRequestPattern(request RepositoryRequest) RepositoryRequest {
	request.Pattern = strings.TrimSpace(request.Pattern)
	if request.Policy == "" {
		request.Policy = Guided
	}
	if request.Output == "" {
		request.Output = ".gosim/findings"
	}
	return request
}
