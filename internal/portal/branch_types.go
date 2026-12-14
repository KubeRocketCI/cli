package portal

import "encoding/json"

// Branch: Stale is nil when the Portal omits it (contract before 2.6.0).
type Branch struct {
	Name                string  `json:"name"`
	Project             string  `json:"project"`
	Default             bool    `json:"default"`
	Release             bool    `json:"release"`
	Version             *string `json:"version"`
	BuildPipeline       *string `json:"buildPipeline"`
	ReviewPipeline      *string `json:"reviewPipeline"`
	SecurityPipeline    *string `json:"securityPipeline"`
	LastSuccessfulBuild *string `json:"lastSuccessfulBuild"`
	Status              *string `json:"status"`
	Message             *string `json:"message"`
	Available           bool    `json:"available"`
	Stale               *bool   `json:"stale"`
	PortalURL           *string `json:"portalUrl"`

	raw json.RawMessage
}

func (br *Branch) UnmarshalJSON(b []byte) error {
	type fields Branch

	return decodeAnswer(b, (*fields)(br), &br.raw)
}

func (br Branch) MarshalJSON() ([]byte, error) {
	type fields Branch

	return encodeAnswer(br.raw, fields(br))
}

type BranchPage struct {
	Items      []Branch `json:"items"`
	NextCursor *string  `json:"nextCursor"`

	raw json.RawMessage
}

func (p *BranchPage) UnmarshalJSON(b []byte) error {
	type fields BranchPage

	return decodeAnswer(b, (*fields)(p), &p.raw)
}

func (p BranchPage) MarshalJSON() ([]byte, error) {
	type fields BranchPage

	return encodeAnswer(p.raw, fields(p))
}
