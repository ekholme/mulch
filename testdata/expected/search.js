// mulch search: filters search.json (written at build time) as you type.
// Without JavaScript the search box stays hidden; nothing else depends on it.
(function () {
  "use strict";

  var form = document.querySelector("form.search");
  if (!form) return;
  var input = form.querySelector("input");
  var list = form.querySelector(".search-results");
  var MAX = 10;
  var entries = null; // the index, once loaded
  var loading = null;
  var active = -1;

  form.hidden = false;

  function load() {
    if (!loading) {
      loading = fetch(form.dataset.index)
        .then(function (r) { return r.json(); })
        .then(function (data) {
          entries = data.map(function (e) {
            e.tagText = (e.tags || []).join(" ");
            e.lower = {
              title: e.title.toLowerCase(),
              tags: e.tagText.toLowerCase(),
              text: e.text.toLowerCase(),
            };
            return e;
          });
        })
        .catch(function () { loading = null; });
    }
    return loading;
  }

  // Every term must appear in the title, tags or text. Title hits rank
  // highest, then tags, then the body.
  function search(query) {
    var terms = query.toLowerCase().split(/\s+/).filter(Boolean);
    if (!terms.length || !entries) return [];
    var hits = [];
    entries.forEach(function (e) {
      var score = 0;
      for (var i = 0; i < terms.length; i++) {
        var t = terms[i];
        var s = 0;
        if (e.lower.title.indexOf(t) >= 0) s += 10;
        if (e.lower.tags.indexOf(t) >= 0) s += 5;
        if (e.lower.text.indexOf(t) >= 0) s += 1;
        if (!s) return;
        score += s;
      }
      hits.push({ entry: e, score: score, terms: terms });
    });
    hits.sort(function (a, b) { return b.score - a.score; });
    return hits.slice(0, MAX);
  }

  // A short excerpt of the body around the first term found in it.
  function snippet(e, terms) {
    var at = -1;
    for (var i = 0; i < terms.length && at < 0; i++) at = e.lower.text.indexOf(terms[i]);
    if (at < 0) return e.text.slice(0, 120);
    var start = Math.max(0, at - 40);
    return (start > 0 ? "…" : "") + e.text.slice(start, start + 120) +
      (start + 120 < e.text.length ? "…" : "");
  }

  function render() {
    var hits = search(input.value);
    list.textContent = "";
    active = -1;
    if (!input.value.trim()) {
      list.hidden = true;
      return;
    }
    if (!hits.length) {
      var none = document.createElement("li");
      none.className = "search-empty";
      none.textContent = entries ? "No matching notes" : "Loading…";
      list.appendChild(none);
    }
    hits.forEach(function (h) {
      var li = document.createElement("li");
      var a = document.createElement("a");
      a.href = h.entry.url;
      var title = document.createElement("strong");
      title.textContent = h.entry.title;
      a.appendChild(title);
      var text = snippet(h.entry, h.terms);
      if (text) {
        var p = document.createElement("span");
        p.textContent = text;
        a.appendChild(p);
      }
      li.appendChild(a);
      list.appendChild(li);
    });
    list.hidden = false;
  }

  function highlight(i) {
    var links = list.querySelectorAll("a");
    if (!links.length) return;
    active = (i + links.length) % links.length;
    links.forEach(function (a, j) { a.classList.toggle("active", j === active); });
    links[active].scrollIntoView({ block: "nearest" });
  }

  input.addEventListener("focus", function () { load().then(render); });
  input.addEventListener("input", function () {
    load().then(render);
    render();
  });
  input.addEventListener("keydown", function (ev) {
    if (ev.key === "ArrowDown") { ev.preventDefault(); highlight(active + 1); }
    else if (ev.key === "ArrowUp") { ev.preventDefault(); highlight(active - 1); }
    else if (ev.key === "Escape") { list.hidden = true; input.blur(); }
  });
  form.addEventListener("submit", function (ev) {
    ev.preventDefault();
    var links = list.querySelectorAll("a");
    var target = links[active >= 0 ? active : 0];
    if (target) window.location.href = target.href;
  });
  document.addEventListener("click", function (ev) {
    if (!form.contains(ev.target)) list.hidden = true;
  });
  // "/" focuses the search box, as on many sites.
  document.addEventListener("keydown", function (ev) {
    var el = document.activeElement;
    var typing = el && (el.tagName === "INPUT" || el.tagName === "TEXTAREA" || el.isContentEditable);
    if (ev.key === "/" && !typing && !ev.ctrlKey && !ev.metaKey && !ev.altKey) {
      ev.preventDefault();
      input.focus();
    }
  });
})();
