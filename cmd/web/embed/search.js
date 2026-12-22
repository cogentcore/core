// search.js searches the text of the pages of a Cogent Core content website,
// for content.js, which loads it, with the index in search.json, when the
// page search is first used. It searches in the same way as the textindex
// package (text/textindex), which makes the index and is documented there;
// a change to either must also be made to the other. It does not match the case.
// It has no rules for languages: the index has the words of the pages with their
// terms, and a word that is not in the pages is only found by how it starts.

(function () {
  "use strict";

  const wordRE = /[\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}]|(?:(?![\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}])[\p{L}\p{N}_])(?:(?![\p{Script=Han}\p{Script=Hiragana}\p{Script=Katakana}])[\p{L}\p{N}\p{M}_])*/gu;

  // words returns the words of the given text, with their ranges.
  function words(text) {
    const ws = [];
    for (const m of text.matchAll(wordRE)) {
      const word = m[0].toLowerCase();
      const last = ws[ws.length - 1];
      if (word === "s" && last && /^['\u2019]$/.test(text.slice(last.end, m.index))) {
        continue;
      }
      ws.push({ word, start: m.index, end: m.index + m[0].length });
    }
    return ws;
  }

  // termsOf returns the terms of the words of the given index that differ from
  // them, from its Forms: the term is "" for common words that are not indexed.
  function termsOf(ix) {
    if (!ix.terms) {
      ix.terms = new Map();
      for (const line of (ix.Forms || "").split("\n")) {
        const [t, ...ws] = line.split(" ");
        ws.forEach((w) => ix.terms.set(w, t));
      }
    }
    return ix.terms;
  }

  // term returns the term of the given word, or "" if it is not indexed.
  const term = (ix, w) => termsOf(ix).get(w) ?? w;

  // stem returns what is compared for the given word in a phrase.
  const stem = (ix, w) => term(ix, w) || w;

  ////////  Queries

  function parseQuery(ix, search) {
    const q = { terms: [], phrases: [], exclude: [], openWord: "" };
    const add = (s, phrase, not, last) => {
      const ws = words(s);
      const stems = ws.map((w) => stem(ix, w.word));
      if (ws.length === 0) {
        return;
      }
      if (not) {
        q.exclude.push(stems);
        return;
      }
      if (phrase) {
        q.phrases.push(stems);
        if (last) {
          q.openWord = ws[ws.length - 1].word;
        }
      }
      ws.forEach((w, i) => {
        const t = term(ix, w.word);
        if (t) {
          q.terms.push({ term: t, word: w.word, prefix: last && i === ws.length - 1 });
        }
      });
    };
    for (const m of search.matchAll(/(-?)(?:"([^"]*)("?)|([^\s"]+))/g)) {
      if (m[4] !== undefined) {
        add(m[4], false, m[1] !== "", m.index + m[0].length === search.length);
      } else {
        add(m[2], true, m[1] !== "", m[3] === "");
      }
    }
    return q;
  }

  // lowerBound returns the index of the first of the sorted terms that is not
  // less than the given one. The terms are sorted by their UTF-8 bytes, which is
  // the order of their code points, unlike that of < for characters over U+FFFF.
  function lowerBound(terms, t) {
    const less = (a, b) => {
      const ca = [...a];
      const cb = [...b];
      for (let i = 0; i < ca.length && i < cb.length; i++) {
        if (ca[i] !== cb[i]) {
          return ca[i].codePointAt(0) < cb[i].codePointAt(0);
        }
      }
      return ca.length < cb.length;
    };
    let lo = 0;
    let hi = terms.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (less(terms[mid], t)) {
        lo = mid + 1;
      } else {
        hi = mid;
      }
    }
    return lo;
  }

  function matchTerms(ix, qt) {
    const res = new Map();
    const i = lowerBound(ix.Terms, qt.term);
    if (ix.Terms[i] === qt.term) {
      res.set(i, true);
    }
    if (!qt.prefix && (res.size > 0 || termsOf(ix).has(qt.word))) {
      return res; // (a word that is not in the pages can start with a term)
    }
    for (const pre of [qt.word, qt.term]) {
      if (!qt.prefix || pre.length < 2) {
        continue;
      }
      for (let i = lowerBound(ix.Terms, pre); i < ix.Terms.length && ix.Terms[i].startsWith(pre); i++) {
        if (!res.has(i)) {
          res.set(i, false);
        }
      }
    }
    for (let n = qt.word.length - 1; res.size === 0 && n >= 4 && n >= qt.word.length - 4; n--) {
      const i = lowerBound(ix.Terms, qt.word.slice(0, n));
      if (ix.Terms[i] === qt.word.slice(0, n)) {
        res.set(i, false);
      }
    }
    return res;
  }

  function decodePostings(s) {
    let last = 0;
    return s.split(" ").map((f) => {
      const [sec, wt] = f.split(":");
      last += Number(sec);
      return { section: last, weight: wt ? Number(wt) : 1 };
    });
  }

  function matchPhrases(ix, section, q) {
    if (q.phrases.length === 0 && q.exclude.length === 0) {
      return true;
    }
    const sec = ix.Sections[section];
    const texts = [sec.Text, sec.Heading || "", ix.Docs[sec.Doc].Name].map(
      (s) => words(s).map((w) => stem(ix, w.word)));
    const has = (phrase, prefix) => {
      const n = phrase.length - 1;
      return texts.some((stems) => stems.some((_, i) => i + n < stems.length &&
        phrase.slice(0, n).every((p, j) => stems[i + j] === p) &&
        (stems[i + n] === phrase[n] || (prefix && stems[i + n].startsWith(prefix)))));
    };
    return q.phrases.every((p, i) => has(p, i === q.phrases.length - 1 ? q.openWord : "")) &&
      !q.exclude.some((p) => has(p, ""));
  }

  const maxDocSections = 3;

  // search returns the sections of the given index that match the given
  // search, the best first, up to the given maximum number, each as
  // { doc, section, score, snippet }, with the snippet as HTML.
  function search(ix, text, limit) {
    const q = parseQuery(ix, text);
    q.terms = q.terms.slice(0, 64);
    const n = ix.Sections.length;
    if (q.terms.length === 0 || n === 0) {
      return [];
    }
    const meanLen = (ix.meanLen ||= Math.max(ix.Sections.reduce((s, sec) => s + sec.Len, 0) / n, 1));
    const termWeight = (p) => {
      const k = 1.2;
      const b = 0.5;
      return (p.weight * (k + 1)) / (p.weight + k * (1 - b + (b * ix.Sections[p.section].Len) / meanLen));
    };

    const scores = new Map();
    const found = new Map(); // the number of the words in each section
    const docFound = new Map(); // the words in each document
    const shown = new Set();
    q.terms.forEach((qt, qi) => {
      const best = new Map();
      for (const [ti, exact] of matchTerms(ix, qt)) {
        shown.add(ix.Terms[ti]);
        const ps = decodePostings(ix.Postings[ti]);
        const idf = Math.log(1 + (n - ps.length + 0.5) / (ps.length + 0.5)) / (exact ? 1 : 2);
        for (const p of ps) {
          best.set(p.section, Math.max(best.get(p.section) || 0, idf * termWeight(p)));
        }
      }
      for (const [si, s] of best) {
        scores.set(si, (scores.get(si) || 0) + s);
        found.set(si, (found.get(si) || 0) + 1);
        const doc = ix.Sections[si].Doc;
        if (!docFound.has(doc)) {
          docFound.set(doc, new Set());
        }
        docFound.get(doc).add(qi);
      }
    });
    const all = q.terms.length;
    const hasAll = new Set();
    for (const [si, f] of found) {
      if (f === all) {
        hasAll.add(ix.Sections[si].Doc);
      }
    }

    const hits = [];
    for (const [si, s] of scores) {
      const doc = ix.Sections[si].Doc;
      if (docFound.get(doc).size !== all || (hasAll.has(doc) && found.get(si) !== all) || !matchPhrases(ix, si, q)) {
        continue;
      }
      hits.push({ section: si, score: hasAll.has(doc) ? s : s / 2 });
    }
    hits.sort((a, b) => b.score - a.score || a.section - b.section);

    const res = [];
    const docHits = new Map();
    for (const h of hits) {
      if (res.length >= limit) {
        break;
      }
      const sec = ix.Sections[h.section];
      const n = docHits.get(sec.Doc) || 0;
      if (n >= maxDocSections || (n > 0 && !hasAll.has(sec.Doc))) {
        continue;
      }
      docHits.set(sec.Doc, n + 1);
      res.push({ doc: ix.Docs[sec.Doc], section: sec, score: h.score, snippet: snippet(ix, sec.Text, shown) });
    }
    return res;
  }

  ////////  Snippets

  const escapeHTML = (s) =>
    s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&#34;", "'": "&#39;" })[c]);

  const snippetSize = 180;
  const snippetBefore = 50;

  function snippet(ix, text, terms) {
    const ws = words(text);
    const matches = ws.filter((w) => {
      w.term = term(ix, w.word);
      return w.term && terms.has(w.term);
    });
    let start = 0;
    let bestCount = 0;
    matches.forEach((m, i) => {
      const seen = new Set();
      for (let j = i; j < matches.length && matches[j].end <= m.start + snippetSize - snippetBefore; j++) {
        seen.add(matches[j].term);
      }
      if (seen.size > bestCount) {
        bestCount = seen.size;
        start = m.start;
      }
    });
    start = start <= snippetBefore || text.length <= snippetSize ? 0 : ws.find((w) => w.start >= start - snippetBefore).start;
    let end = text.length;
    if (end > start + snippetSize) {
      const last = ws.findLast((w) => w.end <= start + snippetSize);
      end = last && last.end > start ? last.end : start + snippetSize;
    }

    let html = start > 0 ? "…" : "";
    let pos = start;
    for (const m of matches) {
      if (m.start < start || m.end > end) {
        continue;
      }
      html += escapeHTML(text.slice(pos, m.start)) + "<b>" + escapeHTML(text.slice(m.start, m.end)) + "</b>";
      pos = m.end;
    }
    html += escapeHTML(text.slice(pos, end));
    return html + (end < text.length ? "…" : "");
  }

  globalThis.ccSearch = { search, terms: (ix, text) => words(text).map((w) => term(ix, w.word)).filter((t) => t) };
})();
