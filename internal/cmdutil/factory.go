// Package cmdutil provides shared CLI utilities, including the Factory dependency container.
package cmdutil

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/KubeRocketCI/cli/internal/auth"
	"github.com/KubeRocketCI/cli/internal/config"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/internal/token"
)

// DefaultHTTPTimeout caps every portal REST request. Must exceed the portal's
// 30s upstream client timeout so its 504 arrives before the client aborts as a
// transport error.
const DefaultHTTPTimeout = 45 * time.Second

// portalContractTimeout caps PortalContract, the token refresh included.
const portalContractTimeout = 10 * time.Second

var ErrPortalURLNotSet = errors.New("no portal URL configured")

// Factory holds lazy-func dependencies shared across all CLI commands.
// Config memoizes the first successful result and retries after a failure;
// TokenProvider, RestClient and Services memoize their first result, including
// an error.
// Set every field before NewCmdRoot builds the tree. Commands copy the func
// values when the tree is built; Services reads RestClient and Config on its
// first call and keeps the result. Set the config source through
// SetConfigResolver.
type Factory struct {
	IOStreams     *iostreams.IOStreams
	Config        func() (*config.Config, error)
	TokenProvider func() (auth.TokenProvider, error)
	RestClient    func() (*restapi.ClientWithResponses, error)

	// Services returns the portal services of the configured target over
	// RestClient, so it passes the same configuration gate.
	Services func() (*portal.Services, error)

	// PortalContract needs a portal URL and a token, not the configuration gate.
	PortalContract func(context.Context) (string, error)

	// Now is the clock that measures the duration of a pipeline run in progress
	// in a table. Default: time.Now.
	Now func() time.Time

	muCfg   sync.Mutex // guards resolve and cfg
	resolve func() (*config.Config, error)
	cfg     *config.Config // first successful resolve result
}

// New creates a Factory over ios, which must be non-nil.
// Every func field except Now resolves on first call, from a command's run
// function after Cobra has parsed flags. Config reads from the resolver set by
// SetConfigResolver and memoizes the first successful result.
func New(ios *iostreams.IOStreams) *Factory {
	f := &Factory{
		IOStreams: ios,
		Now:       time.Now,
		resolve: func() (*config.Config, error) {
			return nil, errors.New("config resolver not set")
		},
	}

	f.Config = func() (*config.Config, error) {
		f.muCfg.Lock()
		defer f.muCfg.Unlock()

		if f.cfg != nil {
			return f.cfg, nil
		}

		cfg, err := f.resolve()
		if err != nil {
			return nil, fmt.Errorf("loading config: %w", err)
		}

		f.cfg = cfg
		return f.cfg, nil
	}

	var (
		onceTP      sync.Once
		cachedTP    auth.TokenProvider
		cachedTPErr error
	)

	f.TokenProvider = func() (auth.TokenProvider, error) {
		onceTP.Do(func() {
			cfg, err := f.Config()
			if err != nil {
				cachedTPErr = err
				return
			}

			enc := token.NewAESEncryptor(cfg.KeyringService, cfg.ConfigDir, f.IOStreams.ErrOut)
			store := token.NewEncryptedStore(cfg.TokenPath, enc, f.IOStreams.ErrOut)
			cachedTP = auth.NewTokenProvider(store, cfg, f.IOStreams.ErrOut)
		})

		return cachedTP, cachedTPErr
	}

	var (
		onceRest      sync.Once
		cachedRest    *restapi.ClientWithResponses
		cachedRestErr error
	)

	f.RestClient = func() (*restapi.ClientWithResponses, error) {
		onceRest.Do(func() {
			cfg, err := f.Config()
			if err != nil {
				cachedRestErr = err
				return
			}

			if cfg.PortalURL == "" {
				cachedRestErr = ConfigNotSetError("portal URL", "", PortalURLOption, LoginHint)
				return
			}

			if err := portal.ValidatePortalURL(cfg.PortalURL); err != nil {
				cachedRestErr = err
				return
			}

			if cfg.ClusterName == "" {
				cachedRestErr = ConfigNotSetError("cluster name", "", ClusterNameOption, LoginHint)
				return
			}

			if err := checkNamespace(cfg); err != nil {
				cachedRestErr = err
				return
			}

			tp, err := f.TokenProvider()
			if err != nil {
				cachedRestErr = err
				return
			}

			bearerAuth := func(ctx context.Context, req *http.Request) error {
				tok, err := tp.GetToken(ctx)
				if err != nil {
					return fmt.Errorf("obtaining auth token: %w", err)
				}
				req.Header.Set("Authorization", "Bearer "+tok)
				return nil
			}

			cachedRest, cachedRestErr = portal.NewRestClient(
				cfg.PortalURL+"/rest",
				DefaultHTTPTimeout,
				restapi.WithRequestEditorFn(bearerAuth),
			)
		})

		return cachedRest, cachedRestErr
	}

	var (
		onceServices      sync.Once
		cachedServices    *portal.Services
		cachedServicesErr error
	)

	f.Services = func() (*portal.Services, error) {
		onceServices.Do(func() {
			client, err := f.RestClient()
			if err != nil {
				cachedServicesErr = err
				return
			}

			cfg, err := f.Config()
			if err != nil {
				cachedServicesErr = err
				return
			}

			cachedServices = portal.NewServices(client, portal.Target{
				PortalURL: cfg.PortalURL,
				Cluster:   cfg.ClusterName,
				Namespace: cfg.CommandNamespace(),
			})
		})

		return cachedServices, cachedServicesErr
	}

	f.PortalContract = func(ctx context.Context) (string, error) {
		cfg, err := f.Config()
		if err != nil {
			return "", err
		}

		if cfg.PortalURL == "" {
			return "", ErrPortalURLNotSet
		}

		if err := portal.ValidatePortalURL(cfg.PortalURL); err != nil {
			return "", err
		}

		tp, err := f.TokenProvider()
		if err != nil {
			return "", err
		}

		ctx, cancel := context.WithTimeout(ctx, portalContractTimeout)
		defer cancel()

		tok, err := tokenWithin(ctx, tp)
		if err != nil {
			return "", err
		}

		return portal.FetchContractVersion(ctx, cfg.PortalURL, tok)
	}

	return f
}

// tokenWithin is tp.GetToken that returns when ctx ends: the OS keyring read
// takes no context and can wait for an unlock prompt.
func tokenWithin(ctx context.Context, tp auth.TokenProvider) (string, error) {
	type result struct {
		token string
		err   error
	}

	done := make(chan result, 1)

	go func() {
		tok, err := tp.GetToken(ctx)
		done <- result{tok, err}
	}()

	select {
	case r := <-done:
		return r.token, r.err
	case <-ctx.Done():
		return "", fmt.Errorf("reading the session: %w", ctx.Err())
	}
}

func checkNamespace(cfg *config.Config) error {
	ns := cfg.CommandNamespace()

	switch {
	case cfg.NamespaceFlag != nil:
		return ValidateDNSLabel("--namespace", "namespace", ns)
	case ns == "":
		return ConfigNotSetError("namespace", "", NamespaceOption, LoginHint)
	}

	if err := ValidateDNSLabel(fmt.Sprintf("configured namespace %q", ns), "namespace", ns); err != nil {
		return ConfigNotSetError("namespace", err.Error(), NamespaceOption, LoginHint)
	}

	return nil
}

// SetConfigResolver sets the source Config reads from. Call before the first
// Config call; a value memoized earlier is kept.
func (f *Factory) SetConfigResolver(r func() (*config.Config, error)) {
	f.muCfg.Lock()
	defer f.muCfg.Unlock()

	f.resolve = r
}
