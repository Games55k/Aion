(function () {
  try {
    var savedTheme = localStorage.getItem('aion-theme');
    if (savedTheme === 'dark' || savedTheme === 'light') {
      document.documentElement.dataset.theme = savedTheme;
    }
    var params = new URLSearchParams(window.location.search);
    var urlLang = params.get('lang');
    var savedLang = localStorage.getItem('aion-lang');
    var browserIsZh = (navigator.language || 'zh').toLowerCase().startsWith('zh');
    var lang = (urlLang === 'en' || urlLang === 'zh')
      ? urlLang
      : (savedLang === 'en' || savedLang === 'zh')
        ? savedLang
        : (browserIsZh ? 'zh' : 'en');
    document.documentElement.dataset.lang = lang;
    document.documentElement.lang = lang === 'en' ? 'en' : 'zh-CN';
  } catch (_) {}
})();
