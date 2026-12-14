package portal

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

var codebaseConfig = newK8sResourceConfig("v2.edp.epam.com", "v1", "Codebase", "codebase", "codebases")

// ProjectService reads Projects through the Projects routes: one API call for
// each method. An empty namespace is not sent, and the Portal default applies.
type ProjectService struct {
	client    *restapi.ClientWithResponses
	namespace string
}

func NewProjectService(client *restapi.ClientWithResponses, namespace string) *ProjectService {
	return &ProjectService{client: client, namespace: namespace}
}

// ProjectQuery: an empty field and a nil Limit are not sent. Type and Limit are
// sent as given; the API checks them.
type ProjectQuery struct {
	Type   string
	Search string
	Limit  *int
	Cursor string
}

func (s *ProjectService) List(ctx context.Context, q ProjectQuery) (*ProjectPage, error) {
	params := &restapi.ProjectListParams{
		Namespace: optional(s.namespace),
		Search:    optional(q.Search),
		Limit:     q.Limit,
		Cursor:    optional(q.Cursor),
	}

	if q.Type != "" {
		params.Type = ptr.To(restapi.ProjectListParamsType(q.Type))
	}

	resp, err := s.client.ProjectListWithResponse(ctx, params)
	if err != nil {
		return nil, withContext(err, "listing projects")
	}

	return decodeTagged[ProjectPage](resp.StatusCode(), resp.Body, "project list")
}

func (s *ProjectService) Get(ctx context.Context, name string) (*Project, error) {
	resp, err := s.client.ProjectGetWithResponse(ctx, name,
		&restapi.ProjectGetParams{Namespace: optional(s.namespace)})
	if err != nil {
		return nil, withContext(err, "getting project %q", name)
	}

	return decodeTagged[Project](resp.StatusCode(), resp.Body, "project")
}

type Project struct {
	Name           string  `json:"name"`
	Namespace      string  `json:"namespace"`
	Type           *string `json:"type"`
	Language       *string `json:"language"`
	BuildTool      *string `json:"buildTool"`
	Framework      *string `json:"framework"`
	GitServer      *string `json:"gitServer"`
	GitURL         *string `json:"gitUrl"`
	DefaultBranch  *string `json:"defaultBranch"`
	CITool         *string `json:"ciTool"`
	VersioningType *string `json:"versioningType"`
	Status         *string `json:"status"`
	Message        *string `json:"message"`
	Available      bool    `json:"available"`
	PortalURL      *string `json:"portalUrl"`

	raw json.RawMessage
}

func (p *Project) UnmarshalJSON(b []byte) error {
	type fields Project

	var f fields
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}

	*p = Project(f)
	p.raw = slices.Clone(b)

	return nil
}

// MarshalJSON encodes the struct fields when no API response was decoded.
func (p Project) MarshalJSON() ([]byte, error) {
	if p.raw != nil {
		return p.raw, nil
	}

	type fields Project

	return json.Marshal(fields(p))
}

// ProjectPage: Items are sorted by name.
type ProjectPage struct {
	Items      []Project `json:"items"`
	NextCursor *string   `json:"nextCursor"`

	raw json.RawMessage
}

func (p *ProjectPage) UnmarshalJSON(b []byte) error {
	type fields ProjectPage

	var f fields
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}

	*p = ProjectPage(f)
	p.raw = slices.Clone(b)

	return nil
}

// MarshalJSON encodes the struct fields when no API response was decoded.
func (p ProjectPage) MarshalJSON() ([]byte, error) {
	if p.raw != nil {
		return p.raw, nil
	}

	type fields ProjectPage

	return json.Marshal(fields(p))
}

func stringVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}

	v, ok := m[key]
	if !ok {
		return ""
	}

	s, _ := v.(string)

	return s
}

// nonEmpty returns nil for an empty string, so a field the cluster does not
// set marshals as null.
func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

func availableVal(m map[string]any) bool {
	if m == nil {
		return false
	}

	v, ok := m["available"]
	if !ok {
		return false
	}

	b, _ := v.(bool)

	return b
}
