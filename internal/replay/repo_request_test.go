//go:build !sim

package replay

import (
	"encoding/json"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
)

func TestGenerateRepoHTTPPlanUsesReturnedIDsAndVariations(t *testing.T) {
	target := RepoTarget{
		Origin: RepoApplication, Package: "example.com/orders", Name: "main",
		ID: "application|example.com/orders|main",
		Routes: []RepoRoute{
			{Pattern: "POST /orders", Method: "POST", Path: "/orders"},
			{Pattern: "GET /orders/{id}", Method: "GET", Path: "/orders/{id}"},
			{Pattern: "DELETE /orders/{id}", Method: "DELETE", Path: "/orders/{id}"},
			{Pattern: "GET /search", Method: "GET", Path: "/search"},
		},
		QueryKeys: []string{"q"},
		BodyFields: []RepoField{
			{Name: "name", Type: RepoType{Kind: "string"}},
			{Name: "n", Type: RepoType{Kind: "int", Bits: 64, Signed: true}},
		},
	}
	first := generateRepoCase(target, 7, 0, 1)
	second := generateRepoCase(target, 7, 0, 1)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same seed and attempt produced different cases:\n%+v\n%+v", first, second)
	}
	if first.Kind != "http" || first.HTTP == nil || len(first.HTTP.Operations) == 0 {
		t.Fatalf("missing HTTP plan: %+v", first)
	}
	var createIndex = -1
	for index, operation := range first.HTTP.Operations {
		if operation.Method == "POST" && operation.Path == "/orders" && operation.Body != "" && operation.Body != "{" && operation.IDFrom < 0 {
			createIndex = index
			if !strings.Contains(operation.Body, `"name"`) || !strings.Contains(operation.Body, `"n"`) {
				t.Fatalf("create body lacks discovered fields: %s", operation.Body)
			}
			break
		}
	}
	if createIndex < 0 {
		t.Fatalf("missing create operation: %+v", first.HTTP.Operations)
	}
	seenFollowUp := map[string]bool{}
	group := 0
	sawEmpty, sawMalformed, sawEmptyQuery := false, false, false
	for _, operation := range first.HTTP.Operations {
		if operation.IDFrom >= 0 {
			if operation.IDFrom != createIndex {
				t.Fatalf("wrong id source: %+v", operation)
			}
			if operation.Group == 0 {
				t.Fatalf("follow-up is not grouped: %+v", operation)
			}
			if group == 0 {
				group = operation.Group
			} else if group != operation.Group {
				t.Fatalf("follow-ups use different groups: %+v", first.HTTP.Operations)
			}
			if !strings.Contains(operation.Path, "$EVERETT_ID_") {
				t.Fatalf("follow-up does not use the returned id: %+v", operation)
			}
			seenFollowUp[operation.Method] = true
		}
		if operation.Note == "malformed body" && operation.Body == "{" {
			sawMalformed = true
		}
		if operation.Note == "empty body" && operation.Body == "" {
			sawEmpty = true
		}
		if strings.HasSuffix(operation.Query, "=") {
			sawEmptyQuery = true
		}
	}
	for _, method := range []string{"GET", "DELETE"} {
		if !seenFollowUp[method] {
			t.Fatalf("missing %s follow-up: %+v", method, first.HTTP.Operations)
		}
	}
	if !sawEmpty || !sawMalformed || !sawEmptyQuery {
		t.Fatalf("missing boundary variations: empty=%v malformed=%v query=%v", sawEmpty, sawMalformed, sawEmptyQuery)
	}
	changed := false
	for attempt := 0; attempt < 10 && !changed; attempt++ {
		rng := rand.New(rand.NewPCG(1, uint64(attempt+1)))
		mutated := mutateRepoCase(first, rng, target)
		if !reflect.DeepEqual(mutated, first) {
			changed = true
		}
	}
	if !changed {
		t.Fatal("mutation never changed a case")
	}
}

func TestGenerateRepoComponentZeroAndBoundedValues(t *testing.T) {
	structType := RepoType{Kind: "struct", Fields: []RepoField{
		{Name: "A", Type: RepoType{Kind: "int", Bits: 64, Signed: true}},
		{Name: "P", Type: RepoType{Kind: "pointer", Elem: &RepoType{Kind: "int", Bits: 64, Signed: true}}},
		{Name: "S", Type: RepoType{Kind: "slice", Elem: &RepoType{Kind: "int", Bits: 64, Signed: true}}},
	}}
	target := RepoTarget{
		Origin: RepoComponent, Package: "example.com/calc", Name: "Use", ID: "component|example.com/calc|Use",
		Params: []RepoParam{{Name: "input", GoType: "Input", Type: structType}},
	}
	zero := generateRepoCase(target, 1, 0, 1)
	var value map[string]any
	if err := json.Unmarshal(zero.Call.Args[0], &value); err != nil {
		t.Fatal(err)
	}
	if value["A"] != float64(0) || value["P"] != nil {
		t.Fatalf("first attempt is not zero-valued: %s", zero.Call.Args[0])
	}
	if values, ok := value["S"].([]any); !ok || len(values) != 0 {
		t.Fatalf("first attempt slice is not empty: %s", zero.Call.Args[0])
	}
	for attempt := 1; attempt < 20; attempt++ {
		caseData := generateRepoCase(target, 1, attempt, 1)
		if err := json.Unmarshal(caseData.Call.Args[0], &value); err != nil {
			t.Fatal(err)
		}
		if values, ok := value["S"].([]any); ok && len(values) > repoMaxSliceLength {
			t.Fatalf("slice length is not bounded: %d", len(values))
		}
	}
}

func TestRepoRouteAccounting(t *testing.T) {
	target := RepoTarget{ID: "app", Package: "main", Routes: []RepoRoute{
		{Pattern: "POST /items", Method: "POST", Path: "/items"},
		{Pattern: "GET /items/{id}", Method: "GET", Path: "/items/{id}", Package: "api"},
	}}
	state := repoTargetState{target: target, routes: routeReports(target)}
	state.updateRoutes(repoAttemptResult{
		Requests: []RepoRequestResult{
			{Method: "GET", Path: "/items/1"},
			{Method: "GET", Path: "/items/2", Skipped: true},
			{Method: "POST", Path: "/items/3"},
			{Method: "POST", Path: "/items"},
		},
		Events: []RepoEvent{{Kind: "entry", Route: "GET /items/{id}"}, {Kind: "exit", Route: "GET /items/{id}"}},
	})
	want := []RepoRouteReport{
		{Route: "GET /items/{id}", Method: "GET", Path: "/items/{id}", Package: "api", Target: "app", Attempted: 1, Reached: 1},
		{Route: "POST /items", Method: "POST", Path: "/items", Package: "main", Target: "app", Attempted: 1},
	}
	if got := state.sortedRoutes(); !reflect.DeepEqual(got, want) {
		t.Fatalf("routes = %+v, want %+v", got, want)
	}
}
