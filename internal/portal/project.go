package portal

import (
	"context"
	"encoding/json"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

// ProjectQuery: the API checks Type.
type ProjectQuery struct {
	Type   string
	Search string
	PageQuery
}

func (s *ProjectService) List(ctx context.Context, q ProjectQuery) (*ProjectPage, error) {
	params := &restapi.ProjectListParams{
		Namespace: s.namespaceParam(),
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
		&restapi.ProjectGetParams{Namespace: s.namespaceParam()})
	if err != nil {
		return nil, withContext(err, "getting project %q", name)
	}

	return decodeTagged[Project](resp.StatusCode(), resp.Body, "project")
}

// defaultBranch is the defaultBranch of the project read. A 404 without a
// Portal message gives notFound; a project without a default branch gives
// noDefaultBranch; any other read error is returned as is.
func (s *ProjectService) defaultBranch(
	ctx context.Context, name string, notFound, noDefaultBranch error,
) (string, error) {
	project, err := s.Get(ctx, name)
	if IsUntaggedNotFound(err) {
		return "", notFound
	}

	if err != nil {
		return "", err
	}

	branch := ptr.Deref(project.DefaultBranch, "")
	if branch == "" {
		return "", noDefaultBranch
	}

	return branch, nil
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

	return decodeAnswer(b, (*fields)(p), &p.raw)
}

func (p Project) MarshalJSON() ([]byte, error) {
	type fields Project

	return encodeAnswer(p.raw, fields(p))
}

// ProjectPage: Items are sorted by name.
type ProjectPage struct {
	Items      []Project `json:"items"`
	NextCursor *string   `json:"nextCursor"`

	raw json.RawMessage
}

func (p *ProjectPage) UnmarshalJSON(b []byte) error {
	type fields ProjectPage

	return decodeAnswer(b, (*fields)(p), &p.raw)
}

func (p ProjectPage) MarshalJSON() ([]byte, error) {
	type fields ProjectPage

	return encodeAnswer(p.raw, fields(p))
}
