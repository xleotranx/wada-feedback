package httpapi

import (
	"net/http"
)

const widgetScript = `(function(){
  var s = document.currentScript;
  if (!s) return;
  var origin = '';
  try { origin = new URL(s.src).origin; } catch (e) { return; }
  var label = s.getAttribute('data-label') || 'Feedback';
  var pos = s.getAttribute('data-position') === 'left' ? 'left' : 'right';
  var accent = s.getAttribute('data-accent') || '#4f46e5';
  if (!/^#[0-9a-fA-F]{3,8}$/.test(accent)) accent = '#4f46e5';

  var btn = document.createElement('button');
  btn.type = 'button';
  btn.textContent = label;
  btn.setAttribute('aria-label', label);
  btn.style.cssText = 'position:fixed;bottom:20px;' + pos + ':20px;z-index:2147483000;' +
    'padding:10px 16px;border:none;border-radius:999px;background:' + accent + ';color:#fff;' +
    'font:600 14px/1.2 system-ui,-apple-system,sans-serif;cursor:pointer;' +
    'box-shadow:0 4px 14px rgba(15,23,42,0.22);';

  var overlay = null;
  var onMessage = null;
  function close() {
    if (!overlay) return;
    overlay.remove();
    overlay = null;
    document.removeEventListener('keydown', onKey);
    if (onMessage) { window.removeEventListener('message', onMessage); onMessage = null; }
    btn.focus();
  }
  function onKey(e) {
    if (e.key === 'Escape') close();
  }
  function open() {
    if (overlay) return;
    overlay = document.createElement('div');
    overlay.setAttribute('role', 'dialog');
    overlay.setAttribute('aria-modal', 'true');
    overlay.setAttribute('aria-label', label);
    overlay.style.cssText = 'position:fixed;inset:0;z-index:2147483001;' +
      'background:rgba(15,23,42,0.5);display:flex;align-items:center;justify-content:center;padding:16px;';

    var box = document.createElement('div');
    box.style.cssText = 'position:relative;width:100%;max-width:460px;height:min(640px,88vh);' +
      'background:#fff;border-radius:12px;overflow:hidden;box-shadow:0 16px 40px rgba(0,0,0,0.25);';

    var closeBtn = document.createElement('button');
    closeBtn.type = 'button';
    closeBtn.textContent = '×';
    closeBtn.setAttribute('aria-label', 'Close');
    closeBtn.style.cssText = 'position:absolute;top:10px;right:10px;z-index:2;width:28px;height:28px;' +
      'border:1px solid rgba(15,23,42,0.12);border-radius:999px;background:#fff;color:#111315;' +
      'font:500 18px/1 system-ui,sans-serif;cursor:pointer;';
    closeBtn.addEventListener('click', close);

    var frame = document.createElement('iframe');
    frame.src = origin + '/embed';
    frame.title = label;
    frame.style.cssText = 'width:100%;height:100%;border:0;display:block;';

    box.appendChild(closeBtn);
    box.appendChild(frame);
    overlay.appendChild(box);
    overlay.addEventListener('click', function(e){ if (e.target === overlay) close(); });
    // Grow the modal to the content height, capped to the viewport. The height
    // is the only thing the frame sends, and both origin and source are checked.
    onMessage = function(e) {
      if (e.origin !== origin || e.source !== frame.contentWindow) return;
      var d = e.data;
      if (!d || d.type !== 'wada-feedback:height' || typeof d.height !== 'number') return;
      var max = window.innerHeight - 32;
      var h = Math.max(320, Math.min(Math.round(d.height), max));
      box.style.height = h + 'px';
      frame.style.height = h + 'px';
    };
    window.addEventListener('message', onMessage);
    document.addEventListener('keydown', onKey);
    document.body.appendChild(overlay);
  }

  btn.addEventListener('click', open);
  if (document.body) document.body.appendChild(btn);
  else document.addEventListener('DOMContentLoaded', function(){ document.body.appendChild(btn); });
})();
`

func (h *Handler) WidgetJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	w.Header().Set("Cache-Control", "public, max-age=300")
	_, _ = w.Write([]byte(widgetScript))
}
