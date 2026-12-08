package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testServer(t *testing.T) (*server, http.Handler) {
	t.Helper()

	cfg := loadConfig()
	cfg.siteURL = "https://example.si"
	cfg.logFile = filepath.Join(t.TempDir(), "messages.jsonl")

	s, err := newServer(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s, s.handler()
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestRoutesRenderServerSide(t *testing.T) {
	_, h := testServer(t)

	for _, rt := range routes {
		rec := get(h, rt.Path)
		if rec.Code != 200 {
			t.Fatalf("%s: status %d", rt.Path, rec.Code)
		}

		body := rec.Body.String()
		wants := []string{
			`<body data-s="` + rt.State + `">`,
			"<title>" + rt.Title + "</title>",
			`<link rel="canonical" href="https://example.si` + rt.Path + `">`,
			`content="https://example.si/og.jpg"`,
			`"@type":"Person"`,
			`>` + rt.Num + `</span>`,
		}
		for _, w := range wants {
			if !strings.Contains(body, w) {
				t.Errorf("%s: missing %q", rt.Path, w)
			}
		}

		if rt.State != "home" && !strings.Contains(body, `class="panel active" data-p="`+rt.State+`"`) {
			t.Errorf("%s: panel not marked active", rt.Path)
		}
	}
}

func TestCollapsedPanels(t *testing.T) {
	_, h := testServer(t)
	body := get(h, "/delo").Body.String()

	for _, want := range []string{
		`class="panel collapsed" data-p="about"`,
		`class="panel active" data-p="work"`,
		`class="panel collapsed" data-p="ask"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestFirstProjectRenderedWithoutJS(t *testing.T) {
	_, h := testServer(t)
	body := get(h, "/delo").Body.String()

	for _, want := range []string{"Bar Boem", `src="/brosura.jpg"`, "Oblikovanje publikacije"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestTrailingSlashRedirects(t *testing.T) {
	_, h := testServer(t)
	rec := get(h, "/o-meni/")

	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/o-meni" {
		t.Fatalf("got %d -> %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestNotFoundIsNoindex(t *testing.T) {
	_, h := testServer(t)

	for _, p := range []string{"/nope", "/index.html", "/static/", "/templates/index.html.tmpl", "/main.go"} {
		rec := get(h, p)
		if rec.Code != 404 {
			t.Errorf("%s: status %d, want 404", p, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `<meta name="robots" content="noindex">`) {
			t.Errorf("%s: 404 page not noindex", p)
		}
	}
}

func TestStaticAndVersioning(t *testing.T) {
	s, h := testServer(t)

	if rec := get(h, "/style.css"); rec.Code != 200 {
		t.Fatalf("style.css: %d", rec.Code)
	}

	rec := get(h, "/script.js?v="+s.ver)
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("versioned script: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}

	if !strings.Contains(get(h, "/").Body.String(), "/style.css?v="+s.ver) {
		t.Error("page does not reference versioned css")
	}
}

func TestSitemapAndRobots(t *testing.T) {
	_, h := testServer(t)

	sm := get(h, "/sitemap.xml").Body.String()
	for _, rt := range routes {
		if !strings.Contains(sm, "<loc>https://example.si"+rt.Path+"</loc>") {
			t.Errorf("sitemap missing %s", rt.Path)
		}
	}

	rb := get(h, "/robots.txt").Body.String()
	if !strings.Contains(rb, "Sitemap: https://example.si/sitemap.xml") || !strings.Contains(rb, "Disallow: /api/") {
		t.Errorf("robots.txt: %q", rb)
	}
}

func postJSON(h http.Handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/contact", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestContact(t *testing.T) {
	s, h := testServer(t)

	if rec := postJSON(h, `{"first":"","email":"bad","msg":""}`); rec.Code != 422 {
		t.Errorf("invalid: %d", rec.Code)
	}

	if rec := postJSON(h, `{"first":"x","email":"a@b.si","msg":"m","website":"spam"}`); rec.Code != 200 {
		t.Errorf("honeypot: %d", rec.Code)
	}
	if _, err := os.Stat(s.cfg.logFile); err == nil {
		t.Error("honeypot submission must not be stored")
	}

	if rec := postJSON(h, `{"first":"Ana\r\nBcc: x@y.z","email":"a@b.si","msg":"hello"}`); rec.Code != 200 {
		t.Errorf("valid: %d", rec.Code)
	}
	data, err := os.ReadFile(s.cfg.logFile)
	if err != nil || strings.Contains(string(data), `\r`) || strings.Contains(string(data), `\n"`) && strings.Contains(string(data), "Bcc") && strings.Contains(string(data), `\nBcc`) {
		t.Errorf("stored message not sanitised: %v %s", err, data)
	}

	if rec := postJSON(h, `{"first":"Ana","email":"a@b.si","msg":"again"}`); rec.Code != 429 {
		t.Errorf("rate limit: %d", rec.Code)
	}

	if rec := get(h, "/api/contact"); rec.Code != 405 {
		t.Errorf("GET contact: %d", rec.Code)
	}
}
