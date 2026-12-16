//go:build !sim

package replay

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type repoFailure struct {
	Origin    string `json:"origin"`
	Target    string `json:"target"`
	Class     string `json:"class"`
	Signature string `json:"signature"`
	Detail    string `json:"detail,omitempty"`
	Frame     string `json:"frame,omitempty"`
}

type repoAttemptResult struct {
	Target         RepoTarget
	Case           RepoCaseData
	Outcome        repoRunOutcome
	Response       *RepoWorkerResponse
	Status         string
	Reason         string
	Failures       []repoFailure
	Startup        string
	StartupError   string
	Requests       []RepoRequestResult
	Events         []RepoEvent
	BuildDigest    string
	ReplayRevision string
}

var repoHexPattern = regexp.MustCompile(`0x[0-9a-fA-F]+`)

func executeRepoAttempt(ctx context.Context, worker *repoWorker, target RepoTarget, caseData RepoCaseData, timeout time.Duration) repoAttemptResult {
	var outcome repoRunOutcome
	var response *RepoWorkerResponse
	var frameErr error
	if target.Origin == RepoTest {
		outcome = worker.runTest(ctx, target.Name, caseData.Seed, nil, timeout)
	} else {
		request := RepoWorkerRequest{Version: repoWorkerProtocol, Kind: caseData.Kind, Seed: caseData.Seed}
		request.HTTP = caseData.HTTP
		request.Call = caseData.Call
		env, err := repoRequestEnv(request)
		if err != nil {
			return repoAttemptResult{
				Target: target, Case: caseData, Status: "incomplete",
				Reason: "harness request: " + err.Error(),
			}
		}
		outcome = worker.runTest(ctx, repoHarnessTestName, caseData.Seed, env, timeout)
		responseValue, err := repoFrame(outcome.Log)
		if err == nil {
			response = &responseValue
		} else {
			frameErr = err
		}
	}
	return classifyRepoAttempt(target, caseData, outcome, response, frameErr)
}

func classifyRepoAttempt(target RepoTarget, caseData RepoCaseData, outcome repoRunOutcome, response *RepoWorkerResponse, frameErr error) repoAttemptResult {
	result := repoAttemptResult{
		Target: target, Case: caseData, Outcome: outcome, Response: response,
		Status: "completed", BuildDigest: outcome.BuildDigest, ReplayRevision: outcome.ReplayRevision,
	}
	if outcome.TimedOut {
		result.Status = "incomplete"
		result.Reason = "worker timed out"
		return result
	}
	if target.Origin == RepoTest {
		return classifyRepoTestAttempt(result)
	}
	if response != nil && response.Invalid != "" {
		result.Status = "incomplete"
		result.Reason = "harness error: " + response.Invalid
		return result
	}
	if response != nil {
		if response.Kind != caseData.Kind || response.Seed != caseData.Seed {
			result.Status = "incomplete"
			result.Reason = "harness response identity mismatch"
			return result
		}
	}
	if response == nil {
		if class, signature, detail, ok := repoRuntimeDiagnostic(
			outcome.Stderr + "\n" + string(outcome.Log) + "\n" + outcome.Err); ok &&
			(outcome.Failed || outcome.WorkerLost || outcome.ProcessError != "" || outcome.Err != "") {
			result.Status = "completed"
			result.Failures = append(result.Failures, repoFailure{
				Origin: target.Origin, Target: target.ID, Class: class, Signature: signature, Detail: detail,
			})
			return result
		}
		if outcome.WorkerLost || outcome.ProcessError != "" {
			result.Status = "incomplete"
			result.Reason = "unexplained worker loss: " + outcome.ProcessError
			return result
		}
		if outcome.Failed || outcome.Err != "" {
			result.Status = "incomplete"
			message := outcome.Err
			if message == "" {
				message = "worker test failed without a response frame"
			}
			if frameErr != nil {
				message += ": " + frameErr.Error()
			}
			result.Reason = "harness error: " + message
			return result
		}
		result.Status = "incomplete"
		result.Reason = "missing repository response frame"
		if frameErr != nil {
			result.Reason += ": " + frameErr.Error()
		}
		return result
	}
	switch target.Origin {
	case RepoApplication:
		return classifyRepoHTTP(result)
	case RepoComponent:
		return classifyRepoComponent(result)
	}
	return result
}

func classifyRepoTestAttempt(result repoAttemptResult) repoAttemptResult {
	outcome := result.Outcome
	if outcome.Failed {
		if class, signature, detail, ok := repoRuntimeDiagnostic(outcome.Stderr + "\n" + string(outcome.Log) + "\n" + outcome.Err); ok {
			result.Status = "completed"
			result.Failures = append(result.Failures, repoFailure{
				Origin: RepoTest, Target: result.Target.ID, Class: class, Signature: signature, Detail: detail,
			})
			return result
		}
		result.Status = "completed"
		signature := repoTestFailureSignature(outcome.Log, result.Target.Name, outcome.Err)
		result.Failures = append(result.Failures, repoFailure{
			Origin: RepoTest, Target: result.Target.ID, Class: "test-failure",
			Signature: signature, Detail: signature,
		})
		return result
	}
	if outcome.WorkerLost || outcome.ProcessError != "" {
		result.Status = "incomplete"
		result.Reason = "unexplained worker loss: " + outcome.ProcessError
		return result
	}
	if outcome.Err != "" {
		result.Status = "incomplete"
		result.Reason = "test worker error: " + outcome.Err
		return result
	}
	if repoTestSkipped(outcome.Log, result.Target.Name) {
		result.Status = "skipped"
		result.Reason = "test reported a skip"
		return result
	}
	return result
}

func classifyRepoHTTP(result repoAttemptResult) repoAttemptResult {
	httpResult := result.Response.HTTP
	if httpResult == nil {
		result.Status = "incomplete"
		result.Reason = "harness response has no HTTP evidence"
		return result
	}
	result.Startup = httpResult.Startup
	result.StartupError = httpResult.Error
	result.Requests = httpResult.Requests
	result.Events = httpResult.Events
	switch httpResult.Startup {
	case "ready":
	case "timeout":
		result.Status = "blocked"
		result.Reason = "application startup timed out before listening"
		return result
	case "exit":
		result.Status = "blocked"
		result.Reason = "application exited before listening"
		if httpResult.Error != "" {
			result.Reason += ": " + httpResult.Error
		}
		return result
	case "listen-error":
		result.Status = "blocked"
		result.Reason = "application listener failed"
		if httpResult.Error != "" {
			result.Reason += ": " + httpResult.Error
		}
		return result
	case "harness-error":
		result.Status = "incomplete"
		result.Reason = "harness error: " + httpResult.Error
		return result
	default:
		result.Status = "incomplete"
		result.Reason = "application startup did not complete: " + httpResult.Startup
		return result
	}
	seen := make(map[string]bool)
	for _, event := range httpResult.Events {
		if event.Kind != "panic" {
			continue
		}
		signature := event.Route + "|" + normalizeRepoText(event.Value)
		if seen[signature] {
			continue
		}
		seen[signature] = true
		result.Failures = append(result.Failures, repoFailure{
			Origin: RepoApplication, Target: result.Target.ID, Class: "panic",
			Signature: signature, Detail: fmt.Sprintf("handler panic on %s: %s", event.Route, event.Value),
		})
	}
	if len(result.Failures) == 0 {
		if class, signature, detail, ok := repoRuntimeDiagnostic(
			result.Outcome.Stderr + "\n" + string(result.Outcome.Log) + "\n" + result.Outcome.Err); ok &&
			(result.Outcome.Failed || result.Outcome.WorkerLost || result.Outcome.ProcessError != "" || result.Outcome.Err != "") {
			result.Failures = append(result.Failures, repoFailure{
				Origin: RepoApplication, Target: result.Target.ID, Class: class, Signature: signature, Detail: detail,
			})
		}
	}
	return result
}

func classifyRepoComponent(result repoAttemptResult) repoAttemptResult {
	if len(result.Response.Calls) == 0 {
		result.Status = "incomplete"
		result.Reason = "harness response has no call evidence"
		return result
	}
	for _, call := range result.Response.Calls {
		if call.Invalid != "" {
			result.Status = "incomplete"
			result.Reason = "harness call error: " + call.Invalid
			return result
		}
		if call.Panic != "" {
			signature := result.Target.Name + "|" + normalizeRepoText(call.Panic)
			if call.Frame != "" {
				signature += "|" + repoFrameName(call.Frame)
			}
			result.Failures = append(result.Failures, repoFailure{
				Origin: RepoComponent, Target: result.Target.ID, Class: "panic",
				Signature: signature, Detail: fmt.Sprintf("direct call to %s panicked: %s", result.Target.Name, call.Panic),
				Frame: call.Frame,
			})
		}
	}
	return result
}

func repoFrameName(frame string) string {
	frame = strings.TrimSpace(frame)
	if index := strings.LastIndex(frame, "/"); index >= 0 {
		return frame[index+1:]
	}
	return frame
}

func normalizeRepoText(text string) string {
	text = repoHexPattern.ReplaceAllString(text, "0x")
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > 240 {
		text = text[:240]
	}
	return text
}

func repoLogLines(log []byte) []string {
	var lines []string
	for _, raw := range strings.Split(string(log), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "{") {
			var entry struct {
				Msg string `json:"msg"`
			}
			if json.Unmarshal([]byte(line), &entry) == nil && entry.Msg != "" {
				line = entry.Msg
			}
		}
		for _, subline := range strings.Split(line, "\n") {
			if trimmed := strings.TrimSpace(subline); trimmed != "" {
				lines = append(lines, trimmed)
			}
		}
	}
	return lines
}

func repoRuntimeDiagnostic(text string) (string, string, string, bool) {
	for _, line := range repoLogLines([]byte(text)) {
		lower := strings.ToLower(line)
		if strings.Contains(lower, "all goroutines are asleep") && strings.Contains(lower, "deadlock") {
			return "deadlock", "deadlock", line, true
		}
	}
	for _, line := range repoLogLines([]byte(text)) {
		lower := strings.ToLower(line)
		if strings.Contains(lower, "fatal error:") || strings.Contains(lower, "fatal error ") {
			if index := strings.Index(lower, "fatal error"); index >= 0 {
				line = line[index:]
			}
			line = normalizeRepoText(line)
			return "runtime-fatal", line, line, true
		}
	}
	for _, line := range repoLogLines([]byte(text)) {
		lower := strings.ToLower(line)
		if strings.Contains(lower, "panic:") && !strings.Contains(lower, "http: panic serving") &&
			!strings.Contains(lower, "panic serving") {
			line = normalizeRepoText(line)
			return "panic", line, line, true
		}
	}
	return "", "", "", false
}

func repoTestFailureSignature(log []byte, testName, errText string) string {
	var selected []string
	for _, raw := range strings.Split(string(log), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "{") {
			var entry struct {
				Msg    string `json:"msg"`
				Method string `json:"method"`
				Level  string `json:"level"`
				Source *struct {
					File string `json:"file"`
					Line int    `json:"line"`
				} `json:"source"`
			}
			if json.Unmarshal([]byte(line), &entry) == nil {
				if strings.HasPrefix(entry.Method, "t.") || strings.EqualFold(entry.Level, "ERROR") || strings.EqualFold(entry.Level, "FATAL") {
					location := ""
					if entry.Source != nil {
						location = filepath.Base(entry.Source.File) + ":" + strconv.Itoa(entry.Source.Line) + ": "
					}
					selected = append(selected, normalizeRepoText(location+entry.Msg))
				}
				continue
			}
		}
		if strings.Contains(line, "--- FAIL:") || strings.Contains(line, "--- SKIP:") ||
			strings.Contains(line, "--- PASS:") || strings.HasPrefix(line, "=== RUN") ||
			strings.HasPrefix(line, "PASS") || strings.HasPrefix(line, "FAIL") && len(strings.Fields(line)) == 1 {
			continue
		}
		if strings.Contains(line, testName) || strings.Contains(line, ".go:") ||
			strings.Contains(strings.ToLower(line), "error") || strings.Contains(line, "expected") ||
			strings.Contains(line, "want ") || strings.Contains(line, "got ") {
			selected = append(selected, normalizeRepoText(line))
		}
		if len(selected) >= 6 {
			break
		}
	}
	if len(selected) == 0 {
		if errText != "" {
			return testName + ": " + normalizeRepoText(errText)
		}
		return testName + ": test failed"
	}
	return strings.Join(selected, " / ")
}

func repoTestSkipped(log []byte, testName string) bool {
	for _, line := range repoLogLines(log) {
		if strings.Contains(line, "--- SKIP:") && (strings.Contains(line, testName) || testName == "") {
			return true
		}
	}
	return false
}

func containsRepoFailure(failures []repoFailure, want repoFailure) bool {
	for _, failure := range failures {
		if failure.Origin == want.Origin && failure.Target == want.Target &&
			failure.Class == want.Class && failure.Signature == want.Signature {
			return true
		}
	}
	return false
}
