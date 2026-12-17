package portal

import (
	"context"
	"fmt"
	"strings"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

// SCAStatus is the Dep-Track binding state for a (codebase, branch) pair.
// OK means a Dep-Track project exists; NONE means the codebase has no
// Dep-Track project for the requested branch — clients emit an empty payload
// and exit 0 in that case.
type SCAStatus string

const (
	SCAStatusOK   SCAStatus = "OK"
	SCAStatusNone SCAStatus = "NONE"
)

// SCAMetrics carries the vulnerability-count rollup for a project or component.
type SCAMetrics struct {
	Critical             int `json:"critical"`
	High                 int `json:"high"`
	Medium               int `json:"medium"`
	Low                  int `json:"low"`
	Unassigned           int `json:"unassigned"`
	Vulnerabilities      int `json:"vulnerabilities"`
	Components           int `json:"components,omitempty"`
	VulnerableComponents int `json:"vulnerableComponents,omitempty"`
}

// SCAProject is one row in `krci sca list` / the `project` member of `krci sca get`.
type SCAProject struct {
	UUID                      string      `json:"uuid"`
	Name                      string      `json:"name"`
	Version                   string      `json:"version"`
	Classifier                string      `json:"classifier,omitempty"`
	Active                    bool        `json:"active,omitempty"`
	IsLatest                  bool        `json:"isLatest,omitempty"`
	LastBomImport             int64       `json:"lastBomImport,omitempty"`
	LastBomImportFormat       string      `json:"lastBomImportFormat,omitempty"`
	LastVulnerabilityAnalysis int64       `json:"lastVulnerabilityAnalysis,omitempty"`
	RiskScore                 float32     `json:"riskScore,omitempty"`
	Metrics                   *SCAMetrics `json:"metrics,omitempty"`
}

// SCAProjectList is the response for `krci sca list`.
type SCAProjectList struct {
	Items      []SCAProject `json:"items"`
	TotalCount int          `json:"totalCount"`
}

// SCAProjectDetail is the response for `krci sca get <codebase>`.
// When Status is NONE, Project and Metrics are nil.
type SCAProjectDetail struct {
	Status  SCAStatus   `json:"status"`
	Project *SCAProject `json:"project,omitempty"`
	Metrics *SCAMetrics `json:"metrics,omitempty"`
}

// SCAComponent is one row in `krci sca components`.
type SCAComponent struct {
	UUID          string      `json:"uuid"`
	Name          string      `json:"name"`
	Version       string      `json:"version"`
	LatestVersion string      `json:"latestVersion,omitempty"`
	Outdated      bool        `json:"outdated,omitempty"`
	Group         string      `json:"group,omitempty"`
	License       string      `json:"license,omitempty"`
	IsInternal    bool        `json:"isInternal,omitempty"`
	RiskScore     float32     `json:"riskScore,omitempty"`
	Metrics       *SCAMetrics `json:"metrics,omitempty"`
}

// SCAComponentList is the response for `krci sca components <codebase>`.
// Truncated signals that items and totalCount reflect an incomplete view
// because the Portal could not examine every dependency before paginating.
type SCAComponentList struct {
	Status     SCAStatus      `json:"status"`
	Items      []SCAComponent `json:"items"`
	TotalCount int            `json:"totalCount"`
	Truncated  bool           `json:"truncated"`
}

// SCAFindingComponent is the component side of one finding row.
type SCAFindingComponent struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
	Group   string `json:"group,omitempty"`
}

// SCAFindingVulnerability is the vulnerability side of one finding row.
type SCAFindingVulnerability struct {
	VulnID          string  `json:"vulnId"`
	Source          string  `json:"source"`
	Severity        string  `json:"severity"`
	CvssV3BaseScore float32 `json:"cvssV3BaseScore,omitempty"`
	CvssV2BaseScore float32 `json:"cvssV2BaseScore,omitempty"`
}

// SCAFindingAnalysis is the analysis side of one finding row.
type SCAFindingAnalysis struct {
	State        string `json:"state"`
	IsSuppressed bool   `json:"isSuppressed"`
}

// SCAFindingAttribution is the attribution side of one finding row.
type SCAFindingAttribution struct {
	AnalyzerIdentity string `json:"analyzerIdentity,omitempty"`
	AttributedOn     int64  `json:"attributedOn,omitempty"`
}

// SCAFinding is one row in `krci sca findings`.
type SCAFinding struct {
	Component     SCAFindingComponent     `json:"component"`
	Vulnerability SCAFindingVulnerability `json:"vulnerability"`
	Analysis      SCAFindingAnalysis      `json:"analysis"`
	Attribution   SCAFindingAttribution   `json:"attribution,omitempty"`
}

// SCAFindingList is the response for `krci sca findings <codebase>`.
type SCAFindingList struct {
	Status    SCAStatus    `json:"status"`
	Items     []SCAFinding `json:"items"`
	Truncated bool         `json:"truncated"`
}

// SCAListParams carries the CLI-validated inputs for `krci sca list`.
type SCAListParams struct {
	Page            int
	PageSize        int
	Search          string
	IncludeInactive bool
	IncludeChildren bool
}

// SCAComponentsParams carries the CLI-validated inputs for `krci sca components`.
type SCAComponentsParams struct {
	Codebase     string
	Branch       string
	Page         int
	PageSize     int
	OnlyOutdated bool
	OnlyDirect   bool
	// Severity is the canonical upper-case Dep-Track severity set to filter by;
	// empty slice means no filter. Applied server-side before the cap.
	Severity []string
}

// SCAFindingsParams carries the CLI-validated inputs for `krci sca findings`.
type SCAFindingsParams struct {
	Codebase          string
	Branch            string
	IncludeSuppressed bool
	Source            string
	// Severity is the canonical upper-case Dep-Track severity set to filter by;
	// empty slice means no filter. Applied server-side before the cap.
	Severity []string
}

// SCAService wraps the generated restapi ScaList/ScaGet/ScaComponents/ScaFindings
// methods and returns decoupled domain structs.
type SCAService struct {
	client   *restapi.ClientWithResponses
	projects *ProjectService
}

// NewSCAService creates an SCAService over the generated portal client. The
// namespace scopes the project read that gives the default branch.
func NewSCAService(client *restapi.ClientWithResponses, namespace string) *SCAService {
	return &SCAService{client: client, projects: NewProjectService(client, namespace)}
}

// resolveBranch is branch, or the defaultBranch of the project when branch is
// empty. A project that is not found or has no default branch gives an error
// that wraps ErrNotFound. Every error of the read is a ProjectReadError.
func (s *SCAService) resolveBranch(ctx context.Context, codebase, branch string) (string, error) {
	if branch != "" {
		return branch, nil
	}

	resolved, err := s.projects.defaultBranch(ctx, codebase,
		newRichErr(fmt.Sprintf(
			"project %s not found — use 'krci sca list --search=%s' to find projects known to Dep-Track",
			codebase, codebase), ErrNotFound),
		newRichErr(fmt.Sprintf(
			"project %s has no spec.defaultBranch configured — pass --branch explicitly", codebase),
			ErrNotFound))
	if err != nil {
		return "", &ProjectReadError{Err: err}
	}

	return resolved, nil
}

// optionalTrue is nil for false: the API filter is off when absent.
func optionalTrue(b bool) *bool {
	if !b {
		return nil
	}

	return ptr.To(true)
}

// List returns the paginated Dep-Track project listing.
func (s *SCAService) List(ctx context.Context, params SCAListParams) (*SCAProjectList, error) {
	p := &restapi.ScaListParams{}
	if params.Page > 0 {
		p.PageNumber = ptr.To(params.Page)
	}
	if params.PageSize > 0 {
		p.PageSize = ptr.To(params.PageSize)
	}
	if params.Search != "" {
		p.SearchTerm = ptr.To(params.Search)
	}
	// Defaults (match Portal UI): exclude inactive, only root.
	p.ExcludeInactive = ptr.To(!params.IncludeInactive)
	p.OnlyRoot = ptr.To(!params.IncludeChildren)

	resp, err := s.client.ScaListWithResponse(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("calling sca list: %w", err)
	}

	if err := checkResponse(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}

	return mapSCAProjectList(resp), nil
}

// Get returns the Dep-Track project overview for a codebase/branch pair; an
// empty branch is the defaultBranch of the project. When no project is bound
// for the pair, Status is SCAStatusNone and Project / Metrics are nil.
func (s *SCAService) Get(ctx context.Context, codebase, branch string) (*SCAProjectDetail, error) {
	branch, err := s.resolveBranch(ctx, codebase, branch)
	if err != nil {
		return nil, err
	}

	resp, err := s.client.ScaGetWithResponse(ctx, codebase, branch)
	if err != nil {
		return nil, fmt.Errorf("calling sca get: %w", err)
	}

	if err := checkResponse(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}

	return mapSCAProjectDetail(resp), nil
}

// Components returns the paginated dependency list for a codebase/branch pair.
func (s *SCAService) Components(ctx context.Context, params SCAComponentsParams) (*SCAComponentList, error) {
	p := &restapi.ScaComponentsParams{}
	if params.Page > 0 {
		p.PageNumber = ptr.To(params.Page)
	}
	if params.PageSize > 0 {
		p.PageSize = ptr.To(params.PageSize)
	}
	p.OnlyOutdated = optionalTrue(params.OnlyOutdated)
	p.OnlyDirect = optionalTrue(params.OnlyDirect)
	if len(params.Severity) > 0 {
		p.Severity = ptr.To(strings.Join(params.Severity, ","))
	}

	branch, err := s.resolveBranch(ctx, params.Codebase, params.Branch)
	if err != nil {
		return nil, err
	}

	resp, err := s.client.ScaComponentsWithResponse(ctx, params.Codebase, branch, p)
	if err != nil {
		return nil, fmt.Errorf("calling sca components: %w", err)
	}

	if err := checkResponse(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}

	return mapSCAComponentList(resp), nil
}

// Findings returns the vulnerability findings for a codebase/branch pair.
// The Portal caps the server-side result at 1000 rows; when exceeded,
// Truncated is true. Severity filter is applied server-side before the cap.
func (s *SCAService) Findings(ctx context.Context, params SCAFindingsParams) (*SCAFindingList, error) {
	p := &restapi.ScaFindingsParams{Suppressed: ptr.To(params.IncludeSuppressed)}
	if params.Source != "" {
		p.Source = ptr.To(params.Source)
	}
	if len(params.Severity) > 0 {
		p.Severity = ptr.To(strings.Join(params.Severity, ","))
	}

	branch, err := s.resolveBranch(ctx, params.Codebase, params.Branch)
	if err != nil {
		return nil, err
	}

	resp, err := s.client.ScaFindingsWithResponse(ctx, params.Codebase, branch, p)
	if err != nil {
		return nil, fmt.Errorf("calling sca findings: %w", err)
	}

	if err := checkResponse(resp.StatusCode(), resp.Body); err != nil {
		return nil, err
	}

	return mapSCAFindingList(resp), nil
}

// ---------------------------------------------------------------------------
// Mappers — isolate generated types behind the service boundary.
// ---------------------------------------------------------------------------

func mapSCAProjectList(resp *restapi.ScaListResponse) *SCAProjectList {
	src := resp.JSON200
	out := &SCAProjectList{
		Items:      make([]SCAProject, 0, len(src.Items)),
		TotalCount: src.TotalCount,
	}
	for i := range src.Items {
		out.Items = append(out.Items,
			mapSCAProject(scaProjectOf[restapi.ScaList200JSONResponseBody_Items_Metrics](src.Items[i])))
	}
	return out
}

// scaProjectOf has the fields of the generated project types of list and get,
// which differ only in the type of Metrics. A conversion from either type
// fails to compile when the fields drift.
type scaProjectOf[M scaMetricsSource] struct {
	Active                    *bool
	Classifier                *string
	IsLatest                  *bool
	LastBomImport             *int
	LastBomImportFormat       *string
	LastVulnerabilityAnalysis *int
	Metrics                   *M
	Name                      string
	RiskScore                 *float32
	Uuid                      string
	Version                   string
	AdditionalProperties      map[string]any
}

func mapSCAProject[M scaMetricsSource](src scaProjectOf[M]) SCAProject {
	return SCAProject{
		UUID:                      src.Uuid,
		Name:                      src.Name,
		Version:                   src.Version,
		Classifier:                ptr.Deref(src.Classifier, ""),
		Active:                    ptr.Deref(src.Active, false),
		IsLatest:                  ptr.Deref(src.IsLatest, false),
		LastBomImport:             int64(ptr.Deref(src.LastBomImport, 0)),
		LastBomImportFormat:       ptr.Deref(src.LastBomImportFormat, ""),
		LastVulnerabilityAnalysis: int64(ptr.Deref(src.LastVulnerabilityAnalysis, 0)),
		RiskScore:                 ptr.Deref(src.RiskScore, 0),
		Metrics:                   mapSCAMetrics(src.Metrics),
	}
}

func mapSCAProjectDetail(resp *restapi.ScaGetResponse) *SCAProjectDetail {
	src := resp.JSON200
	out := &SCAProjectDetail{
		Status: SCAStatus(src.Status),
	}
	if p := src.Project; p != nil {
		project := mapSCAProject(scaProjectOf[restapi.ScaGet200JSONResponseBody_Project_Metrics](*p))
		out.Project = &project
	}
	out.Metrics = mapSCAMetrics(src.Metrics)
	return out
}

// scaMetricsSource lists the generated types that carry the same counts.
type scaMetricsSource interface {
	restapi.ScaList200JSONResponseBody_Items_Metrics |
		restapi.ScaGet200JSONResponseBody_Metrics |
		restapi.ScaGet200JSONResponseBody_Project_Metrics |
		restapi.ScaComponents200JSONResponseBody_Items_Metrics
}

func mapSCAMetrics[M scaMetricsSource](src *M) *SCAMetrics {
	if src == nil {
		return nil
	}
	m := restapi.ScaList200JSONResponseBody_Items_Metrics(*src)
	return &SCAMetrics{
		Critical:             ptr.Deref(m.Critical, 0),
		High:                 ptr.Deref(m.High, 0),
		Medium:               ptr.Deref(m.Medium, 0),
		Low:                  ptr.Deref(m.Low, 0),
		Unassigned:           ptr.Deref(m.Unassigned, 0),
		Vulnerabilities:      ptr.Deref(m.Vulnerabilities, 0),
		Components:           ptr.Deref(m.Components, 0),
		VulnerableComponents: ptr.Deref(m.VulnerableComponents, 0),
	}
}

func mapSCAComponentList(resp *restapi.ScaComponentsResponse) *SCAComponentList {
	src := resp.JSON200
	out := &SCAComponentList{
		Status:     SCAStatus(src.Status),
		Items:      make([]SCAComponent, 0, len(src.Items)),
		TotalCount: src.TotalCount,
		Truncated:  src.Truncated,
	}
	for i := range src.Items {
		out.Items = append(out.Items, mapSCAComponent(&src.Items[i]))
	}
	return out
}

// mapSCAComponent does not map repositoryMeta.latestVersion or
// lastInheritedRiskScore: LatestVersion, Outdated and RiskScore stay empty.
func mapSCAComponent(src *restapi.ScaComponents200JSONResponseBody_Items_Item) SCAComponent {
	return SCAComponent{
		UUID:       src.Uuid,
		Name:       src.Name,
		Version:    src.Version,
		Group:      ptr.Deref(src.Group, ""),
		License:    ptr.Deref(src.License, ""),
		IsInternal: ptr.Deref(src.IsInternal, false),
		Metrics:    mapSCAMetrics(src.Metrics),
	}
}

func mapSCAFindingList(resp *restapi.ScaFindingsResponse) *SCAFindingList {
	src := resp.JSON200
	out := &SCAFindingList{
		Status:    SCAStatus(src.Status),
		Items:     make([]SCAFinding, 0, len(src.Items)),
		Truncated: src.Truncated,
	}
	for i := range src.Items {
		out.Items = append(out.Items, mapSCAFinding(&src.Items[i]))
	}
	return out
}

func mapSCAFinding(src *restapi.ScaFindings200JSONResponseBody_Items_Item) SCAFinding {
	f := SCAFinding{
		Component: SCAFindingComponent{
			UUID:    src.Component.Uuid,
			Name:    src.Component.Name,
			Version: ptr.Deref(src.Component.Version, ""),
			Group:   ptr.Deref(src.Component.Group, ""),
		},
		Vulnerability: SCAFindingVulnerability{
			VulnID:          src.Vulnerability.VulnId,
			Source:          src.Vulnerability.Source,
			Severity:        string(src.Vulnerability.Severity),
			CvssV3BaseScore: ptr.Deref(src.Vulnerability.CvssV3BaseScore, 0),
			CvssV2BaseScore: ptr.Deref(src.Vulnerability.CvssV2BaseScore, 0),
		},
		Analysis: SCAFindingAnalysis{
			State:        src.Analysis.State,
			IsSuppressed: src.Analysis.IsSuppressed,
		},
	}
	if src.Attribution != nil {
		f.Attribution = SCAFindingAttribution{
			AnalyzerIdentity: ptr.Deref(src.Attribution.AnalyzerIdentity, ""),
			AttributedOn:     int64(ptr.Deref(src.Attribution.AttributedOn, 0)),
		}
	}
	return f
}
