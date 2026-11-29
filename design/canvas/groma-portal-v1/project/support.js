window.DCLogic = window.DCLogic || class { renderVals() { return {}; } };
document.addEventListener('DOMContentLoaded', () => {
  const s = document.createElement('style'); s.textContent = 'html,body{margin:0;padding:0;overflow:hidden}x-dc{display:block}';
  document.head.appendChild(s);
  const h = document.querySelector('helmet');
  if (h) { for (const n of [...h.querySelectorAll('link,style')]) document.head.appendChild(n); h.remove(); }
  if (window.parent !== window) try { window.parent.postMessage({ type: 'tsugi-screen', file: location.pathname.split('/').pop(), title: document.title }, '*'); } catch (_) {}
});
