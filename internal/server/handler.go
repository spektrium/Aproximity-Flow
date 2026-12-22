// Package server wires the HTTP application.
package server

import (
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	"aproximity.dev/flow/internal/artifacts"
	"aproximity.dev/flow/internal/compiler"
	"aproximity.dev/flow/internal/deploy"
	"aproximity.dev/flow/internal/distribution"
	"aproximity.dev/flow/internal/engine"
	"aproximity.dev/flow/internal/git"
	"aproximity.dev/flow/internal/identity"
	"aproximity.dev/flow/internal/logs"
	"aproximity.dev/flow/internal/platform/buildinfo"
	"aproximity.dev/flow/internal/platform/config"
	"aproximity.dev/flow/internal/platform/db"
	"aproximity.dev/flow/internal/platform/features"
	"aproximity.dev/flow/internal/platform/health"
	"aproximity.dev/flow/internal/platform/httpx"
	"aproximity.dev/flow/internal/secretprovider"
	"aproximity.dev/flow/internal/tfstate"
	"aproximity.dev/flow/internal/variables"
	"aproximity.dev/flow/schemas"
)

// Options configures the HTTP application.
type Options struct {
	Config       config.Config
	Logger       *slog.Logger
	Store        health.Store
	Version      string
	Now          func() time.Time
	Draining     *atomic.Bool
	OpenAPI      []byte
	WebRoot      *os.Root
	Identity     *identity.Handler
	Compiler     *compiler.Handler
	Engine       *engine.Handler
	Logs         *logs.Handler
	Git          *git.Handler
	Variables    *variables.Handler
	Providers    *secretprovider.Handler
	Artifacts    *artifacts.Handler
	Distribution *distribution.Handler
	Deployments  *deploy.Handler
	States       *tfstate.Handler
}

// NewHandler builds the public HTTP handler.
func NewHandler(opts Options) http.Handler {
	if opts.Version == "" {
		opts.Version = buildinfo.Version
	}
	if len(opts.OpenAPI) == 0 {
		opts.OpenAPI = schemas.OpenAPI
	}
	draining := opts.Draining
	if draining == nil {
		draining = &atomic.Bool{}
	}
	source := strings.TrimSpace(opts.Config.SourceURL)
	if source == "" {
		source = buildinfo.Offer()
	}
	probes := health.Handler{Service: health.Service{
		Store:          opts.Store,
		Version:        opts.Version,
		Revision:       buildinfo.Revision,
		Channel:        buildinfo.Channel,
		SourceURL:      source,
		RequiredSchema: db.RequiredSchema,
		RunnerProtocol: engine.CurrentProtocolVersion,
		ModuleABIMin:   1,
		ModuleABIMax:   engine.ModuleABIMax,
		Now:            opts.Now,
		Timeout:        opts.Config.ReadyTimeout,
		Draining:       draining.Load,
		Log:            opts.Logger,
	}}
	catalog := features.Handler{PrivateJobDataEnabled: opts.Artifacts.PrivateEnabled()}
	if opts.States != nil {
		catalog.StateStorageEnabled = opts.States.Store.Enabled()
	}

	r := chi.NewRouter()
	r.Use(httpx.RequestIDMiddleware)
	r.Use(httpx.SecurityHeaders(opts.Config.Environment == config.EnvProduction))
	r.Use(httpx.Recover(opts.Logger))
	r.Use(httpx.AccessLog(opts.Logger))

	r.Get("/healthz", probes.Liveness)
	r.Get("/readyz", probes.Readiness)
	r.MethodNotAllowed(httpx.MethodNotAllowed)
	r.Route("/api/v1", func(api chi.Router) {
		api.Get("/features", catalog.List)
		if opts.Identity != nil {
			opts.Identity.Mount(api)
		}
		if opts.Compiler != nil {
			opts.Compiler.Mount(api)
		}
		if opts.Engine != nil {
			opts.Engine.Mount(api)
		}
		if opts.Logs != nil {
			opts.Logs.Mount(api)
		}
		if opts.Git != nil {
			opts.Git.Mount(api)
		}
		if opts.Variables != nil {
			opts.Variables.Mount(api)
		}
		if opts.Providers != nil {
			opts.Providers.Mount(api)
		}
		if opts.Artifacts != nil {
			opts.Artifacts.Mount(api)
		}
		if opts.Distribution != nil {
			opts.Distribution.Mount(api)
		}
		if opts.States != nil {
			opts.States.Mount(api)
		}
		if opts.Deployments != nil {
			opts.Deployments.Mount(api)
		}
		api.Get("/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(opts.OpenAPI)
		})
		api.NotFound(httpx.NotFound)
		api.MethodNotAllowed(httpx.MethodNotAllowed)
	})
	r.Group(func(protocol chi.Router) {
		protocol.Use(runnerProtocol(opts.Config))
		if opts.Engine != nil {
			opts.Engine.MountProtocol(protocol)
		}
		if opts.Logs != nil {
			opts.Logs.MountProtocol(protocol)
		}
		if opts.Artifacts != nil {
			opts.Artifacts.MountProtocol(protocol)
		}
		if opts.Distribution != nil {
			opts.Distribution.MountProtocol(protocol)
		}
	})
	if opts.Git != nil {
		opts.Git.MountProtocol(r)
	}

	if opts.WebRoot != nil {
		static := staticHandler{root: opts.WebRoot}
		r.NotFound(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				httpx.MethodNotAllowed(w, r)
				return
			}
			static.ServeHTTP(w, r)
		})
	} else {
		r.NotFound(httpx.NotFound)
	}
	return r
}

type staticHandler struct {
	root *os.Root
}

func (s staticHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "." || name == "" {
		s.serveFile(w, r, "index.html")
		return
	}
	if strings.ContainsAny(name, `\`+"\x00") || strings.HasPrefix(name, ".") || strings.Contains(name, "/.") {
		httpx.NotFound(w, r)
		return
	}
	file, err := s.root.Open(name)
	if err != nil {
		if hasExtension(name) {
			httpx.NotFound(w, r)
			return
		}
		s.serveFile(w, r, "index.html")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		if hasExtension(name) {
			httpx.NotFound(w, r)
			return
		}
		s.serveFile(w, r, "index.html")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", cacheControl(name))
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func (s staticHandler) serveFile(w http.ResponseWriter, r *http.Request, name string) {
	file, err := s.root.Open(name)
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.IsDir() {
		httpx.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

func hasExtension(name string) bool {
	base := path.Base(name)
	return strings.Contains(base, ".")
}

func cacheControl(name string) string {
	if name == "index.html" {
		return "no-cache"
	}
	return "public, max-age=3600"
}

// OpenWebRoot opens a directory confined to itself.
func OpenWebRoot(dir string) (*os.Root, error) {
	if dir == "" {
		return nil, nil
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, fs.ErrNotExist
	}
	return os.OpenRoot(dir)
}
