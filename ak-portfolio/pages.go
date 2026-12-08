package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// route is one section of the accordion. Every route is a real URL that the
// server renders in full, so crawlers, link previews and no-JS visitors all
// get the right content. The client script only enhances navigation.
type route struct {
	State string `json:"state"`
	Path  string `json:"path"`
	Num   string `json:"num"`
	Title string `json:"title"`
	Desc  string `json:"desc"`
}

var routes = []route{
	{
		State: "home", Path: "/", Num: "/00",
		Title: "Ana Kavčič – oblikovalka grafičnih in interaktivnih komunikacij",
		Desc:  "Samostojna oblikovalka iz Tolmina: celostne grafične podobe, tiskovine, publikacije in digitalno oblikovanje. Delam v živo ali na daljavo.",
	},
	{
		State: "about", Path: "/o-meni", Num: "/01",
		Title: "O meni · Ana Kavčič, oblikovalka iz Tolmina",
		Desc:  "Več kot deset let oblikujem vidna sporočila za manjša podjetja, obrtnike in ustvarjalce. Spoznajte, kako delam in kaj lahko ustvariva skupaj.",
	},
	{
		State: "work", Path: "/delo", Num: "/02",
		Title: "Delo · portfelj Ane Kavčič",
		Desc:  "Izbrani projekti: celostna grafična podoba, oblikovanje publikacij in tiskovin ter vsebin za družbena omrežja.",
	},
	{
		State: "ask", Path: "/vprasaj", Num: "/03",
		Title: "Kontakt · Ana Kavčič",
		Desc:  "Imate idejo ali jo šele iščete? Napišite mi, skupaj ugotoviva, kaj potrebujete.",
	},
}

func routeByState(state string) (route, bool) {
	for _, r := range routes {
		if r.State == state {
			return r, true
		}
	}
	return route{}, false
}

func routeByPath(p string) (route, bool) {
	for _, r := range routes {
		if r.Path == p {
			return r, true
		}
	}
	return route{}, false
}

// project is one portfolio item. The first one is rendered into the HTML;
// the client script cycles through the rest.
type project struct {
	Title string `json:"title"`
	SL    string `json:"sl"`
	EN    string `json:"en"`
	Image string `json:"image"`
	Alt   string `json:"alt"`
}

var projects = []project{
	{
		Title: "Bar Boem",
		SL:    "Oblikovanje publikacije /",
		EN:    "Publication design",
		Image: "brosura.jpg",
		Alt:   "Bar Boem – razprte strani oblikovane publikacije",
	},
	{
		Title: "Musica Emonika",
		SL:    "Celostna grafična podoba, oblikovanje tiskovin in vsebin za družbena omrežja /",
		EN:    "Brand identity, print and social media design",
		Image: "mozart_plakat.jpg",
		Alt:   "Musica Emonika – koncertni plakat na mestni svetlobni vitrini",
	},
	{
		Title: "Ni vse Virus",
		SL:    "Oblikovanje publikacije /",
		EN:    "Publication design",
		Image: "virus.jpg",
		Alt:   "Ni vse Virus – razprte strani oblikovane publikacije",
	},
}

type pageData struct {
	State     string
	Num       string
	Title     string
	Desc      string
	Canonical string
	OGImage   string
	Ver       string
	NoIndex   bool
	First     project
	JSONLD    template.JS
	SiteData  template.JS
}

// panelClass returns the class suffix a panel gets for the current state.
func panelClass(state, panel string) string {
	switch {
	case state == panel:
		return " active"
	case state != "home" && panel != "home":
		return " collapsed"
	}
	return ""
}

func (s *server) loadPages() error {
	t, err := template.New("index.html.tmpl").
		Funcs(template.FuncMap{"panelClass": panelClass}).
		ParseFS(templatesFS, "templates/index.html.tmpl")
	if err != nil {
		return err
	}
	s.tmpl = t

	// Cache-busting version from the CSS + JS contents.
	h := sha256.New()
	for _, name := range []string{"style.css", "script.js"} {
		b, err := fs.ReadFile(s.static, name)
		if err != nil {
			return err
		}
		h.Write(b)
	}
	s.ver = hex.EncodeToString(h.Sum(nil))[:8]

	data, err := json.Marshal(map[string]any{"routes": routes, "projects": projects})
	if err != nil {
		return err
	}
	s.siteData = template.JS(data)

	return nil
}

func (s *server) jsonLD() template.JS {
	b, _ := json.Marshal(map[string]any{
		"@context":      "https://schema.org",
		"@type":         "Person",
		"name":          "Ana Kavčič",
		"url":           s.cfg.siteURL + "/",
		"image":         s.cfg.siteURL + "/ana.jpg",
		"jobTitle":      "Graphic & Interactive Communication Designer",
		"description":   routes[0].Desc,
		"knowsLanguage": []string{"sl", "en"},
		"knowsAbout": []string{
			"grafično oblikovanje",
			"celostna grafična podoba",
			"oblikovanje publikacij",
			"oblikovanje tiskovin",
			"UX/UI",
		},
		"address": map[string]string{
			"@type":           "PostalAddress",
			"addressLocality": "Tolmin",
			"addressCountry":  "SI",
		},
	})
	return template.JS(b)
}

func (s *server) render(w http.ResponseWriter, r *http.Request, state string, status int, noindex bool) {
	rt, ok := routeByState(state)
	if !ok {
		rt = routes[0]
	}

	d := pageData{
		State:     rt.State,
		Num:       rt.Num,
		Title:     rt.Title,
		Desc:      rt.Desc,
		Canonical: s.cfg.siteURL + rt.Path,
		OGImage:   s.cfg.siteURL + "/og.jpg",
		Ver:       s.ver,
		NoIndex:   noindex,
		First:     projects[0],
		JSONLD:    s.jsonLD(),
		SiteData:  s.siteData,
	}

	if noindex {
		d.Title = "Strani ni mogoče najti · Ana Kavčič"
		d.Desc = "Te strani ni. Vrnite se na domačo stran."
	}

	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, "index.html.tmpl", d); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(buf.Bytes())
	}
}

func (s *server) pageHandler(state string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.render(w, r, state, http.StatusOK, false)
	}
}

// fallback serves static files, redirects trailing-slash variants of the
// section URLs, and renders a 404 page for everything else.
func (s *server) fallback(files http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path

		if len(p) > 1 && strings.HasSuffix(p, "/") {
			if rt, ok := routeByPath(strings.TrimSuffix(p, "/")); ok {
				http.Redirect(w, r, rt.Path, http.StatusMovedPermanently)
				return
			}
			s.render(w, r, "home", http.StatusNotFound, true)
			return
		}

		name := strings.TrimPrefix(path.Clean(p), "/")
		if name != "" {
			if st, err := fs.Stat(s.static, name); err == nil && !st.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
		}

		s.render(w, r, "home", http.StatusNotFound, true)
	})
}

func (s *server) handleSitemap(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	for _, rt := range routes {
		fmt.Fprintf(&b, "  <url><loc>%s</loc></url>\n", s.cfg.siteURL+rt.Path)
	}
	b.WriteString("</urlset>\n")

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(b.String()))
}

func (s *server) handleRobots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	fmt.Fprintf(w, "User-agent: *\nAllow: /\nDisallow: /api/\n\nSitemap: %s/sitemap.xml\n", s.cfg.siteURL)
}
