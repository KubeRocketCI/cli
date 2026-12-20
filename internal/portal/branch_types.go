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

type FoundBranch struct {
	Branch
	// LastBuildRun is nil when the Branch has no Build run or the run could not be read.
	LastBuildRun *PipelineRunBasic `json:"lastBuildRun"`
}

// branchFields is Branch without its JSON methods, which FoundBranch would promote.
type branchFields Branch

func (b *FoundBranch) UnmarshalJSON(data []byte) error {
	var run struct {
		LastBuildRun *PipelineRunBasic `json:"lastBuildRun"`
	}

	if err := json.Unmarshal(data, &b.Branch); err != nil {
		return err
	}

	if err := json.Unmarshal(data, &run); err != nil {
		return err
	}

	b.LastBuildRun = run.LastBuildRun

	return nil
}

func (b FoundBranch) MarshalJSON() ([]byte, error) {
	if b.raw != nil {
		return b.raw, nil
	}

	return json.Marshal(struct {
		branchFields
		LastBuildRun *PipelineRunBasic `json:"lastBuildRun"`
	}{branchFields(b.Branch), b.LastBuildRun})
}

type BranchFindPage struct {
	Items      []FoundBranch `json:"items"`
	NextCursor *string       `json:"nextCursor"`
	Archive    string        `json:"archive"`

	raw json.RawMessage
}

func (p *BranchFindPage) UnmarshalJSON(b []byte) error {
	type fields BranchFindPage

	return decodeAnswer(b, (*fields)(p), &p.raw)
}

func (p BranchFindPage) MarshalJSON() ([]byte, error) {
	type fields BranchFindPage

	return encodeAnswer(p.raw, fields(p))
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
