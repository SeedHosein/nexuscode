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
    t.addEventListener('click', function () {
      tabTriggers.forEach(function (x) {
        var on = x === t;
        x.dataset.state = on ? 'active' : 'inactive';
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
    function compose() {
      var cmd = firstActive(cmds) || 'run';
      var mode = firstActive(modes);
      var fl = allActive(flags);
      var pr = prompt.value.trim();
      if (cmd === 'serve') return 'nexuscode serve';
      if (cmd === 'tui') { var t = ['nexuscode', 'tui']; return t.join(' '); }
      var parts = ['nexuscode', cmd];
      if (mode) parts = parts.concat(['--mode', mode]);
      fl.forEach(function (f) { parts.push(f); });
      if (pr) parts.push('"' + pr + '"');
      return parts.join(' ');
    }
    function render() {
      [].slice.call(out.childNodes).forEach(function (n) {
        if (!(n.nodeType === 1 && n.tagName === 'SPAN')) out.removeChild(n);
      });
      out.appendChild(d.createTextNode(compose()));
    }
    cmds.forEach(function (b) { b.addEventListener('click', function () { cmds.forEach(function (x) { setChip(x, x === b); }); render(); }); });
    modes.forEach(function (b) { b.addEventListener('click', function () { modes.forEach(function (x) { setChip(x, x === b); }); render(); }); });
    flags.forEach(function (b) { b.addEventListener('click', function () { setChip(b, !isActive(b)); render(); }); });
    prompt.addEventListener('input', render);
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

  /* ---------- docs: sidebar search + Ctrl K ---------- */
  var search = d.getElementById('doc-search');
  if (search) {
    function filter() {
      var q = search.value.toLowerCase();
      [].slice.call(d.querySelectorAll('.sb-item')).forEach(function (a) {
        a.style.display = !q || (a.textContent + ' ' + (a.getAttribute('data-search') || '')).toLowerCase().indexOf(q) >= 0 ? '' : 'none';
      });
      [].slice.call(d.querySelectorAll('.sb-group')).forEach(function (g) {
        var any = [].slice.call(g.querySelectorAll('.sb-item')).some(function (a) { return a.style.display !== 'none'; });
        g.style.display = any ? '' : 'none';
        if (q) g.querySelector('.sb-pages').style.display = '';
      });
    }
    search.addEventListener('input', filter);
    d.addEventListener('keydown', function (e) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        if (window.innerWidth < 1024) toggleMenu();
        search.focus();
      }
      if (e.key === 'Escape' && d.activeElement === search) { search.value = ''; filter(); search.blur(); }
    });
  }

  /* ---------- docs: collapsible groups + mobile menu ---------- */
  [].slice.call(d.querySelectorAll('.sb-toggle')).forEach(function (b) {
    b.addEventListener('click', function () {
      var pages = b.parentElement.querySelector('.sb-pages');
      var chev = b.querySelector('.sb-chev');
      var open = pages.style.display !== 'none';
      pages.style.display = open ? 'none' : '';
      if (chev) chev.style.transform = open ? 'rotate(-90deg)' : '';
    });
  });
  var aside = d.querySelector('aside');
  var menuBtn = d.getElementById('docs-menu');
  function toggleMenu() {
    if (!aside) return;
    var hidden = aside.classList.toggle('hidden');
    if (!hidden) {
      aside.classList.remove('lg:block');
      aside.classList.add('block', 'w-full', 'mb-4', 'max-h-[60vh]', 'overflow-y-auto', 'nx-scroll');
    } else {
      aside.classList.add('lg:block');
      aside.classList.remove('block', 'w-full', 'mb-4', 'max-h-[60vh]', 'overflow-y-auto', 'nx-scroll');
    }
  }
  if (menuBtn) menuBtn.addEventListener('click', toggleMenu);

  /* ---------- docs: prev/next keyboard ---------- */
  var nav = window.__docsNav;
  if (nav) {
    d.addEventListener('keydown', function (e) {
      if (e.altKey || e.ctrlKey || e.metaKey) return;
      if (d.activeElement && /INPUT|TEXTAREA/.test(d.activeElement.tagName)) return;
      var goto = null;
      if (e.key === 'ArrowRight' && nav.next) goto = nav.next;
      if (e.key === 'ArrowLeft' && nav.prev) goto = nav.prev;
      if (goto) window.location.href = goto;
    });
    [].slice.call(d.querySelectorAll('[data-goto]')).forEach(function (b) {
      b.addEventListener('click', function () { window.location.href = b.getAttribute('data-goto'); });
    });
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
