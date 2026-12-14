package portal

import "encoding/json"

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

func (d Deployment) MarshalJSON() ([]byte, error) {
	type fields Deployment

	return encodeAnswer(d.raw, fields(d))
}

func (p *DeploymentPage) UnmarshalJSON(b []byte) error {
	type fields DeploymentPage

	return decodeAnswer(b, (*fields)(p), &p.raw)
}

func (p DeploymentPage) MarshalJSON() ([]byte, error) {
	type fields DeploymentPage

	return encodeAnswer(p.raw, fields(p))
}
