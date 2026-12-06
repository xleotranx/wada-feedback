try {
  var t = localStorage.getItem('theme')
  if (t === 'light' || t === 'dark') document.documentElement.dataset.theme = t
  var l = localStorage.getItem('lang')
  if (l === 'en' || l === 'vi') document.documentElement.lang = l
} catch (e) {
  // ignore storage errors in restricted browsing modes
}
