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
