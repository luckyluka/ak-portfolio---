package main

import (
	"embed"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

//go:embed static
var staticFS embed.FS

//go:embed templates
var templatesFS embed.FS

type config struct {
	addr     string
	siteURL  string
	smtpHost string
	smtpPort string
	smtpUser string
	smtpPass string
	mailTo   string
	mailFrom string
	logFile  string
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadConfig() config {
	addr := env("ADDR", ":8080")

	return config{
		addr:     addr,
		siteURL:  strings.TrimRight(env("SITE_URL", "http://localhost"+addr), "/"),
		smtpHost: env("SMTP_HOST", ""),
		smtpPort: env("SMTP_PORT", "587"),
		smtpUser: env("SMTP_USER", ""),
		smtpPass: env("SMTP_PASS", ""),
		mailTo:   env("MAIL_TO", ""),
		mailFrom: env("MAIL_FROM", env("SMTP_USER", "")),
		logFile:  env("MESSAGES_FILE", "messages.jsonl"),
	}
}

type server struct {
	cfg     config
	static  fs.FS
	tmpl    *template.Template
	ver     string
	mu      sync.Mutex
	lastHit map[string]time.Time
	fileMu  sync.Mutex

	siteData template.JS
}

func newServer(cfg config) (*server, error) {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		return nil, err
	}

	s := &server{cfg: cfg, static: sub, lastHit: map[string]time.Time{}}

	if err := s.loadPages(); err != nil {
		return nil, err
	}

	return s, nil
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", s.pageHandler("home"))
	for _, rt := range routes[1:] {
		mux.HandleFunc("GET "+rt.Path, s.pageHandler(rt.State))
	}

	mux.HandleFunc("GET /sitemap.xml", s.handleSitemap)
	mux.HandleFunc("GET /robots.txt", s.handleRobots)
	mux.HandleFunc("/api/contact", s.handleContact)

	mux.Handle("/", s.fallback(cacheStatic(http.FileServer(http.FS(s.static)))))

	return secure(mux)
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Content-Security-Policy",
			"default-src 'self'; "+
				"style-src 'self' https://fonts.googleapis.com; "+
				"font-src https://fonts.gstatic.com; "+
				"img-src 'self' data:; "+
				"connect-src 'self'; "+
				"frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

// Files requested with ?v=<hash> are immutable; everything else revalidates
// after an hour.
func cacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	cfg := loadConfig()

	s, err := newServer(cfg)
	if err != nil {
		log.Fatal(err)
	}

	srv := &http.Server{
		Addr:              cfg.addr,
		Handler:           s.handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	mode := "file (" + cfg.logFile + ")"
	if cfg.smtpHost != "" {
		mode = "smtp (" + cfg.smtpHost + ")"
	}
	log.Printf("listening on %s, site url %s, contact delivery: %s", cfg.addr, cfg.siteURL, mode)

	log.Fatal(srv.ListenAndServe())
}
