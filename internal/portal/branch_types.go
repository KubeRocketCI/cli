package portal

import (
	"encoding/json"
	"errors"
	"slices"
)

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

func (b *Branch) UnmarshalJSON(data []byte) error {
	type fields Branch

	var f fields
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}

	*b = Branch(f)
	b.raw = slices.Clone(data)

	return nil
}

func (b Branch) MarshalJSON() ([]byte, error) {
	if b.raw == nil {
		return nil, errors.New("branch: no API response to encode")
	}

	return b.raw, nil
}

type BranchPage struct {
	Items      []Branch `json:"items"`
	NextCursor *string  `json:"nextCursor"`

	raw json.RawMessage
}

func (p *BranchPage) UnmarshalJSON(data []byte) error {
	type fields BranchPage

	var f fields
	if err := json.Unmarshal(data, &f); err != nil {
		return err
	}

	*p = BranchPage(f)
	p.raw = slices.Clone(data)

	return nil
}

func (p BranchPage) MarshalJSON() ([]byte, error) {
	if p.raw == nil {
		return nil, errors.New("branch page: no API response to encode")
	}

	return p.raw, nil
}
