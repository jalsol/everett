package replay

import (
	"encoding/json"
	"fmt"
)

const (
	repoGeneratorVersion = "everett-repository-v1"
	repoArtifactVersion  = 1
	repositoryTrace      = "repository-v1"

	repoHarnessTestName = "TestEverettRepositoryHarness"
	repoTaskEnv         = "EVERETT_REPO_REQUEST"
	repoResponseMarker  = "EVERETT_REPO_RESPONSE "
	repoWorkerProtocol  = 1
)

// RepoOrigin names where a repository finding was reached.
const (
	RepoApplication = "application"
	RepoTest        = "test"
	RepoComponent   = "component"
)

// RepoTarget is one discoverable unit of work in a repository.
type RepoTarget struct {
	Origin      string        `json:"origin"`
	Package     string        `json:"package"`
	Name        string        `json:"name"`
	ID          string        `json:"id"`
	Routes      []RepoRoute   `json:"routes,omitempty"`
	Listener    *RepoListener `json:"listener,omitempty"`
	Params      []RepoParam   `json:"params,omitempty"`
	QueryKeys   []string      `json:"query_keys,omitempty"`
	BodyFields  []RepoField   `json:"body_fields,omitempty"`
	Unsupported []string      `json:"unsupported,omitempty"`
	External    bool          `json:"external_test,omitempty"`
}

// RepoRoute is one literal standard Go ServeMux registration.
type RepoRoute struct {
	Pattern string `json:"pattern"`
	Method  string `json:"method,omitempty"`
	Path    string `json:"path,omitempty"`
	Handler string `json:"handler,omitempty"`
	Package string `json:"package,omitempty"`
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
}

// RepoListener records the supported listener startup pattern of an application.
type RepoListener struct {
	Supported bool   `json:"supported"`
	Kind      string `json:"kind,omitempty"`
	Address   string `json:"address,omitempty"`
}

// RepoField is one simple JSON field used to generate request bodies and values.
type RepoField struct {
	Name      string   `json:"name"`
	GoName    string   `json:"go_name,omitempty"`
	Type      RepoType `json:"type"`
	OmitEmpty bool     `json:"omit_empty,omitempty"`
}

// RepoType is a bounded, JSON-representable Go type.
type RepoType struct {
	Kind   string      `json:"kind"`
	Bits   int         `json:"bits,omitempty"`
	Signed bool        `json:"signed,omitempty"`
	Name   string      `json:"name,omitempty"`
	Elem   *RepoType   `json:"elem,omitempty"`
	Fields []RepoField `json:"fields,omitempty"`
}

// RepoParam is one direct-call parameter.
type RepoParam struct {
	Name   string   `json:"name,omitempty"`
	GoType string   `json:"go_type"`
	Type   RepoType `json:"type"`
}

// RepoGap is an unsupported or unreachable target with a human-readable reason.
type RepoGap struct {
	Origin  string `json:"origin,omitempty"`
	Package string `json:"package,omitempty"`
	Target  string `json:"target,omitempty"`
	Symbol  string `json:"symbol,omitempty"`
	Reason  string `json:"reason"`
}

// RepoPackage is one package returned by the read-only package listing.
type RepoPackage struct {
	ImportPath   string   `json:"import_path"`
	Dir          string   `json:"dir"`
	Name         string   `json:"name"`
	ModulePath   string   `json:"module_path,omitempty"`
	ModuleDir    string   `json:"module_dir,omitempty"`
	GoFiles      []string `json:"go_files,omitempty"`
	TestGoFiles  []string `json:"test_go_files,omitempty"`
	XTestGoFiles []string `json:"x_test_go_files,omitempty"`
	Errors       []string `json:"errors,omitempty"`
}

// RepoInventory is the deterministic result of discovery.
type RepoInventory struct {
	Pattern    string        `json:"pattern"`
	ModulePath string        `json:"module_path,omitempty"`
	ModuleDir  string        `json:"module_dir,omitempty"`
	WorkDir    string        `json:"work_dir,omitempty"`
	Packages   []RepoPackage `json:"packages,omitempty"`
	Targets    []RepoTarget  `json:"targets,omitempty"`
	Gaps       []RepoGap     `json:"gaps,omitempty"`
}

// RepoOperation is one planned HTTP request. Path, Query and Body may contain
// $EVERETT_ID_<n> tokens that refer to a scalar id returned by operation n.
type RepoOperation struct {
	Method      string `json:"method"`
	Path        string `json:"path"`
	Query       string `json:"query,omitempty"`
	Body        string `json:"body,omitempty"`
	Group       int    `json:"group,omitempty"`
	IDFrom      int    `json:"id_from"`
	ContentType string `json:"content_type,omitempty"`
	Note        string `json:"note,omitempty"`
}

// RepoHTTPCase is one bounded stateful request sequence.
type RepoHTTPCase struct {
	Operations []RepoOperation `json:"operations"`
}

// RepoCallCase is one direct function call.
type RepoCallCase struct {
	Name string            `json:"name"`
	Args []json.RawMessage `json:"args,omitempty"`
}

// RepoCaseData is the concrete generated execution identity for one target.
type RepoCaseData struct {
	Kind string        `json:"kind"`
	Seed int64         `json:"seed"`
	Test string        `json:"test,omitempty"`
	HTTP *RepoHTTPCase `json:"http,omitempty"`
	Call *RepoCallCase `json:"call,omitempty"`
}

// RepoWorkerRequest is sent to the generated same-package harness.
type RepoWorkerRequest struct {
	Version int           `json:"version"`
	Kind    string        `json:"kind"`
	Seed    int64         `json:"seed"`
	HTTP    *RepoHTTPCase `json:"http,omitempty"`
	Call    *RepoCallCase `json:"call,omitempty"`
}

// RepoEvent is evidence reported by instrumented handlers and listeners.
type RepoEvent struct {
	Kind   string `json:"kind"`
	Route  string `json:"route,omitempty"`
	Method string `json:"method,omitempty"`
	Path   string `json:"path,omitempty"`
	Value  string `json:"value,omitempty"`
}

// RepoRequestResult is one resolved request and its observed response.
type RepoRequestResult struct {
	Index    int    `json:"index"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Query    string `json:"query,omitempty"`
	Body     string `json:"body,omitempty"`
	Group    int    `json:"group,omitempty"`
	IDFrom   int    `json:"id_from"`
	Status   int    `json:"status,omitempty"`
	Error    string `json:"error,omitempty"`
	Response string `json:"response,omitempty"`
	Skipped  bool   `json:"skipped,omitempty"`
	Note     string `json:"note,omitempty"`
}

// RepoHTTPResult is the complete result of one application case.
type RepoHTTPResult struct {
	Startup  string              `json:"startup"`
	Address  string              `json:"address,omitempty"`
	Error    string              `json:"error,omitempty"`
	Requests []RepoRequestResult `json:"requests,omitempty"`
	Events   []RepoEvent         `json:"events,omitempty"`
}

// RepoCallResult is the observed outcome of one direct call.
type RepoCallResult struct {
	Name    string            `json:"name"`
	Args    []json.RawMessage `json:"args,omitempty"`
	Panic   string            `json:"panic,omitempty"`
	Frame   string            `json:"frame,omitempty"`
	Invalid string            `json:"invalid,omitempty"`
}

// RepoWorkerResponse is printed by the generated harness.
type RepoWorkerResponse struct {
	Version int              `json:"version"`
	Kind    string           `json:"kind"`
	Seed    int64            `json:"seed"`
	HTTP    *RepoHTTPResult  `json:"http,omitempty"`
	Calls   []RepoCallResult `json:"calls,omitempty"`
	Invalid string           `json:"invalid,omitempty"`
}

// RepoArtifact is the versioned evidence for one generated repository case.
type RepoArtifact struct {
	Version          int                 `json:"version"`
	Generator        string              `json:"generator"`
	Target           RepoTarget          `json:"target"`
	Case             RepoCaseData        `json:"case"`
	FailureClass     string              `json:"failure_class,omitempty"`
	FailureSignature string              `json:"failure_signature,omitempty"`
	ModuleDir        string              `json:"module_dir"`
	ModulePath       string              `json:"module_path"`
	Pattern          string              `json:"pattern,omitempty"`
	WorkDir          string              `json:"work_dir,omitempty"`
	Output           string              `json:"output,omitempty"`
	SourceDigest     string              `json:"source_digest"`
	HarnessDigest    string              `json:"harness_digest"`
	Resolved         []RepoRequestResult `json:"resolved,omitempty"`
	Events           []RepoEvent         `json:"events,omitempty"`
	Startup          string              `json:"startup,omitempty"`
	StartupError     string              `json:"startup_error,omitempty"`
}

// RepoRouteReport summarizes route evidence for one target.
type RepoRouteReport struct {
	Route     string `json:"route"`
	Method    string `json:"method,omitempty"`
	Path      string `json:"path,omitempty"`
	Package   string `json:"package,omitempty"`
	Target    string `json:"target,omitempty"`
	Attempted int    `json:"attempted"`
	Reached   int    `json:"reached"`
}

// RepoTargetReport is the per-target outcome of discovery or a campaign.
type RepoTargetReport struct {
	ID       string            `json:"id"`
	Origin   string            `json:"origin"`
	Package  string            `json:"package"`
	Name     string            `json:"name"`
	Status   string            `json:"status"`
	Reason   string            `json:"reason,omitempty"`
	Attempts int               `json:"attempts"`
	Seeds    []int64           `json:"seeds,omitempty"`
	Routes   []RepoRouteReport `json:"routes,omitempty"`
}

// RepoCampaignReport is the repository result model shared by text and JSON output.
type RepoCampaignReport struct {
	Pattern       string             `json:"pattern"`
	ModulePath    string             `json:"module_path,omitempty"`
	Generator     string             `json:"generator"`
	CampaignSeed  uint64             `json:"campaign_seed,omitempty"`
	Seeds         []int64            `json:"simulation_seeds,omitempty"`
	Budget        int                `json:"run_budget,omitempty"`
	Runs          int                `json:"runs"`
	ElapsedNS     int64              `json:"elapsed_ns"`
	DiscoveryNS   int64              `json:"discovery_ns,omitempty"`
	PreparationNS int64              `json:"preparation_ns,omitempty"`
	CampaignNS    int64              `json:"campaign_ns,omitempty"`
	Stop          string             `json:"stop,omitempty"`
	DiscoverOnly  bool               `json:"discover_only,omitempty"`
	Targets       []RepoTargetReport `json:"targets,omitempty"`
	Gaps          []RepoGap          `json:"gaps,omitempty"`
	Routes        []RepoRouteReport  `json:"routes,omitempty"`
}

func (r RepoArtifact) validate(identity Identity) error {
	if r.Version != repoArtifactVersion {
		return fmt.Errorf("unsupported repository artifact version %d", r.Version)
	}
	if r.Generator != repoGeneratorVersion {
		return fmt.Errorf("unsupported repository generator %q", r.Generator)
	}
	if r.Target.ID == "" || r.Target.Origin == "" || r.Target.Package == "" || r.Target.Name == "" {
		return fmt.Errorf("repository artifact has an incomplete target")
	}
	if r.Case.Kind == "" {
		return fmt.Errorf("repository artifact has an incomplete case")
	}
	switch r.Case.Kind {
	case "http":
		if r.Case.HTTP == nil {
			return fmt.Errorf("repository artifact is missing its HTTP case")
		}
	case "call":
		if r.Case.Call == nil {
			return fmt.Errorf("repository artifact is missing its call case")
		}
	case "test":
		if r.Case.Test == "" {
			return fmt.Errorf("repository artifact is missing its test case")
		}
	default:
		return fmt.Errorf("repository artifact has unknown case kind %q", r.Case.Kind)
	}
	if r.ModuleDir == "" || r.ModulePath == "" || r.SourceDigest == "" || r.HarnessDigest == "" {
		return fmt.Errorf("repository artifact has incomplete module evidence")
	}
	if identity.TestID != r.Target.ID || identity.Seed != r.Case.Seed ||
		identity.Trace != repositoryTrace || identity.FixtureDigest != r.SourceDigest ||
		identity.BuildDigest == "" || identity.ReplayRevision == "" || identity.Toolchain == "" {
		return fmt.Errorf("repository identity does not match its artifact")
	}
	return nil
}
