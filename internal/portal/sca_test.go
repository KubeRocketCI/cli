package portal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	testCodebase  = "my-service"
	testSCABranch = "main"
	qTrue         = "true"
	qFalse        = "false"
)

func TestSCAService_List_Success(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/v1/sca/projects" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("pageNumber") != "2" || q.Get("pageSize") != "25" || q.Get("searchTerm") != "pay" {
			t.Fatalf("unexpected query: %s", r.URL.RawQuery)
		}
		// Defaults forwarded: onlyRoot=true, excludeInactive=true.
		if q.Get("onlyRoot") != qTrue || q.Get("excludeInactive") != qTrue {
			t.Fatalf("expected default onlyRoot=true, excludeInactive=true, got %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"items": [
				{"uuid":"u1","name":"pay-api","version":"main","classifier":"APPLICATION","active":true,"riskScore":1.5,
				 "metrics": {"critical": 1, "high": 0, "medium": 2, "low": 3, "unassigned": 0, "vulnerabilities": 6}}
			],
			"totalCount": 42
		}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	got, err := NewSCAService(client, testNamespace).List(context.Background(), SCAListParams{
		Page: 2, PageSize: 25, Search: "pay",
	})
	if err != nil {
		t.Fatalf("List returned error: %v", err)
	}
	if got.TotalCount != 42 || len(got.Items) != 1 || got.Items[0].Name != "pay-api" {
		t.Errorf("unexpected: %+v", got)
	}
	if got.Items[0].Metrics == nil || got.Items[0].Metrics.Critical != 1 || got.Items[0].Metrics.Vulnerabilities != 6 {
		t.Errorf("unexpected metrics: %+v", got.Items[0].Metrics)
	}
}

func TestSCAService_List_IncludesInactiveAndChildrenFlipsFlags(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("onlyRoot") != qFalse || q.Get("excludeInactive") != qFalse {
			t.Fatalf("expected onlyRoot=false, excludeInactive=false, got %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"items": [], "totalCount": 0}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	_, err := NewSCAService(client, testNamespace).List(context.Background(), SCAListParams{
		IncludeInactive: true, IncludeChildren: true,
	})
	if err != nil {
		t.Fatalf("List error: %v", err)
	}
}

func TestSCAService_List_EmptyResult_InitialisesItemsSlice(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"items": [], "totalCount": 0}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	got, err := NewSCAService(client, testNamespace).List(context.Background(), SCAListParams{})
	if err != nil {
		t.Fatalf("List error: %v", err)
	}
	if got.Items == nil {
		t.Fatalf("Items must be non-nil so JSON emits [] not null")
	}
}

func TestSCAService_List_401(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}
	client, closer := newTestClient(t, handler)
	defer closer()

	_, err := NewSCAService(client, testNamespace).List(context.Background(), SCAListParams{})
	if !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("want ErrUnauthorized, got %v", err)
	}
}

func TestSCAService_List_GatewayStatuses_MapToUpstreamUnavailable(t *testing.T) {
	t.Parallel()

	const body = `{"error":{"code":"SERVICE_UNAVAILABLE","message":"Dependency-Track integration is not configured"},"debug":"SENTINEL-BODY"}`

	for _, status := range []int{http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			handler := func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
				w.Write([]byte(body))
			}
			client, closer := newTestClient(t, handler)
			defer closer()

			_, err := NewSCAService(client, testNamespace).List(context.Background(), SCAListParams{})
			if !errors.Is(err, ErrUpstreamUnavailable) {
				t.Fatalf("want ErrUpstreamUnavailable, got %v", err)
			}
			if want := "upstream service unavailable: Dependency-Track integration is not configured"; err.Error() != want {
				t.Fatalf("want %q, got %q", want, err)
			}
		})
	}
}

func TestSCAService_Get_Success_ExplicitBranch(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != scaPath(testSCABranch) {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.RawQuery != "" {
			t.Fatalf("unexpected query: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"status": "OK",
			"project": {"uuid":"u1","name":"my-service","version":"main","classifier":"APPLICATION","active":true,"riskScore":12.5},
			"metrics": {"critical": 3, "high": 5, "medium": 0, "low": 0, "unassigned": 0, "vulnerabilities": 8, "components": 100}
		}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	got, err := NewSCAService(client, testNamespace).Get(context.Background(), testCodebase, testSCABranch)
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}
	if got.Status != SCAStatusOK || got.Project == nil || got.Metrics == nil {
		t.Fatalf("unexpected: %+v", got)
	}
	if got.Metrics.Critical != 3 || got.Metrics.Components != 100 {
		t.Errorf("unexpected metrics: %+v", got.Metrics)
	}
}

func TestSCAService_Get_MapsEveryProjectField(t *testing.T) {
	t.Parallel()

	client, closer := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, `{
			"status": "OK",
			"project": {
				"uuid":"u1","name":"my-service","version":"main","classifier":"APPLICATION","active":true,
				"isLatest":true,"lastBomImport":1700000000000,"lastBomImportFormat":"CycloneDX 1.4",
				"lastVulnerabilityAnalysis":1700000001000,"riskScore":12.5,
				"metrics":{"critical":1,"high":2,"medium":3,"low":4,"unassigned":5,"vulnerabilities":15,
					"components":20,"vulnerableComponents":6}
			},
			"metrics": {"critical":7,"high":8,"medium":9,"low":10,"unassigned":11,"vulnerabilities":45,
				"components":30,"vulnerableComponents":12}
		}`)
	})
	defer closer()

	got, err := NewSCAService(client, testNamespace).Get(context.Background(), testCodebase, testSCABranch)
	if err != nil {
		t.Fatalf("Get error: %v", err)
	}

	want := &SCAProjectDetail{
		Status: SCAStatusOK,
		Project: &SCAProject{
			UUID: "u1", Name: "my-service", Version: "main", Classifier: "APPLICATION",
			Active: true, IsLatest: true, LastBomImport: 1700000000000, LastBomImportFormat: "CycloneDX 1.4",
			LastVulnerabilityAnalysis: 1700000001000, RiskScore: 12.5,
			Metrics: &SCAMetrics{
				Critical: 1, High: 2, Medium: 3, Low: 4, Unassigned: 5, Vulnerabilities: 15,
				Components: 20, VulnerableComponents: 6,
			},
		},
		Metrics: &SCAMetrics{
			Critical: 7, High: 8, Medium: 9, Low: 10, Unassigned: 11, Vulnerabilities: 45,
			Components: 30, VulnerableComponents: 12,
		},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v (project %+v), want %+v (project %+v)", got, got.Project, want, want.Project)
	}
}

func TestSCAService_List_MapsEveryProjectField(t *testing.T) {
	t.Parallel()

	client, closer := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, `{
			"items": [{
				"uuid":"u1","name":"my-service","version":"main","classifier":"APPLICATION","active":true,
				"isLatest":true,"lastBomImport":1700000000000,"lastBomImportFormat":"CycloneDX 1.4",
				"lastVulnerabilityAnalysis":1700000001000,"riskScore":12.5,
				"metrics":{"critical":1,"high":2,"medium":3,"low":4,"unassigned":5,"vulnerabilities":15,
					"components":20,"vulnerableComponents":6}
			}],
			"totalCount": 1
		}`)
	})
	defer closer()

	got, err := NewSCAService(client, testNamespace).List(context.Background(), SCAListParams{})
	if err != nil {
		t.Fatalf("List error: %v", err)
	}

	want := &SCAProjectList{
		Items: []SCAProject{{
			UUID: "u1", Name: "my-service", Version: "main", Classifier: "APPLICATION",
			Active: true, IsLatest: true, LastBomImport: 1700000000000, LastBomImportFormat: "CycloneDX 1.4",
			LastVulnerabilityAnalysis: 1700000001000, RiskScore: 12.5,
			Metrics: &SCAMetrics{
				Critical: 1, High: 2, Medium: 3, Low: 4, Unassigned: 5, Vulnerabilities: 15,
				Components: 20, VulnerableComponents: 6,
			},
		}},
		TotalCount: 1,
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func scaPath(branch string) string {
	return "/rest/v1/projects/" + testCodebase + "/branches/" + branch + "/sca"
}

// scaRequest is one request an SCA call sends.
type scaRequest struct {
	method, escapedPath, query string
}

// scaServer answers GET of the project with projectStatus and projectBody,
// every other request with answer. It records each request.
func scaServer(
	t *testing.T, projectStatus int, projectBody, answer string,
) (*SCAService, *[]scaRequest) {
	t.Helper()

	var requests []scaRequest

	handler := func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, scaRequest{r.Method, r.URL.EscapedPath(), r.URL.RawQuery})

		if r.URL.Path == "/rest/v1/projects/"+testCodebase {
			writeJSON(w, projectStatus, projectBody)

			return
		}

		writeJSON(w, http.StatusOK, answer)
	}

	client, closer := newTestClient(t, handler)
	t.Cleanup(closer)

	return NewSCAService(client, testNamespace), &requests
}

const (
	scaNoneAnswer       = `{"status":"NONE","items":[],"totalCount":0,"truncated":false}`
	scaDefaultBranchOf  = `{"name":"my-service","namespace":"ns","defaultBranch":"%s","available":true}`
	scaNoDefaultBranch  = `{"name":"my-service","namespace":"ns","defaultBranch":null,"available":true}`
	scaProjectNotFound  = `{"error":{"code":"NOT_FOUND","reason":"project_not_found","message":"The namespace ns has no Project my-service."}}`
	scaDiscoverNotFound = "project my-service not found — use 'krci sca list --search=my-service' " +
		"to find projects known to Dep-Track"
)

func TestSCAService_BranchSegment(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		branch      string
		defaultOf   string
		wantRequest []string
	}{
		"explicit branch makes no project read": {
			branch:      "main",
			wantRequest: []string{scaPath("main")},
		},
		"explicit branch with a slash": {
			branch:      "release/1.0",
			wantRequest: []string{scaPath("release%2F1.0")},
		},
		"default branch is read from the project": {
			defaultOf: "develop",
			wantRequest: []string{
				"/rest/v1/projects/" + testCodebase,
				scaPath("develop"),
			},
		},
		"default branch with a slash": {
			defaultOf: "feature/x",
			wantRequest: []string{
				"/rest/v1/projects/" + testCodebase,
				scaPath("feature%2Fx"),
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, requests := scaServer(t, http.StatusOK, fmt.Sprintf(scaDefaultBranchOf, tt.defaultOf),
				`{"status":"NONE"}`)

			got, err := svc.Get(context.Background(), testCodebase, tt.branch)
			if err != nil {
				t.Fatalf("Get error: %v", err)
			}
			if got.Status != SCAStatusNone {
				t.Errorf("want NONE, got %s", got.Status)
			}
			if got.Project != nil || got.Metrics != nil {
				t.Errorf("NONE payload must leave project/metrics nil, got %+v", got)
			}

			assertSCAPaths(t, *requests, tt.wantRequest)

			if tt.defaultOf != "" && (*requests)[0].query != "namespace="+testNamespace {
				t.Errorf("project read query = %q, want the target namespace", (*requests)[0].query)
			}
		})
	}
}

func TestSCAService_ComponentsAndFindings_BranchSegment(t *testing.T) {
	t.Parallel()

	calls := map[string]struct {
		suffix string
		call   func(*SCAService, string) error
	}{
		"components": {
			"/components",
			func(s *SCAService, branch string) error {
				_, err := s.Components(context.Background(), SCAComponentsParams{Codebase: testCodebase, Branch: branch})
				return err
			},
		},
		"findings": {
			"/findings",
			func(s *SCAService, branch string) error {
				_, err := s.Findings(context.Background(), SCAFindingsParams{Codebase: testCodebase, Branch: branch})
				return err
			},
		},
	}

	for name, tt := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			t.Run("explicit branch with a slash", func(t *testing.T) {
				t.Parallel()

				svc, requests := scaServer(t, http.StatusOK, "", scaNoneAnswer)

				if err := tt.call(svc, "release/1.0"); err != nil {
					t.Fatalf("call error: %v", err)
				}

				assertSCAPaths(t, *requests, []string{scaPath("release%2F1.0") + tt.suffix})
			})

			t.Run("default branch with a slash", func(t *testing.T) {
				t.Parallel()

				svc, requests := scaServer(t, http.StatusOK, fmt.Sprintf(scaDefaultBranchOf, "feature/x"), scaNoneAnswer)

				if err := tt.call(svc, ""); err != nil {
					t.Fatalf("call error: %v", err)
				}

				assertSCAPaths(t, *requests, []string{
					"/rest/v1/projects/" + testCodebase,
					scaPath("feature%2Fx") + tt.suffix,
				})
			})

			t.Run("no default branch makes no scan read", func(t *testing.T) {
				t.Parallel()

				svc, requests := scaServer(t, http.StatusOK, scaNoDefaultBranch, scaNoneAnswer)

				err := tt.call(svc, "")
				if !errors.Is(err, ErrNotFound) {
					t.Fatalf("want wrap of ErrNotFound, got %v", err)
				}

				assertSCAPaths(t, *requests, []string{"/rest/v1/projects/" + testCodebase})
			})
		})
	}
}

func assertSCAPaths(t *testing.T, got []scaRequest, want []string) {
	t.Helper()

	paths := make([]string, 0, len(got))
	for _, r := range got {
		if r.method != http.MethodGet {
			t.Errorf("method = %s, want GET", r.method)
		}

		paths = append(paths, r.escapedPath)
	}

	if !slices.Equal(paths, want) {
		t.Errorf("requests:\n got  %q\n want %q", paths, want)
	}
}

func TestSCAService_NoBranch_ProjectReadErrors(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status   int
		body     string
		sentinel error
		wantMsg  string
	}{
		"project not found, no Portal message": {
			http.StatusNotFound, `not found`, ErrNotFound, scaDiscoverNotFound,
		},
		"project not found, Portal message": {
			http.StatusNotFound, scaProjectNotFound, ErrNotFound, "The namespace ns has no Project my-service.",
		},
		"no default branch": {
			http.StatusOK, scaNoDefaultBranch, ErrNotFound,
			"project my-service has no spec.defaultBranch configured — pass --branch explicitly",
		},
		"unauthorized": {http.StatusUnauthorized, ``, ErrUnauthorized, ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, requests := scaServer(t, tt.status, tt.body, scaNoneAnswer)

			_, err := svc.Get(context.Background(), testCodebase, "")
			if !errors.Is(err, tt.sentinel) {
				t.Fatalf("want %v, got %v", tt.sentinel, err)
			}

			if tt.wantMsg != "" && !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("message:\n got  %q\n want %q", err.Error(), tt.wantMsg)
			}

			if len(*requests) != 1 {
				t.Errorf("want only the project read, got %+v", *requests)
			}
		})
	}
}

func TestSCAService_NoBranch_ProjectReadErrorsAreMarked(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status int
		body   string
	}{
		"bad gateway":         {http.StatusBadGateway, `{"error":{"code":"BAD_GATEWAY"}}`},
		"service unavailable": {http.StatusServiceUnavailable, `{"error":{"code":"SERVICE_UNAVAILABLE"}}`},
		"gateway timeout":     {http.StatusGatewayTimeout, `{"error":{"code":"GATEWAY_TIMEOUT"}}`},
		"project not found":   {http.StatusNotFound, scaProjectNotFound},
		"no default branch":   {http.StatusOK, scaNoDefaultBranch},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, _ := scaServer(t, tt.status, tt.body, scaNoneAnswer)

			_, err := svc.Get(context.Background(), testCodebase, "")
			if err == nil {
				t.Fatal("want an error")
			}

			if !IsProjectReadError(err) {
				t.Errorf("want a project read error, got %v", err)
			}
		})
	}
}

func TestSCAService_Components_Success_ForwardsFilters(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != scaPath(testSCABranch)+"/components" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if q.Get("onlyOutdated") != qTrue || q.Get("onlyDirect") != qTrue {
			t.Fatalf("expected passthrough of filters: %s", r.URL.RawQuery)
		}
		if q.Get("pageNumber") != "1" || q.Get("pageSize") != "50" {
			t.Fatalf("expected pagination: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"status": "OK",
			"items": [
				{"uuid":"c1","name":"log4j-core","version":"2.11.2",
				 "metrics": {"critical": 1, "high": 0, "medium": 0, "low": 0, "unassigned": 0, "vulnerabilities": 1}}
			],
			"totalCount": 120
		}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	got, err := NewSCAService(client, testNamespace).Components(context.Background(), SCAComponentsParams{
		Codebase: testCodebase, Branch: testSCABranch, Page: 1, PageSize: 50,
		OnlyOutdated: true, OnlyDirect: true,
	})
	if err != nil {
		t.Fatalf("Components error: %v", err)
	}
	if got.Status != SCAStatusOK || got.TotalCount != 120 || got.Items[0].Metrics.Critical != 1 {
		t.Errorf("unexpected: %+v", got)
	}
}

func TestSCAService_Components_OmitsOptionalFiltersWhenFalse(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("onlyOutdated") != "" || q.Get("onlyDirect") != "" {
			t.Fatalf("filters should be omitted when false, got %s", r.URL.RawQuery)
		}
		if _, ok := q["severity"]; ok {
			t.Fatalf("severity should be omitted when not set, got %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"OK","items":[],"totalCount":0}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	_, err := NewSCAService(client, testNamespace).Components(context.Background(), SCAComponentsParams{
		Codebase: testCodebase, Branch: testSCABranch,
	})
	if err != nil {
		t.Fatalf("Components error: %v", err)
	}
}

func TestSCAService_Components_SendsSeverityCSVWhenProvided(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if got := q.Get("severity"); got != "CRITICAL,HIGH" {
			t.Fatalf("expected severity=CRITICAL,HIGH; got %q (raw=%s)", got, r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"OK","items":[],"totalCount":0}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	_, err := NewSCAService(client, testNamespace).Components(context.Background(), SCAComponentsParams{
		Codebase: testCodebase, Branch: testSCABranch,
		Severity: []string{"CRITICAL", "HIGH"},
	})
	if err != nil {
		t.Fatalf("Components error: %v", err)
	}
}

func TestSCAService_Components_TruncatedFieldPropagates(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"OK","items":[],"totalCount":0,"truncated":true}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	got, err := NewSCAService(client, testNamespace).Components(context.Background(), SCAComponentsParams{
		Codebase: testCodebase, Branch: testSCABranch,
		Severity: []string{"HIGH"},
	})
	if err != nil {
		t.Fatalf("Components error: %v", err)
	}
	if !got.Truncated {
		t.Errorf("expected Truncated=true; got %+v", got)
	}
}

func TestSCAService_Components_NONE_InitialisesItemsSlice(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"NONE","items":[],"totalCount":0}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	got, err := NewSCAService(client, testNamespace).Components(context.Background(), SCAComponentsParams{
		Codebase: testCodebase, Branch: testSCABranch,
	})
	if err != nil {
		t.Fatalf("Components error: %v", err)
	}
	if got.Status != SCAStatusNone || got.Items == nil {
		t.Errorf("want NONE with non-nil Items, got %+v", got)
	}
}

func TestSCAService_Findings_Success_PassesSourceAndSuppressed(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("suppressed") != qTrue || q.Get("source") != "NVD" {
			t.Fatalf("expected suppressed=true, source=NVD, got %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"status": "OK",
			"items": [{
				"component": {"uuid":"c1","name":"log4j-core","version":"2.11.2"},
				"vulnerability": {"vulnId":"CVE-2021-44228","source":"NVD","severity":"CRITICAL","cvssV3BaseScore":10.0},
				"analysis": {"state":"NOT_SET","isSuppressed":false},
				"attribution": {"analyzerIdentity":"OSSINDEX_ANALYZER","attributedOn":1713456000000}
			}],
			"truncated": false
		}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	got, err := NewSCAService(client, testNamespace).Findings(context.Background(), SCAFindingsParams{
		Codebase: testCodebase, Branch: testSCABranch, IncludeSuppressed: true, Source: "NVD",
	})
	if err != nil {
		t.Fatalf("Findings error: %v", err)
	}
	if got.Status != SCAStatusOK || len(got.Items) != 1 || got.Items[0].Vulnerability.VulnID != "CVE-2021-44228" {
		t.Errorf("unexpected: %+v", got)
	}
	if got.Truncated {
		t.Error("Truncated must be false")
	}
}

func TestSCAService_Findings_DefaultSuppressedIsFalse(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("suppressed") != qFalse {
			t.Fatalf("expected suppressed=false by default, got %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"OK","items":[],"truncated":false}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	_, err := NewSCAService(client, testNamespace).Findings(context.Background(), SCAFindingsParams{
		Codebase: testCodebase, Branch: testSCABranch,
	})
	if err != nil {
		t.Fatalf("Findings error: %v", err)
	}
}

func TestSCAService_Findings_TruncatedFlagPropagates(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"OK","items":[],"truncated":true}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	got, err := NewSCAService(client, testNamespace).Findings(context.Background(), SCAFindingsParams{
		Codebase: testCodebase, Branch: testSCABranch,
	})
	if err != nil {
		t.Fatalf("Findings error: %v", err)
	}
	if !got.Truncated {
		t.Error("Truncated must be true")
	}
}

func TestSCAService_Findings_MalformedBody_Returns5xx(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":{"code":"INTERNAL_SERVER_ERROR","message":"oops"}}`))
	}

	client, closer := newTestClient(t, handler)
	defer closer()

	_, err := NewSCAService(client, testNamespace).Findings(context.Background(), SCAFindingsParams{
		Codebase: testCodebase, Branch: testSCABranch,
	})
	if err == nil || !strings.Contains(err.Error(), "HTTP 500") {
		t.Errorf("expected HTTP 500 error, got %v", err)
	}
}

func TestSCAService_Components_MapsTheComponentFields(t *testing.T) {
	t.Parallel()

	const item = `{"uuid":"c1","name":"django","version":"2.2.0","group":"g","license":"BSD","isInternal":true,` +
		`"lastInheritedRiskScore":205,"repositoryMeta":{"latestVersion":"6.1.2"},` +
		`"metrics":{"critical":2,"vulnerabilities":14}}`

	svc, _ := scaServer(t, http.StatusOK, "", `{"status":"OK","items":[`+item+`],"totalCount":1,"truncated":false}`)

	got, err := svc.Components(context.Background(), SCAComponentsParams{Codebase: testCodebase, Branch: testSCABranch})
	if err != nil {
		t.Fatalf("Components error: %v", err)
	}

	want := SCAComponent{
		UUID: "c1", Name: "django", Version: "2.2.0", Group: "g", License: "BSD", IsInternal: true,
		Metrics: &SCAMetrics{Critical: 2, Vulnerabilities: 14},
	}
	if !reflect.DeepEqual(got.Items, []SCAComponent{want}) {
		t.Errorf("component:\n got  %+v\n want %+v", got.Items, want)
	}
}
