# Ana Kavčič – portfolio

Bilingual (SL/EN) portfolio: Go server (stdlib only) rendering real,
crawlable pages + a small script that adds the accordion animation.

## Run

    go run .                                   # http://localhost:8080
    ADDR=:3000 SITE_URL=https://her-domain.si go run .
    go test ./...

`static/` and `templates/` are embedded, so `go build` produces one binary.

## URLs (all server-rendered, work without JavaScript)

    /          home            /o-meni   about
    /delo      work            /vprasaj  contact
    /sitemap.xml  /robots.txt  /api/contact (POST)

- Trailing-slash variants 301 to the canonical URL; unknown URLs give a real
  404 page with `noindex`.
- Old `#about` style links are migrated to paths by the script.
- Each route has its own `<title>`, description, canonical, Open Graph tags
  and a JSON-LD `Person`. Edit titles/descriptions/projects in `pages.go`
  (`routes`, `projects`). That file is the single source of truth: the same
  data is passed to the script as JSON.
- `SITE_URL` must be the public origin (https, no trailing slash); canonicals,
  sitemap, robots and `og:image` are built from it.

## Contact form → email

Without SMTP settings, messages are appended to `messages.jsonl` (dev mode).
For real mail set (see `.env.example`): `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`,
`SMTP_PASS`, `MAIL_TO`, `MAIL_FROM`.

`/api/contact`: honeypot field, 16 KB body cap, validation, header-injection
stripping, 1 submission / 20 s / IP. Behind a reverse proxy, change
`clientIP()` in `contact.go` to read `X-Forwarded-For`.

## Layout

    main.go            server, routing, security headers
    pages.go           routes, projects, SEO metadata, rendering, sitemap/robots
    contact.go         /api/contact
    main_test.go       routes, SEO output, redirects, 404, contact tests
    templates/         index.html.tmpl (one template, rendered per route)
    static/            style.css, script.js, images, og.jpg

## TODO before launch

- Replace `ana@example.com` / `+38600000000` in `templates/index.html.tmpl`.
- Page titles/descriptions in `pages.go` are first drafts. Ana should rewrite
  them in her own words (and add the services/keywords she wants to rank for).
- `static/logo.png` is a raster crop from the mockup. Swap in the SVG/PNG-with-alpha
  from the XD/Figma source (the CSS masks it, so colour follows the page).
- `ana.jpg`, `brosura.jpg`, `mozart_plakat.jpg`, `virus.jpg` are crops of the
  mockups; Bar Boem and Ni vse Virus currently share one image. Use originals
  (WebP, ~1600px wide).
- `og.jpg` is generated from the mockup palette; replace if she wants a
  different share image.
- Fonts: Bodoni Moda loads from Google Fonts. For GDPR, self-host it and drop
  the Google lines in the template and the CSP in `main.go`.
- Mobile About/Work/Contact were never designed; current mobile is inferred
  from the mobile home.
- Set up: domain + HTTPS, SMTP, Google Business Profile, Search Console
  (submit `/sitemap.xml`), privacy-friendly analytics.

## Next (not built yet)

- One page per project (`/delo/<slug>`) with a short case study.
- Separate `/en/` pages with `hreflang` if she wants English search traffic.
