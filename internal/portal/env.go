package portal

import (
	"context"
	"fmt"
	"strings"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

// EnvService reads the Stages of a deployment and the resources of their
// environments through the resource routes.
type EnvService struct {
	client      *restapi.ClientWithResponses
	clusterName string
	namespace   string
}

// NewEnvService creates an EnvService for the given cluster and namespace.
func NewEnvService(client *restapi.ClientWithResponses, clusterName, namespace string) *EnvService {
	return &EnvService{client: client, clusterName: clusterName, namespace: namespace}
}

func (s *EnvService) listBody(rc restapi.K8sListJSONBody, labels map[string]string) restapi.K8sListJSONRequestBody {
	return buildK8sListBody(s.clusterName, s.namespace, rc, labels)
}

// envTarget is what one (deployment, env) pair resolves to: its Stage and the
// projects its deployment registers.
type envTarget struct {
	stage    k8sItem
	projects []string
}

func (s *EnvService) stagesOf(ctx context.Context, deployment string) (*restapi.K8sListResponse, error) {
	resp, err := s.client.K8sListWithResponse(ctx, s.listBody(stageResourceConfig, map[string]string{
		labelCDPipelineName: deployment,
	}))
	if err != nil {
		return nil, withContext(err, "listing stages for deployment %q", deployment)
	}

	return resp, checkResponse(resp.StatusCode(), resp.Body)
}

// pipelineOf gets the CDPipeline of one deployment. A missing one is
// ErrDeploymentNotFound.
func (s *EnvService) pipelineOf(ctx context.Context, deployment string) (*restapi.K8sGetResponse, error) {
	ns := s.namespace
	body := restapi.K8sGetJSONRequestBody{
		ClusterName:    s.clusterName,
		Namespace:      &ns,
		Name:           deployment,
		ResourceConfig: cdPipelineResourceConfig.ResourceConfig,
	}

	resp, err := s.client.K8sGetWithResponse(ctx, body)
	if err != nil {
		return nil, withContext(err, "getting deployment %q", deployment)
	}

	if err := checkResponse(resp.StatusCode(), resp.Body); err != nil {
		if IsUntaggedNotFound(err) {
			return nil, ErrDeploymentNotFound
		}

		return nil, err
	}

	return resp, nil
}

// pickTarget picks the Stage whose spec.name is env among the Stages of a
// deployment and reads the registered apps of its CDPipeline. It reports false
// when no Stage has that name.
func pickTarget(stages *restapi.K8sListResponse, pipeline *restapi.K8sGetResponse, env string) (envTarget, bool) {
	for _, it := range stages.JSON200.Items {
		if stringVal(ptr.Deref(it.Spec, nil), "name") != env {
			continue
		}

		registered := stringSliceVal(ptr.Deref(pipeline.JSON200.Spec, nil), "applications")

		return envTarget{stage: it, projects: registered}, true
	}

	return envTarget{}, false
}

// resolveTarget lists the Stages of deployment and gets its CDPipeline in
// parallel, then picks the Stage of env. It reports false when no Stage has
// that name. A CDPipeline error is reported before a Stage list error.
func (s *EnvService) resolveTarget(ctx context.Context, deployment, env string) (envTarget, bool, error) {
	var (
		stageResp    *restapi.K8sListResponse
		pipelineResp *restapi.K8sGetResponse
	)

	err := fanOut(ctx,
		func(ctx context.Context) (err error) {
			pipelineResp, err = s.pipelineOf(ctx, deployment)

			return err
		},
		func(ctx context.Context) (err error) {
			stageResp, err = s.stagesOf(ctx, deployment)

			return err
		},
	)
	if err != nil {
		return envTarget{}, false, err
	}

	target, found := pickTarget(stageResp, pipelineResp, env)

	return target, found, nil
}

// appFields carries the dynamic fields extracted from one ArgoCD Application
// item.
type appFields struct {
	Status      *string
	Sync        *string
	Version     *string
	ImageTag    *string
	ImageDigest *string
	IngressURLs []string
	ArgocdURL   *string
	DeployedAt  *string
	Conditions  []AppCondition
	Operation   *AppOperation
}

// extractAppFields shapes one Application's spec/status/labels into an
// appFields value.
func extractAppFields(item k8sItem) appFields {
	spec := ptr.Deref(item.Spec, nil)
	status := ptr.Deref(item.Status, nil)
	labels := ptr.Deref(item.Metadata.Labels, nil)
	summary := deepGet(status, "summary")

	var out appFields

	if v := stringVal(deepGet(status, "health"), "status"); v != "" {
		l := strings.ToLower(v)
		out.Status = &l
	}

	if v := stringVal(deepGet(status, "sync"), "status"); v != "" {
		l := strings.ToLower(v)
		out.Sync = &l
	}

	tag, repo := helmImageFields(spec)

	if v, ok := deployedVersion(spec, tag); ok {
		out.Version = &v
	}

	out.ImageTag = nonEmpty(tag)

	if v, ok := imageDigest(repo, summary); ok {
		out.ImageDigest = &v
	}

	out.IngressURLs = stringSliceVal(summary, "externalURLs")

	if u, ok := argocdURL(labels); ok {
		out.ArgocdURL = &u
	}

	out.DeployedAt = nonEmpty(stringVal(deepGet(status, "operationState"), "finishedAt"))
	out.Conditions = appConditions(status)
	out.Operation = appOperation(status)

	return out
}

// appConditions maps status.conditions[] of an Application to AppCondition
// entries. The result is never nil so JSON emits [] for an Application
// without conditions.
func appConditions(status map[string]any) []AppCondition {
	raw := sliceVal(status, "conditions")
	out := make([]AppCondition, 0, len(raw))

	for _, entry := range raw {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}

		out = append(out, AppCondition{
			Type:               stringVal(m, "type"),
			Message:            stringVal(m, "message"),
			LastTransitionTime: nonEmpty(stringVal(m, "lastTransitionTime")),
		})
	}

	return out
}

// appOperation maps status.operationState of an Application to an
// AppOperation, nil when the Application has never been synced.
func appOperation(status map[string]any) *AppOperation {
	op := deepGet(status, "operationState")
	if len(op) == 0 {
		return nil
	}

	return &AppOperation{
		Phase:      stringVal(op, "phase"),
		Message:    nonEmpty(stringVal(op, "message")),
		StartedAt:  nonEmpty(stringVal(op, "startedAt")),
		FinishedAt: nonEmpty(stringVal(op, "finishedAt")),
	}
}

// deployedVersion derives the user-facing "deployed version" string from the
// Application spec. Prefers the pre-extracted helm `image.tag` parameter
// (from helmImageFields), then falls back to the first source's
// targetRevision (last path segment).
func deployedVersion(spec map[string]any, tag string) (string, bool) {
	if tag != "" {
		return tag, true
	}

	if sources := sliceVal(spec, "sources"); len(sources) > 0 {
		if first, ok := sources[0].(map[string]any); ok {
			if rev := stringVal(first, "targetRevision"); rev != "" {
				return lastPathSegment(rev), true
			}
		}
	}

	if rev := stringVal(deepGet(spec, "source"), "targetRevision"); rev != "" {
		return lastPathSegment(rev), true
	}

	return "", false
}

// helmImageFields walks `spec.sources[*].helm.parameters` and `spec.source.
// helm.parameters` once, extracting `image.tag` and `image.repository` in a
// single pass. Returns the first non-empty values found per key.
func helmImageFields(spec map[string]any) (tag, repo string) {
	scan := func(helm map[string]any) {
		if helm == nil {
			return
		}

		if tag == "" {
			if v, ok := paramValue(helm, "image.tag"); ok {
				tag = v
			}
		}

		if repo == "" {
			if v, ok := paramValue(helm, "image.repository"); ok {
				repo = v
			}
		}
	}

	if sources := sliceVal(spec, "sources"); len(sources) > 0 {
		for _, raw := range sources {
			src, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			scan(deepGet(src, "helm"))
			if tag != "" && repo != "" {
				break
			}
		}

		if tag != "" && repo != "" {
			return tag, repo
		}
	}

	scan(deepGet(spec, "source", "helm"))

	return tag, repo
}

// imageDigest matches the first entry of `status.summary.images[]` whose
// repository (substring before the digest separator) matches the helm
// `image.repository` parameter. Returns the full `sha256:...` tail and
// ok=true.
func imageDigest(repo string, summary map[string]any) (string, bool) {
	if repo == "" {
		return "", false
	}

	images := stringSliceVal(summary, "images")
	for _, img := range images {
		// Argo summary entries look like "<repo>:<tag>@sha256:<hex>" or just
		// "<repo>@sha256:<hex>". Anchor the prefix match on a separator so
		// "registry/foo" does not falsely match "registry/foo-bar:…".
		if !strings.HasPrefix(img, repo) {
			continue
		}

		rest := img[len(repo):]
		if rest == "" || (rest[0] != ':' && rest[0] != '@') {
			continue
		}

		if idx := strings.Index(rest, "@"); idx >= 0 && idx+1 < len(rest) {
			return rest[idx+1:], true
		}
	}

	return "", false
}

func lastPathSegment(s string) string {
	if idx := strings.LastIndex(s, "/"); idx >= 0 {
		return s[idx+1:]
	}
	return s
}

// paramValue looks up a parameter by name in a helm spec
// (`helm.parameters[name == <name>].value`). Returns the value + ok flag.
func paramValue(helm map[string]any, name string) (string, bool) {
	params := sliceVal(helm, "parameters")
	if params == nil {
		return "", false
	}

	m := findSliceItem(params, "name", name)
	if m == nil {
		return "", false
	}

	if v := stringVal(m, "value"); v != "" {
		return v, true
	}

	return "", false
}

// argocdURL constructs the relative path to the Argo Application detail page.
// Returns ("", false) when any of the three required label values are absent,
// so callers can leave the field null instead of emitting a broken URL.
func argocdURL(labels map[string]string) (string, bool) {
	pipeline, ok1 := labels[labelPipeline]
	stage, ok2 := labels[labelStage]
	app, ok3 := labels[labelAppName]

	if !ok1 || !ok2 || !ok3 || pipeline == "" || stage == "" || app == "" {
		return "", false
	}

	// Consumers compose this with their own base URL.
	return fmt.Sprintf("/applications/%s-%s-%s", pipeline, stage, app), true
}
