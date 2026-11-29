/* GROMA v1 · Emblema Vivo 2.5D Groma-Ghirahim (3 LODs: full 58x64, mark 36x36, glyph 18x18) */
(function () {
  function mountFull(container) {
    if (!container) return null;
    container.innerHTML =
      '<svg id="svg-groma" width="52" height="58" viewBox="0 0 100 112" fill="none" aria-label="Emblema Groma-Ghirahim 2.5D">' +
      '  <defs>' +
      '    <linearGradient id="grBeamC" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#B82936"/><stop offset="100%" stop-color="#9E1B24"/></linearGradient>' +
      '    <linearGradient id="grBeamT" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#2AA8C4"/><stop offset="100%" stop-color="#117A91"/></linearGradient>' +
      '  </defs>' +
      '  <!-- Dos rayos perpendiculares punteados -->' +
      '  <line x1="10" y1="54" x2="90" y2="54" stroke="#B82936" stroke-width="1.2" stroke-dasharray="3 3" opacity="0.65"/>' +
      '  <line x1="50" y1="14" x2="50" y2="96" stroke="#2AA8C4" stroke-width="1.2" stroke-dasharray="3 3" opacity="0.65"/>' +
      '  <!-- Mástil central -->' +
      '  <line x1="50" y1="34" x2="50" y2="104" stroke="#C29132" stroke-width="2.4"/>' +
      '  <polygon points="50,109 45,101 55,101" fill="#C29132"/>' +
      '  <!-- Brazos traseros (Z-order dinámico) -->' +
      '  <g class="capa-brazos-fondo"></g>' +
      '  <!-- Núcleo geométrico Ghirahim -->' +
      '  <polygon points="50,20 62,32 50,44 38,32" fill="#FFFFFF" stroke="#C29132" stroke-width="2"/>' +
      '  <polygon points="50,25 56,32 50,39 44,32" fill="#9E1B24"/>' +
      '  <circle class="gr-iris" cx="50" cy="32" r="2.4" fill="#5CE1F5"/>' +
      '  <!-- Brazos frontales (Z-order dinámico) -->' +
      '  <g class="capa-brazos-frente"></g>' +
      '</svg>';

    var svg = container.querySelector('svg');
    var bgG = svg.querySelector('.capa-brazos-fondo');
    var fgG = svg.querySelector('.capa-brazos-frente');
    var iris = svg.querySelector('.gr-iris');
    var reduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

    var angle = 0.42, targetAngle = 0.42, angVel = 0;
    var pend = 0, pendVel = 0;
    var gx = 0, gy = 0, tgx = 0, tgy = 0;
    var running = !reduced;
    var rafId = null;

    function armGroup(x, y, z, color, sway) {
      var len = 28 + z * 2;
      var bobX = x + sway;
      var bobY = y + len;
      return (
        '<g opacity="' + (z < 0 ? '0.72' : '1') + '">' +
        '<line x1="50" y1="32" x2="' + x.toFixed(1) + '" y2="' + y.toFixed(1) + '" stroke="' + color + '" stroke-width="' + (z < 0 ? '2.1' : '2.7') + '"/>' +
        '<circle cx="' + x.toFixed(1) + '" cy="' + y.toFixed(1) + '" r="2.6" fill="#C29132"/>' +
        '<line x1="' + x.toFixed(1) + '" y1="' + y.toFixed(1) + '" x2="' + bobX.toFixed(1) + '" y2="' + bobY.toFixed(1) + '" stroke="#C29132" stroke-width="1.1" opacity="0.85"/>' +
        '<polygon points="' + bobX.toFixed(1) + ',' + (bobY - 4).toFixed(1) + ' ' + (bobX + 4).toFixed(1) + ',' + (bobY + 2).toFixed(1) + ' ' + bobX.toFixed(1) + ',' + (bobY + 8).toFixed(1) + ' ' + (bobX - 4).toFixed(1) + ',' + (bobY + 2).toFixed(1) + '" fill="#2AA8C4" stroke="#1B1426" stroke-width="0.9"/>' +
        '</g>'
      );
    }

    function drawFrame() {
      var arms = [0, Math.PI / 2, Math.PI, Math.PI * 1.5].map(function (off, idx) {
        var a = angle + off;
        var x = 50 + Math.cos(a) * 34;
        var z = Math.sin(a);
        var y = 32 + z * 10;
        var color = idx % 2 === 0 ? '#9E1B24' : '#117A91';
        return { x: x, y: y, z: z, color: color, sway: pend * (z < 0 ? -7 : 9) };
      });
      arms.sort(function (a, b) { return a.z - b.z; });
      bgG.innerHTML = arms.filter(function (a) { return a.z < 0; }).map(function (a) { return armGroup(a.x, a.y, a.z, a.color, a.sway); }).join('');
      fgG.innerHTML = arms.filter(function (a) { return a.z >= 0; }).map(function (a) { return armGroup(a.x, a.y, a.z, a.color, a.sway); }).join('');
      iris.setAttribute('cx', (50 + gx * 2.4).toFixed(2));
      iris.setAttribute('cy', (32 + gy * 2.0).toFixed(2));
    }

    function tick() {
      if (!running) return;
      var force = (targetAngle - angle) * 0.03;
      angVel = (angVel + force) * 0.85;
      angle += angVel;
      pendVel = (pendVel - pend * 0.08 + angVel * 0.45) * 0.92;
      pend += pendVel;
      gx += (tgx - gx) * 0.14;
      gy += (tgy - gy) * 0.14;
      drawFrame();
      if (Math.abs(angVel) > 0.0004 || Math.abs(targetAngle - angle) > 0.002 || Math.abs(pend) > 0.003 || Math.abs(pendVel) > 0.002 || Math.abs(tgx - gx) > 0.004 || Math.abs(tgy - gy) > 0.004) {
        rafId = requestAnimationFrame(tick);
      } else {
        rafId = null;
      }
    }

    function kick() {
      if (!running) return;
      if (!rafId) rafId = requestAnimationFrame(tick);
    }

    drawFrame();

    window.addEventListener('pointermove', function (e) {
      if (!running) return;
      var r = container.getBoundingClientRect();
      var cx = r.left + r.width / 2, cy = r.top + r.height / 2;
      tgx = Math.max(-1, Math.min(1, (e.clientX - cx) / 260));
      tgy = Math.max(-1, Math.min(1, (e.clientY - cy) / 260));
      kick();
    }, { passive: true });

    var api = {
      calibrar: function () {
        if (reduced) return;
        angVel += 0.22;
        pendVel += 0.35;
        targetAngle += Math.PI / 2;
        kick();
      },
      orientar: function (deg) {
        targetAngle = (Number(deg) || 0) * Math.PI / 180;
        if (reduced) { angle = targetAngle; drawFrame(); } else { kick(); }
      },
      reposar: function () {
        running = false;
        if (rafId) { cancelAnimationFrame(rafId); rafId = null; }
      },
      activar: function () {
        if (reduced) return;
        running = true;
        kick();
      }
    };

    container.addEventListener('click', api.calibrar);
    window.GromaIcono = api;
    return api;
  }

  function mountMark(container) {
    if (!container) return;
    container.innerHTML =
      '<svg width="36" height="36" viewBox="0 0 48 48" fill="none" aria-label="Groma LOD mark">' +
      '  <line x1="6" y1="24" x2="42" y2="24" stroke="#9E1B24" stroke-width="3"/>' +
      '  <line x1="24" y1="6" x2="24" y2="42" stroke="#117A91" stroke-width="3"/>' +
      '  <polygon points="24,12 36,24 24,36 12,24" fill="#FFFFFF" stroke="#C29132" stroke-width="2.5"/>' +
      '  <polygon points="24,18 30,24 24,30 18,24" fill="#9E1B24"/>' +
      '  <circle cx="24" cy="24" r="2.2" fill="#5CE1F5"/>' +
      '</svg>';
  }

  function mountGlyph(container) {
    if (!container) return;
    container.innerHTML =
      '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-label="Groma LOD glyph">' +
      '  <line x1="2" y1="12" x2="22" y2="12" stroke="#9E1B24" stroke-width="2.4"/>' +
      '  <line x1="12" y1="2" x2="12" y2="22" stroke="#117A91" stroke-width="2.4"/>' +
      '  <polygon points="12,5 19,12 12,19 5,12" fill="#FFFFFF" stroke="#C29132" stroke-width="2"/>' +
      '  <rect x="10.2" y="10.2" width="3.6" height="3.6" fill="#9E1B24" transform="rotate(45 12 12)"/>' +
      '</svg>';
  }

  document.addEventListener('DOMContentLoaded', function () {
    document.querySelectorAll('[data-groma-emblem="full"]').forEach(mountFull);
    document.querySelectorAll('[data-groma-emblem="mark"]').forEach(mountMark);
    document.querySelectorAll('[data-groma-emblem="glyph"]').forEach(mountGlyph);
  });
})();
