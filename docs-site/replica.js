/* nexuscode landing — vanilla-JS replica of the preview's interactivity.
   Covers: pipeline tabs, FAQ accordion, command builder, copy buttons,
   download cards/table toggle, keyboard-shortcut dialog, docs links. */
(function () {
  'use strict';
  var d = document;

  /* ---------- pipeline tabs ---------- */
  var tabTriggers = [].slice.call(d.querySelectorAll('[data-slot="tabs-trigger"]'));
  function setTab(active) {
    tabTriggers.forEach(function (t) {
      var on = t === active;
      t.dataset.state = on ? 'active' : 'inactive';
      t.setAttribute('tabindex', on ? '0' : '-1');
      var c = d.getElementById(t.getAttribute('aria-controls') || '');
      if (c) { c.dataset.state = on ? 'active' : 'inactive'; c.hidden = !on; }
    });
  }
  tabTriggers.forEach(function (t) {
    t.addEventListener('click', function () { setTab(t); });
  });

  /* ---------- FAQ accordion ---------- */
  [].slice.call(d.querySelectorAll('[data-slot="accordion-trigger"]')).forEach(function (t) {
    t.addEventListener('click', function () {
      var open = t.dataset.state === 'open';
      var next = open ? 'closed' : 'open';
      t.dataset.state = next;
      t.setAttribute('aria-expanded', String(!open));
      var item = t.closest('[data-slot="accordion-item"]');
      if (item) item.dataset.state = next;
      var c = d.getElementById(t.getAttribute('aria-controls') || '');
      if (c) { c.dataset.state = next; c.hidden = open; }
    });
  });

  /* ---------- command builder ---------- */
  var builder = d.getElementById('builder');
  if (builder) {
    var ON = ['border-emerald-500/50', 'bg-emerald-500/15', 'text-emerald-400'];
    var OFF = ['border-zinc-800', 'bg-zinc-900/60', 'text-zinc-400', 'hover:border-zinc-700', 'hover:text-zinc-200'];

    function chipsOf(label) {
      var p = label.nextElementSibling || label.parentElement;
      return [].slice.call((p || label.parentElement).querySelectorAll('button'));
    }
    function setChip(b, on) {
      ON.concat(OFF).forEach(function (c) { b.classList.remove(c); });
      (on ? ON : OFF).forEach(function (c) { b.classList.add(c); });
    }
    function isActive(b) { return ON.every(function (c) { return b.classList.contains(c); }); }
    function firstActive(chips) {
      for (var i = 0; i < chips.length; i++) if (isActive(chips[i])) return chips[i].textContent.trim();
      return null;
    }
    function allActive(chips) {
      return chips.filter(isActive).map(function (b) { return b.textContent.trim(); });
    }

    var row = { cmd: null, mode: null, flags: null, prompt: null };
    [].slice.call(builder.querySelectorAll('div.text-xs')).forEach(function (l) {
      var t = l.textContent.trim();
      if (t === 'دستور') row.cmd = chipsOf(l);
      else if (t.indexOf('حالت') === 0) row.mode = chipsOf(l);
      else if (t === 'فلگ‌ها') row.flags = chipsOf(l);
      else if (t === 'پرامپت') row.prompt = (l.parentElement || builder).querySelector('input');
    });

    var pre = builder.querySelector('pre[dir="ltr"]');

    function compose() {
      var cmd = (row.cmd && firstActive(row.cmd)) || 'run';
      var mode = row.mode && firstActive(row.mode);
      var flags = row.flags ? allActive(row.flags) : [];
      var prompt = row.prompt ? row.prompt.value.trim() : '';
      if (cmd === 'serve') return 'nexuscode serve';
      if (cmd === 'tui') {
        var t = ['nexuscode', 'tui'];
        if (flags.indexOf('-c') >= 0) t.push('-c');
        return t.join(' ');
      }
      var parts = ['nexuscode', cmd];
      if (mode) parts = parts.concat(['--mode', mode]);
      flags.forEach(function (f) { parts.push(f); });
      if (prompt) parts.push('"' + prompt + '"');
      return parts.join(' ');
    }
    function render() {
      if (!pre) return;
      [].slice.call(pre.childNodes).forEach(function (n) {
        if (!(n.nodeType === 1 && n.tagName === 'SPAN')) pre.removeChild(n);
      });
      pre.appendChild(d.createTextNode(compose()));
    }

    (row.cmd || []).forEach(function (b) {
      b.addEventListener('click', function () {
        row.cmd.forEach(function (x) { setChip(x, x === b); });
        render();
      });
    });
    (row.mode || []).forEach(function (b) {
      b.addEventListener('click', function () {
        row.mode.forEach(function (x) { setChip(x, x === b); });
        render();
      });
    });
    (row.flags || []).forEach(function (b) {
      b.addEventListener('click', function () {
        setChip(b, !isActive(b));
        render();
      });
    });
    if (row.prompt) row.prompt.addEventListener('input', render);
    render();
  }

  /* ---------- copy buttons ---------- */
  [].slice.call(d.querySelectorAll('button[aria-label="کپی در کلیپ‌بورد"]')).forEach(function (b) {
    b.addEventListener('click', function () {
      var box = b.closest('.overflow-hidden') || d;
      var pre = box.querySelector('pre');
      var text = pre ? pre.textContent.replace(/^\$\s*/, '').trim() : '';
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text);
      } else {
        var ta = d.createElement('textarea');
        ta.value = text; d.body.appendChild(ta); ta.select();
        try { d.execCommand('copy'); } catch (e) {}
        d.body.removeChild(ta);
      }
      b.classList.add('text-emerald-400');
      setTimeout(function () { b.classList.remove('text-emerald-400'); }, 900);
    });
  });

  /* ---------- download cards / table toggle ---------- */
  var pressBtns = [].slice.call(d.querySelectorAll('button[aria-pressed]'));
  if (pressBtns.length === 2) {
    var cardsBtn = pressBtns[0], tableBtn = pressBtns[1];
    var grid = cardsBtn.closest('div.flex') ? cardsBtn.closest('div.flex').parentElement.querySelector('div.grid') : null;
    if (!grid) grid = d.querySelector('div.grid.gap-3.md\\:grid-cols-2');
    var tableView = null;
    function activeClasses(on) {
      return on ? 'bg-emerald-500/15 text-emerald-400' : 'text-zinc-500 hover:text-zinc-300';
    }
    function setState(cardsOn) {
      cardsBtn.setAttribute('aria-pressed', String(cardsOn));
      tableBtn.setAttribute('aria-pressed', String(!cardsOn));
      [cardsBtn, tableBtn].forEach(function (b) {
        b.classList.remove('bg-emerald-500/15', 'text-emerald-400', 'text-zinc-500', 'hover:text-zinc-300');
        b.classList.add.apply(b.classList, activeClasses(b === cardsBtn ? cardsOn : !cardsOn).split(' '));
      });
      if (grid) grid.classList.toggle('hidden', !cardsOn);
      if (tableView) tableView.classList.toggle('hidden', cardsOn);
    }
    tableBtn.addEventListener('click', function () {
      if (!tableView && grid) {
        tableView = d.createElement('div');
        tableView.className = 'hidden overflow-x-auto nx-scroll rounded-xl border border-zinc-800 bg-zinc-900/40';
        var rows = [].slice.call(grid.querySelectorAll('a')).map(function (a) {
          var name = (a.getAttribute('href') || '').split('/').pop();
          return '<tr><td><code dir="ltr" class="text-emerald-300 whitespace-nowrap">' + name + '</code></td>' +
                 '<td class="text-zinc-500 text-xs"><a class="hover:text-emerald-300" href="' + a.getAttribute('href') + '" target="_blank" rel="noreferrer">download</a></td></tr>';
        });
        tableView.innerHTML = '<table class="w-full text-sm"><tbody>' + rows.join('') + '</tbody></table>';
        grid.parentElement.insertBefore(tableView, grid.nextSibling);
      }
      setState(false);
    });
    cardsBtn.addEventListener('click', function () { setState(true); });
  }

  /* ---------- keyboard-shortcut dialog ---------- */
  var dlgTrig = d.querySelector('button[title="کلیدهای میانبر"]');
  if (dlgTrig) {
    var shortcuts = [
      ['Ctrl+C', 'خروج از سشن'],
      ['Ctrl+B', 'باز/بسته کردن سایدبار با هفت پنل'],
      ['Ctrl+O', 'منوی دومرحله‌ای (سشن‌ها، پرووایدرها، مدل‌ها، ایجنت‌ها، مهارت‌ها، پلاگین‌ها، فایل‌ها)'],
      ['Enter', 'ارسال ورودی یا فعال‌سازی ردیف انتخاب‌شده'],
      ['/help', 'فهرست کامل دستورات اسلش']
    ];
    var overlay = d.createElement('div');
    overlay.className = 'fixed inset-0 z-50 bg-black/70 flex items-center justify-center p-4';
    overlay.style.display = 'none';
    var rows = shortcuts.map(function (s) {
      return '<tr><td class="py-2 pl-4 whitespace-nowrap"><code dir="ltr" class="font-mono text-xs text-emerald-300">' + s[0] +
             '</code></td><td class="py-2 text-sm text-zinc-300">' + s[1] + '</td></tr>';
    }).join('');
    overlay.innerHTML =
      '<div role="dialog" aria-modal="true" class="nx-fade-up w-full max-w-md rounded-xl border border-zinc-800 bg-zinc-950 p-5 shadow-xl">' +
      '<div class="flex items-center justify-between mb-3"><h3 class="font-bold text-zinc-100">کلیدهای میانبر</h3>' +
      '<button type="button" aria-label="بستن" class="rounded-md border border-zinc-800 p-1.5 text-zinc-500 hover:text-emerald-400 hover:border-emerald-500/40 transition">✕</button></div>' +
      '<table class="w-full"><tbody>' + rows + '</tbody></table>' +
      '<p class="text-xs text-zinc-500 mt-3">فهرست کامل در <a class="text-emerald-400 hover:underline" href="commands.html#fullscreen">راهنمای دستورات</a>.</p></div>';
    function openDlg() { overlay.style.display = 'flex'; }
    function closeDlg() { overlay.style.display = 'none'; }
    dlgTrig.addEventListener('click', openDlg);
    overlay.addEventListener('click', function (e) { if (e.target === overlay) closeDlg(); });
    var x = overlay.querySelector('button[aria-label="بستن"]');
    if (x) x.addEventListener('click', closeDlg);
    d.addEventListener('keydown', function (e) { if (e.key === 'Escape') closeDlg(); });
    d.body.appendChild(overlay);
  }

  /* ---------- docs buttons ---------- */
  [].slice.call(d.querySelectorAll('button')).forEach(function (b) {
    var t = b.textContent.trim();
    if (t === 'مستندات') {
      b.style.cursor = 'pointer';
      b.addEventListener('click', function () { window.location.href = 'commands.html'; });
    } else if (t === 'مستندات کامل') {
      b.style.cursor = 'pointer';
      b.addEventListener('click', function () { window.location.href = 'spec.html'; });
    }
  });

  /* ---------- brand scroll-to-top ---------- */
  var brand = d.querySelector('header button');
  if (brand) brand.addEventListener('click', function () {
    window.scrollTo({ top: 0, behavior: 'smooth' });
  });
})();
