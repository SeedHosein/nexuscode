/* Progressive enhancement only: all documentation and links exist without JS. */
(function () {
  'use strict';
  var query = document.getElementById('docs-query');
  var category = document.getElementById('docs-category');
  var browser = document.querySelector('.docs-browser');
  var entries = Array.from(document.querySelectorAll('[data-doc-entry]'));
  var groups = Array.from(document.querySelectorAll('.docs-group'));
  document.querySelector('.docs-search').hidden = false;
  function filter() {
    var words = query.value.toLocaleLowerCase().trim().split(/\s+/).filter(Boolean);
    var count = 0;
    entries.forEach(function (entry) {
      var text = entry.dataset.search.toLocaleLowerCase();
      var selected = !category.value || entry.closest('.docs-group').dataset.category === category.value;
      entry.hidden = !selected || !words.every(function (word) { return text.includes(word); });
      if (!entry.hidden) count += 1;
    });
    groups.forEach(function (group) {
      group.hidden = !Array.from(group.querySelectorAll('[data-doc-entry]')).some(function (entry) { return !entry.hidden; });
    });
    document.getElementById('docs-status').textContent = count + ' of ' + entries.length + ' pages';
    document.getElementById('docs-empty').hidden = count !== 0;
  }
  query.addEventListener('input', filter);
  category.addEventListener('change', filter);
  document.getElementById('docs-reset').addEventListener('click', function () {
    query.value = ''; category.value = ''; filter(); query.focus();
  });
  document.addEventListener('keydown', function (event) {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
      event.preventDefault(); browser.open = true; query.focus();
    }
  });
  query.addEventListener('keydown', function (event) {
    if (event.key === 'Escape') {
      query.value = ''; category.value = ''; filter();
    }
    if (event.key === 'ArrowDown' || event.key === 'Enter') {
      var first = entries.find(function (entry) { return !entry.hidden; });
      if (first) { event.preventDefault(); first.querySelector('a').focus(); }
    }
  });
  document.getElementById('docs-results').addEventListener('keydown', function (event) {
    if (!['ArrowDown', 'ArrowUp', 'Home', 'End', 'Escape'].includes(event.key)) return;
    if (event.key === 'Escape') { event.preventDefault(); query.focus(); return; }
    var links = entries.filter(function (entry) { return !entry.hidden; }).map(function (entry) { return entry.querySelector('a'); });
    var index = links.indexOf(document.activeElement);
    if (index < 0) return;
    event.preventDefault();
    if (event.key === 'Home') index = 0;
    else if (event.key === 'End') index = links.length - 1;
    else index = (index + (event.key === 'ArrowDown' ? 1 : -1) + links.length) % links.length;
    links[index].focus();
  });
  if (window.matchMedia('(max-width:700px)').matches) {
    browser.open = false;
    document.querySelector('.site-menu').open = false;
  }
  filter();
  document.querySelectorAll('.copy-btn,.copy-link').forEach(function (button) {
    button.addEventListener('click', function () {
      var box = button.closest('.rounded-lg,.rounded-xl,.overflow-hidden');
      var pre = box && box.querySelector('pre');
      var text = button.classList.contains('copy-link') ? location.href : pre && pre.textContent;
      if (!text || !navigator.clipboard) return;
      navigator.clipboard.writeText(text.trim()).then(function () {
        var original = button.innerHTML;
        button.textContent = 'Copied';
        setTimeout(function () { button.innerHTML = original; }, 1200);
      }).catch(function () { /* Native text selection remains available. */ });
    });
  });
}());
