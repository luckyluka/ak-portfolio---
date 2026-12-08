(function () {
    "use strict";

    var body = document.body;
    var panels = Array.prototype.slice.call(document.querySelectorAll(".panel"));

    // Routes and projects come from the server (single source of truth).
    var site = JSON.parse(document.getElementById("site-data").textContent);

    var byState = {};
    var byPath = {};
    site.routes.forEach(function (r) {
        byState[r.state] = r;
        byPath[r.path] = r;
    });

    function stateFromPath() {
        var p = location.pathname.replace(/\/+$/, "") || "/";
        return byPath[p] ? byPath[p].state : "home";
    }


    /* ==================================================
       HEAD SYNC (title, description, canonical, og:*)
    ================================================== */

    function setMeta(selector, attr, value) {
        var el = document.querySelector(selector);
        if (el) { el.setAttribute(attr, value); }
    }

    function syncHead(route) {
        document.title = route.title;
        setMeta('meta[name="description"]', "content", route.desc);
        setMeta('meta[property="og:title"]', "content", route.title);
        setMeta('meta[property="og:description"]', "content", route.desc);

        var canonical = document.querySelector('link[rel="canonical"]');
        if (canonical) {
            var origin = canonical.getAttribute("href").replace(/\/[^/]*$/, "");
            canonical.setAttribute("href", origin + route.path);
            setMeta('meta[property="og:url"]', "content", origin + route.path);
        }
    }


    /* ==================================================
       NAVIGATION
    ================================================== */

    function go(section, opts) {
        opts = opts || {};

        var route = byState[section] || byState.home;
        section = route.state;

        body.dataset.s = section;
        document.getElementById("num").textContent = route.num;
        syncHead(route);

        panels.forEach(function (panel) {
            var active = panel.dataset.p === section;
            panel.classList.toggle("active", active);
            panel.classList.toggle("collapsed", section !== "home" && !active);
        });

        if (opts.scroll !== false) { window.scrollTo(0, 0); }

        if (opts.push && location.pathname !== route.path) {
            try {
                history.pushState(null, "", route.path);
            } catch (e) { /* history unavailable */ }
        }

        if (opts.focus) {
            var target = section === "home"
                ? document.querySelector(".logo")
                : document.querySelector(
                      '.panel[data-p="' + section + '"] .body > .lbl'
                  );
            if (target) { target.focus({ preventScroll: true }); }
        }
    }

    document.addEventListener("click", function (event) {
        var target = event.target.closest("[data-go]");
        if (!target) { return; }

        // let the browser handle new-tab / new-window clicks
        if (event.defaultPrevented || event.button !== 0 ||
            event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
            return;
        }

        event.preventDefault();
        go(target.dataset.go, { push: true, focus: true });
    });

    document.addEventListener("keydown", function (event) {
        if (event.key !== "Escape") { return; }

        var tag = event.target && event.target.tagName;
        if (tag === "INPUT" || tag === "TEXTAREA") { return; }

        go("home", { push: true, focus: true });
    });

    window.addEventListener("popstate", function () {
        go(stateFromPath());
    });


    /* ==================================================
       PORTFOLIO PROJECTS
    ================================================== */

    var projects = site.projects;
    var projectIndex = 0;

    function showProject() {
        var project = projects[projectIndex];

        var image = document.getElementById("pi");
        var caption = document.getElementById("pc");

        document.getElementById("pt").textContent = project.title;

        image.src = "/" + project.image;
        image.alt = project.alt;

        caption.textContent = project.sl + " ";

        var english = document.createElement("em");
        english.lang = "en";
        english.textContent = project.en;
        caption.appendChild(english);
    }

    function step(delta) {
        projectIndex = (projectIndex + delta + projects.length) % projects.length;
        showProject();
    }

    document.getElementById("prev").addEventListener("click", function () { step(-1); });
    document.getElementById("next").addEventListener("click", function () { step(1); });


    /* ==================================================
       CONTACT FORM
    ================================================== */

    document.getElementById("form").addEventListener("submit", function (event) {
        event.preventDefault();

        var form = event.currentTarget;
        var out = document.getElementById("ok");
        var button = form.querySelector(".send");

        button.disabled = true;
        out.textContent = "";

        var payload = {};
        new FormData(form).forEach(function (value, key) { payload[key] = value; });

        fetch("/api/contact", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(payload)
        })
            .then(function (response) {
                if (!response.ok) { throw new Error(String(response.status)); }

                out.textContent =
                    "Hvala, odzvala se bom čim prej. / Thanks, I’ll reply soon.";
                form.reset();
            })
            .catch(function () {
                out.textContent =
                    "Pošiljanje ni uspelo, pišite mi na e-pošto. / " +
                    "Sending failed, please email me.";
            })
            .then(function () {
                button.disabled = false;
            });
    });


    /* ==================================================
       INITIAL PAGE
       The server already rendered the right state. This only
       migrates old #hash links to real paths.
    ================================================== */

    function migrateLegacyHash() {
        var legacy = location.hash.slice(1);

        if (legacy && legacy !== "home" && byState[legacy]) {
            try {
                history.replaceState(null, "", byState[legacy].path);
            } catch (e) { /* ignore */ }

            go(legacy);
        }
    }

    window.addEventListener("hashchange", migrateLegacyHash);
    migrateLegacyHash();

    go(stateFromPath(), { scroll: false });

})();
