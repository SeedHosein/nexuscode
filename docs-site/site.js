/* nexuscode site interactions — docs (search, sidebar, copy, nav) + landing (tabs, accordion, builder, toggle) */
(function () {
  'use strict';
  var d = document;

  /* ---------- copy buttons ---------- */
  [].slice.call(d.querySelectorAll('.copy-btn')).forEach(function (b) {
    b.addEventListener('click', function () {
      var box = b.closest('.rounded-lg, .rounded-xl, .overflow-hidden') || d;
      var pre = box.querySelector('pre');
      var text = pre ? pre.textContent.replace(/^\$\s*/, '') : '';
      if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text.trim());
      b.classList.add('text-emerald-400');
      setTimeout(function () { b.classList.remove('text-emerald-400'); }, 900);
    });
  });

  /* ---------- copy page link ---------- */
  [].slice.call(d.querySelectorAll('.copy-link')).forEach(function (b) {
    b.addEventListener('click', function () {
      if (navigator.clipboard) navigator.clipboard.writeText(window.location.href);
      b.classList.add('text-emerald-400');
      var t = b.lastChild && b.lastChild.textContent;
      if (t) b.lastChild.textContent = 'Copied!';
      setTimeout(function () { b.classList.remove('text-emerald-400'); if (t) b.lastChild.textContent = t; }, 1200);
    });
  });

  /* ---------- landing: pipeline tabs ---------- */
  var tabTriggers = [].slice.call(d.querySelectorAll('[data-slot="tabs-trigger"]'));
  tabTriggers.forEach(function (t) {
    t.setAttribute('role', 'tab');
    t.setAttribute('aria-selected', String(t.dataset.state === 'active'));
    t.tabIndex = t.dataset.state === 'active' ? 0 : -1;
    if (t.parentElement) t.parentElement.setAttribute('role', 'tablist');
    t.addEventListener('keydown', function (e) {
      var i = tabTriggers.indexOf(t), next;
      if (e.key === 'ArrowRight') next = (i + 1) % tabTriggers.length;
      if (e.key === 'ArrowLeft') next = (i + tabTriggers.length - 1) % tabTriggers.length;
      if (e.key === 'Home') next = 0;
      if (e.key === 'End') next = tabTriggers.length - 1;
      if (next !== undefined) { e.preventDefault(); tabTriggers[next].click(); tabTriggers[next].focus(); }
    });
    t.addEventListener('click', function () {
      tabTriggers.forEach(function (x) {
        var on = x === t;
        x.dataset.state = on ? 'active' : 'inactive';
        x.setAttribute('aria-selected', String(on));
        x.tabIndex = on ? 0 : -1;
        var c = d.getElementById(x.getAttribute('aria-controls'));
        if (c) { c.dataset.state = on ? 'active' : 'inactive'; c.hidden = !on; }
      });
    });
  });

  /* ---------- landing: FAQ accordion ---------- */
  [].slice.call(d.querySelectorAll('[data-slot="accordion-trigger"]')).forEach(function (t) {
    t.addEventListener('click', function () {
      var open = t.dataset.state === 'open';
      t.dataset.state = open ? 'closed' : 'open';
      t.setAttribute('aria-expanded', String(!open));
      var item = t.closest('[data-slot="accordion-item"]');
      if (item) item.dataset.state = open ? 'closed' : 'open';
      var c = t.parentElement.nextElementSibling;
      if (c && c.hasAttribute('data-slot') && c.getAttribute('data-slot') === 'accordion-content') {
        c.dataset.state = open ? 'closed' : 'open';
        c.hidden = open;
      }
    });
  });

  /* ---------- landing: command builder ---------- */
  var bCmds = d.getElementById('b-cmds');
  if (bCmds) {
    var ON = ['border-emerald-500/50', 'bg-emerald-500/15', 'text-emerald-400'];
    var OFF = ['border-zinc-800', 'bg-zinc-900/60', 'text-zinc-400', 'hover:border-zinc-700', 'hover:text-zinc-200'];
    function setChip(b, on) {
      ON.concat(OFF).forEach(function (c) { b.classList.remove(c); });
      (on ? ON : OFF).forEach(function (c) { b.classList.add(c); });
    }
    function isActive(b) { return ON.every(function (c) { return b.classList.contains(c); }); }
    function firstActive(row) { for (var i = 0; i < row.length; i++) if (isActive(row[i])) return row[i].textContent.trim(); return null; }
    function allActive(row) { return row.filter(isActive).map(function (b) { return b.textContent.trim(); }); }
    var cmds = [].slice.call(bCmds.querySelectorAll('button'));
    var modes = [].slice.call(d.getElementById('b-modes').querySelectorAll('button'));
    var flags = [].slice.call(d.getElementById('b-flags').querySelectorAll('button'));
    var prompt = d.getElementById('b-prompt');
    var out = d.getElementById('b-out');
    /* options each command really accepts (from the CLI flag sets: cmd_run.go
       parseRunFlags, runTUI, cmdOrchestrate/cmdTeam; ask = read-only run) */
    var REL = {
      run:         { modes: ['planner', 'agent', 'architect', 'coder', 'ask'], flags: ['-y', '-json', '-stream-json', '-continue'] },
      ask:         { modes: ['ask', 'planner', 'architect'],                   flags: ['-json', '-stream-json', '-continue'] },
      orchestrate: { modes: ['planner', 'agent', 'architect', 'coder', 'ask'], flags: ['-y', '-json', '-stream-json', '-continue'] },
      team:        { modes: ['planner', 'agent', 'architect', 'coder', 'ask'], flags: ['-y', '-json', '-stream-json', '-continue'] },
      serve:       { modes: [], flags: [] },
      tui:         { modes: ['planner', 'agent', 'architect', 'coder', 'ask'], flags: ['-continue'] }
    };
    function applyRel() {
      var rel = REL[firstActive(cmds) || 'run'] || { modes: [], flags: [] };
      prompt.disabled = ['serve', 'tui'].indexOf(firstActive(cmds)) >= 0;
      modes.forEach(function (b) {
        var ok = rel.modes.indexOf(b.textContent.trim()) !== -1;
        b.disabled = !ok;
        b.classList.toggle('b-na', !ok);
        if (!ok) setChip(b, false);
      });
      flags.forEach(function (b) {
        var ok = rel.flags.indexOf(b.textContent.trim()) !== -1;
        b.disabled = !ok;
        b.classList.toggle('b-na', !ok);
        if (!ok) setChip(b, false);
      });
    }
    function compose() {
      var cmd = firstActive(cmds) || 'run';
      var mode = firstActive(modes);
      var fl = allActive(flags);
      var pr = prompt.value.trim();
      if (cmd === 'serve') return 'nexuscode serve';
      var parts = ['nexuscode', cmd];
      if (mode) parts = parts.concat(['--mode', mode]);
      fl.forEach(function (f) { parts.push(f); });
      // POSIX shell quoting: literal apostrophes close/reopen a single-quoted word.
      if (pr && cmd !== 'tui') parts.push("'" + pr.replace(/'/g, "'\"'\"'") + "'");
      return parts.join(' ');
    }
    function render() {
      [].slice.call(out.childNodes).forEach(function (n) {
        if (!(n.nodeType === 1 && n.tagName === 'SPAN')) out.removeChild(n);
      });
      out.appendChild(d.createTextNode(compose()));
    }
    cmds.forEach(function (b) { b.addEventListener('click', function () { cmds.forEach(function (x) { setChip(x, x === b); }); applyRel(); render(); }); });
    modes.forEach(function (b) { b.addEventListener('click', function () { modes.forEach(function (x) { setChip(x, x === b); }); render(); }); });
    flags.forEach(function (b) { b.addEventListener('click', function () { setChip(b, !isActive(b)); render(); }); });
    prompt.addEventListener('input', render);
    applyRel();
    render();
  }

  /* ---------- landing: download cards/table toggle ---------- */
  var dlCards = d.getElementById('dl-cards');
  if (dlCards) {
    var dlTable = d.getElementById('dl-table');
    var grid = d.getElementById('dl-grid');
    var tview = d.getElementById('dl-table-view');
    function paint(btn, active) {
      ['bg-emerald-500/15', 'text-emerald-400', 'text-zinc-500', 'hover:text-zinc-300'].forEach(function (c) { btn.classList.remove(c); });
      (active ? ['bg-emerald-500/15', 'text-emerald-400'] : ['text-zinc-500', 'hover:text-zinc-300']).forEach(function (c) { btn.classList.add(c); });
    }
    function setCards(on) {
      dlCards.setAttribute('aria-pressed', String(on));
      dlTable.setAttribute('aria-pressed', String(!on));
      paint(dlCards, on); paint(dlTable, !on);
      if (grid) grid.classList.toggle('hidden', !on);
      if (tview) tview.classList.toggle('hidden', on);
    }
    dlCards.addEventListener('click', function () { setCards(true); });
    dlTable.addEventListener('click', function () { setCards(false); });
  }

  /* ---------- docs: top menu (search + category chips + page panel) ---------- */
  var search = d.getElementById('doc-search');
  var panel = d.getElementById('tn-panel');
  var chips = [].slice.call(d.querySelectorAll('.tn-cat'));
  var groups = [].slice.call(d.querySelectorAll('.tn-group'));
  var tnDefault = null;
  (function () { var g = d.querySelector('.tn-group:not(.hidden)'); if (g) tnDefault = g.getAttribute('data-g'); })();
  var CHIP_ON = ['border-emerald-500/50', 'bg-emerald-500/15', 'text-emerald-400'];
  var CHIP_OFF = ['border-zinc-800', 'bg-zinc-900/60', 'text-zinc-300'];
  function tnSetChip(c, on) {
    CHIP_ON.concat(CHIP_OFF).forEach(function (cl) { c.classList.remove(cl); });
    (on ? CHIP_ON : CHIP_OFF).forEach(function (cl) { c.classList.add(cl); });
  }
  function tnShow(slug) {
    groups.forEach(function (g) { g.classList.toggle('hidden', g.getAttribute('data-g') !== slug); });
    chips.forEach(function (c) { if (c.getAttribute('data-tn')) tnSetChip(c, c.getAttribute('data-tn') === slug); });
  }
  function tnResetItems() {
    [].slice.call(d.querySelectorAll('.tn-group .sb-item')).forEach(function (a) { a.style.display = ''; });
  }
  function tnFilter() {
    if (!panel || !search) return;
    var q = search.value.toLowerCase().trim();
    if (!q) {
      tnResetItems();
      if (tnDefault) { tnShow(tnDefault); panel.classList.remove('hidden'); }
      else { groups.forEach(function (g) { g.classList.add('hidden'); }); panel.classList.add('hidden'); }
      return;
    }
    [].slice.call(d.querySelectorAll('.tn-group .sb-item')).forEach(function (a) {
      a.style.display = (a.textContent + ' ' + (a.getAttribute('data-search') || '')).toLowerCase().indexOf(q) >= 0 ? '' : 'none';
    });
    groups.forEach(function (g) {
      var any = [].slice.call(g.querySelectorAll('.sb-item')).some(function (a) { return a.style.display !== 'none'; });
      g.classList.toggle('hidden', !any);
    });
    panel.classList.remove('hidden');
  }
  chips.forEach(function (c) {
    if (!c.getAttribute('data-tn')) return;
    c.addEventListener('click', function () {
      var slug = c.getAttribute('data-tn');
      var openGroup = d.querySelector('.tn-group:not(.hidden)');
      if (openGroup && openGroup.getAttribute('data-g') === slug && (!search || search.value.trim() === '') && !panel.classList.contains('hidden')) {
        panel.classList.add('hidden');
        return;
      }
      if (search) search.value = '';
      tnResetItems();
      tnShow(slug);
      panel.classList.remove('hidden');
    });
  });
  if (search && panel) {
    search.addEventListener('input', tnFilter);
    d.addEventListener('keydown', function (e) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        if (tnDefault) { tnShow(tnDefault); }
        panel.classList.remove('hidden');
        search.focus();
      }
      if (e.key === 'Escape' && d.activeElement === search) { search.value = ''; tnFilter(); search.blur(); }
    });
  }

  /* ---------- docs: prev/next keyboard ---------- */
  var nav = window.__docsNav;
  if (nav) {
    d.addEventListener('keydown', function (e) {
      if (e.altKey || e.ctrlKey || e.metaKey) return;
      if (e.defaultPrevented || (d.activeElement && (d.activeElement.isContentEditable || /INPUT|TEXTAREA|SELECT|BUTTON|A/.test(d.activeElement.tagName)))) return;
      var goto = null;
      if (e.key === 'ArrowRight' && nav.next) goto = nav.next;
      if (e.key === 'ArrowLeft' && nav.prev) goto = nav.prev;
      if (goto) window.location.href = goto;
    });
    [].slice.call(d.querySelectorAll('[data-goto]')).forEach(function (b) {
      b.addEventListener('click', function () { window.location.href = b.getAttribute('data-goto'); });
    });
  }

  /* Resolve published download assets, independent of the development version.
     Static links pin a known published release and remain usable offline/API-limited. */
  var downloads = [].slice.call(d.querySelectorAll('a[href*="/releases/download/"]'));
  if (downloads.length && window.fetch) {
    fetch('https://api.github.com/repos/SeedHosein/nexuscode/releases/latest')
      .then(function (r) { if (!r.ok) throw new Error('release lookup failed'); return r.json(); })
      .then(function (release) {
        downloads.forEach(function (a) {
          var suffix = a.getAttribute('href').match(/nexuscode-v[\d.]+-(.+)$/);
          if (!suffix) return;
          var asset = (release.assets || []).filter(function (x) { return x.name === 'nexuscode-' + release.tag_name + '-' + suffix[1]; })[0];
          if (asset && /^https:\/\/github\.com\/SeedHosein\/nexuscode\/releases\/download\//.test(asset.browser_download_url)) a.href = asset.browser_download_url;
        });
      }).catch(function () { /* Keep known-good static release links. */ });
  }

  /* ---------- brand scroll to top ---------- */
  var brand = d.querySelector('header a');
  if (brand) brand.addEventListener('click', function (e) {
    if (brand.getAttribute('href').indexOf('index.html') >= 0 && window.location.pathname.indexOf('docs/') < 0) {
      e.preventDefault();
      window.scrollTo({ top: 0, behavior: 'smooth' });
    }
  });
})();
