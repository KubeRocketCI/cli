package portal

import (
	"encoding/json"
	"slices"
)

// Deployment: Environments are names, sorted by Environment.Order, then name.
type Deployment struct {
	Name         string   `json:"name"`
	Namespace    string   `json:"namespace"`
	Description  *string  `json:"description"`
	Projects     []string `json:"projects"`
	Environments []string `json:"environments"`
	Status       *string  `json:"status"`
	Message      *string  `json:"message"`
	Available    bool     `json:"available"`
	PortalURL    *string  `json:"portalUrl"`

	raw json.RawMessage
}

type DeploymentPage struct {
	Items      []Deployment `json:"items"`
	NextCursor *string      `json:"nextCursor"`

	raw json.RawMessage
}

func (d *Deployment) UnmarshalJSON(b []byte) error {
	type fields Deployment

	return decodeAnswer(b, (*fields)(d), &d.raw)
}

// MarshalJSON encodes the struct fields when no API answer was decoded.
func (d Deployment) MarshalJSON() ([]byte, error) {
	if d.raw != nil {
		return d.raw, nil
	}

	type fields Deployment

	return json.Marshal(fields(d))
}

func (p *DeploymentPage) UnmarshalJSON(b []byte) error {
	type fields DeploymentPage

	return decodeAnswer(b, (*fields)(p), &p.raw)
}

// MarshalJSON encodes the struct fields when no API answer was decoded.
func (p DeploymentPage) MarshalJSON() ([]byte, error) {
	if p.raw != nil {
		return p.raw, nil
	}

	type fields DeploymentPage

	return json.Marshal(fields(p))
}

// decodeAnswer: fields must have no UnmarshalJSON of its own, else it recurses.
func decodeAnswer(b []byte, fields any, raw *json.RawMessage) error {
	if err := json.Unmarshal(b, fields); err != nil {
		return err
	}

	*raw = slices.Clone(b)

	return nil
}
