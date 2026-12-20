package portal

import "encoding/json"

type Environment struct {
	Name           string                   `json:"name"`
	Deployment     string                   `json:"deployment"`
	Order          int                      `json:"order"`
	Cluster        *string                  `json:"cluster"`
	Namespace      *string                  `json:"namespace"`
	TriggerType    *string                  `json:"triggerType"`
	DeployPipeline *string                  `json:"deployPipeline"`
	CleanPipeline  *string                  `json:"cleanPipeline"`
	QualityGates   []EnvironmentQualityGate `json:"qualityGates"`
	Status         *string                  `json:"status"`
	Message        *string                  `json:"message"`
	Available      bool                     `json:"available"`
	PortalURL      *string                  `json:"portalUrl"`

	raw json.RawMessage
}

// EnvironmentQualityGate: AutotestProject and AutotestBranch are nil for a
// gate with no autotests.
type EnvironmentQualityGate struct {
	Type            string  `json:"type"`
	Name            string  `json:"name"`
	AutotestProject *string `json:"autotestProject"`
	AutotestBranch  *string `json:"autotestBranch"`
}

type EnvironmentPage struct {
	Items      []Environment `json:"items"`
	NextCursor *string       `json:"nextCursor"`

	raw json.RawMessage
}

// EnvProjectsPayload is the envelope `data` block of
// `krci env projects <deployment> <env>`.
type EnvProjectsPayload struct {
	Projects []EnvProject `json:"projects"`
}

// EnvProject is one row of the deployed state route. Deployed is false, and
// DeployedVersion nil, for a Project with no Argo CD application or one that
// names no version. Health and Sync keep the case of Argo CD.
type EnvProject struct {
	Project         string                   `json:"project"`
	Deployed        bool                     `json:"deployed"`
	DeployedVersion *string                  `json:"deployedVersion"`
	Health          *string                  `json:"health"`
	Sync            *string                  `json:"sync"`
	CustomValues    bool                     `json:"customValues"`
	ImageDigest     *string                  `json:"imageDigest"`
	VersionSource   *EnvProjectVersionSource `json:"versionSource"`
	LatestVersion   *string                  `json:"latestVersion"`
	StableVersion   *string                  `json:"stableVersion"`
	Operation       *EnvProjectOperation     `json:"operation"`
	Conditions      []AppCondition           `json:"conditions"`
	IngressURLs     []string                 `json:"ingressUrls"`
	ArgocdURL       *string                  `json:"argocdUrl"`
	DeployedAt      *string                  `json:"deployedAt"`

	raw json.RawMessage
}

// EnvProjectVersionSource has one field set: the Branch the Project is built
// from, or the previous Environment.
type EnvProjectVersionSource struct {
	Branch      *string `json:"branch,omitempty"`
	Environment *string `json:"environment,omitempty"`
}

// EnvProjectOperation is the last Argo CD operation of a Project. FinishedAt
// is nil while it runs.
type EnvProjectOperation struct {
	Phase      *string `json:"phase"`
	Message    *string `json:"message"`
	StartedAt  *string `json:"startedAt"`
	FinishedAt *string `json:"finishedAt"`
}

func (p *EnvProject) UnmarshalJSON(b []byte) error {
	type fields EnvProject

	return decodeAnswer(b, (*fields)(p), &p.raw)
}

func (p EnvProject) MarshalJSON() ([]byte, error) {
	type fields EnvProject

	return encodeAnswer(p.raw, fields(p))
}

func (e *Environment) UnmarshalJSON(b []byte) error {
	type fields Environment

	return decodeAnswer(b, (*fields)(e), &e.raw)
}

func (e Environment) MarshalJSON() ([]byte, error) {
	type fields Environment

	return encodeAnswer(e.raw, fields(e))
}

func (p *EnvironmentPage) UnmarshalJSON(b []byte) error {
	type fields EnvironmentPage

	return decodeAnswer(b, (*fields)(p), &p.raw)
}

func (p EnvironmentPage) MarshalJSON() ([]byte, error) {
	type fields EnvironmentPage

	return encodeAnswer(p.raw, fields(p))
}
