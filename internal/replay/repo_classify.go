//go:build !sim

package replay

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var repoHexPattern = regexp.MustCompile(`0x[0-9a-fA-F]+`)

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

// repoUncaughtPanic returns the recovered value and whether its origin is a
// GoSim runtime or shim function rather than the tested module.
// shortcut: an application bug that surfaces inside a GoSim runtime helper is
// reported incomplete; upgrade when GoSim classifies its own failures.
func repoUncaughtPanic(log []byte) (string, bool, bool) {
	for _, raw := range strings.Split(string(log), "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var entry struct {
			Msg       string   `json:"msg"`
			Panic     string   `json:"panic"`
			Traceback []string `json:"traceback"`
		}
		if json.Unmarshal([]byte(line), &entry) != nil || entry.Msg != "uncaught panic" {
			continue
		}
		origin := repoPanicOrigin(entry.Traceback)
		simulator := strings.HasPrefix(entry.Panic, "gosim ") || strings.HasPrefix(entry.Panic, "gosim:") ||
			strings.Contains(origin, "github.com/neria-cloud/gosim/rt/runtime") ||
			strings.Contains(origin, "github.com/neria-cloud/gosim/internal_/compat/") ||
			strings.Contains(origin, "github.com/neria-cloud/gosim/internal/compat/")
		return entry.Panic, simulator, true
	}
	return "", false, false
}

// repoPanicOrigin returns the function that panicked, skipping recovery frames.
func repoPanicOrigin(traceback []string) string {
	origin := ""
	for i, frame := range traceback {
		if !strings.HasPrefix(frame, "panic(") {
			continue
		}
		for _, next := range traceback[i+1:] {
			if next == "" || strings.HasPrefix(next, " ") || strings.HasPrefix(next, "\t") ||
				strings.HasPrefix(next, "goroutine ") || strings.HasPrefix(next, "created by ") {
				continue
			}
			origin = next
			break
		}
	}
	return origin
}

func repoRuntimeDiagnostic(text string) (string, string, string, bool) {
	for _, line := range repoLogLines([]byte(text)) {
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "all goroutines blocked") || strings.Contains(lower, "all goroutines are asleep") && strings.Contains(lower, "deadlock") {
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
		if strings.Contains(lower, "panic:") {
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
		_, name, ok := strings.Cut(line, "--- SKIP: ")
		if ok && len(strings.Fields(name)) > 0 && strings.Fields(name)[0] == testName {
			return true
		}
	}
	return false
}
