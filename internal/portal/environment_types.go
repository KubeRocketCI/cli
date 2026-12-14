package portal

import (
	"encoding/json"
	"slices"
)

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

	var f fields
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}

	*e = Environment(f)
	e.raw = slices.Clone(b)

	return nil
}

// MarshalJSON encodes the struct fields when no API response was decoded.
func (e Environment) MarshalJSON() ([]byte, error) {
	if e.raw != nil {
		return e.raw, nil
	}

	type fields Environment

	return json.Marshal(fields(e))
}

func (p *EnvironmentPage) UnmarshalJSON(b []byte) error {
	type fields EnvironmentPage

	var f fields
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}

	*p = EnvironmentPage(f)
	p.raw = slices.Clone(b)

	return nil
}

// MarshalJSON encodes the struct fields when no API response was decoded.
func (p EnvironmentPage) MarshalJSON() ([]byte, error) {
	if p.raw != nil {
		return p.raw, nil
	}

	type fields EnvironmentPage

	return json.Marshal(fields(p))
}
