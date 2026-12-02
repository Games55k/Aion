(() => {
  const FALLBACK_VERSION = '0.2.1';

  const CODE_SNIPPETS = {
    cli: [
      'aion summary',
      'aion task list --project <project-id>',
      'aion job list --status active'
    ].join('\n'),
    mcp: JSON.stringify(
      {
        mcpServers: {
          aion: {
            command: '/Applications/Aion.app/Contents/MacOS/Aion',
            args: ['mcp']
          }
        }
      },
      null,
      2
    ),
    source: [
      'git clone https://github.com/Games55k/Aion.git',
      'cd Aion',
      'go run .'
    ].join('\n')
  };

  const PREVIEWS = {
    board: {
      src: '/assets/preview-board.png',
      tabId: 'tab-board'
    },
    today: {
      src: '/assets/preview-today.png',
      tabId: 'tab-today'
    }
  };

  const I18N = {
    zh: {
      navDownload: '下载',
      langSwitchLabel: '切换语言',
      langToggleNext: 'EN',
      themeToggleLabel: '切换外观',
      heroLine1: '本地项目与求职工作台',
      heroLine2: '原生运行于 macOS 与 Windows',
      downloadMacPrimary: '下载 macOS 版',
      downloadWinPrimary: '下载 Windows 版',
      downloadMacSecondary: 'macOS 版',
      downloadWinSecondary: 'Windows 版',
      previewSwitcherLabel: '界面视图',
      tabBoard: '项目看板',
      tabToday: '今天总览',
      modulesTitle: '模块',
      m1Title: '项目看板',
      m1L1: '计划 · 进行中 · 已完成',
      m1L2: 'Markdown · 子任务',
      m2Title: '求职投递',
      m2L1: '阶段时间线 · Offer 转化率',
      m2L2: '公司图标 · 历史补录',
      m3Title: '本地存储',
      m4Title: '备份与回收站',
      m4L1: '每日 .zip 归档',
      m4L2: '恢复前安全备份',
      m5Title: 'MCP 与 CLI',
      m6Title: '原生构建',
      downloadTitle: '下载',
      downloadBtn: '下载',
      codeTabsLabel: '命令',
      codeTabSource: '源码',
      copyBtn: '复制',
      copiedBtn: '已复制',
      linkChangelog: '更新日志'
    },
    en: {
      navDownload: 'Download',
      langSwitchLabel: 'Switch language',
      langToggleNext: '中文',
      themeToggleLabel: 'Toggle theme',
      heroLine1: 'Local workspace for projects',
      heroLine2: 'and job hunts on macOS & Windows',
      downloadMacPrimary: 'Download for macOS',
      downloadWinPrimary: 'Download for Windows',
      downloadMacSecondary: 'macOS',
      downloadWinSecondary: 'Windows',
      previewSwitcherLabel: 'Application views',
      tabBoard: 'Kanban',
      tabToday: 'Today',
      modulesTitle: 'Modules',
      m1Title: 'Kanban',
      m1L1: 'Planned · In Progress · Done',
      m1L2: 'Markdown · Subtasks',
      m2Title: 'Job Tracker',
      m2L1: 'Timeline · Offer Rate',
      m2L2: 'Favicons · Stage Backfill',
      m3Title: 'Local SQLite',
      m4Title: 'Backup & Trash',
      m4L1: 'Daily .zip Archives',
      m4L2: 'Pre-Restore Safety Copy',
      m5Title: 'MCP & CLI',
      m6Title: 'Native Build',
      downloadTitle: 'Download',
      downloadBtn: 'Download',
      codeTabsLabel: 'Commands',
      codeTabSource: 'Source',
      copyBtn: 'Copy',
      copiedBtn: 'Copied',
      linkChangelog: 'Changelog'
    }
  };

  const state = {
    lang: document.documentElement.dataset.lang === 'en' ? 'en' : 'zh',
    platform: detectPlatform(),
    preview: 'board',
    codeTab: 'cli',
    release: {
      version: `v${FALLBACK_VERSION}`,
      macos: {
        name: `aion-${FALLBACK_VERSION}.dmg`,
        size: null,
        downloadUrl: '/download/macos'
      },
      windows: {
        name: `aion-setup-${FALLBACK_VERSION}-amd64.exe`,
        size: null,
        downloadUrl: '/download/windows'
      }
    }
  };

  function detectPlatform() {
    const uaDataPlatform = navigator.userAgentData && navigator.userAgentData.platform
      ? navigator.userAgentData.platform.toLowerCase()
      : '';
    const platform = (uaDataPlatform || navigator.platform || navigator.userAgent || '').toLowerCase();
    return platform.includes('win') ? 'windows' : 'macos';
  }

  function isTrustedDownloadUrl(url) {
    if (typeof url !== 'string') return false;
    if (url.startsWith('/download/')) return true;
    try {
      const parsed = new URL(url);
      return (
        parsed.protocol === 'https:' &&
        parsed.hostname === 'github.com' &&
        parsed.pathname.startsWith('/Games55k/Aion/releases/')
      );
    } catch {
      return false;
    }
  }

  function formatBytes(bytes) {
    if (!Number.isFinite(bytes) || bytes <= 0) return '';
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }

  function renderRelease() {
    const dict = I18N[state.lang];
    const rel = state.release;
    const version = rel.version || `v${FALLBACK_VERSION}`;
    const isWin = state.platform === 'windows';

    document.querySelectorAll('[data-version-text]').forEach((el) => {
      el.textContent = version;
    });

    const macHref = isTrustedDownloadUrl(rel.macos.downloadUrl) ? rel.macos.downloadUrl : '/download/macos';
    const winHref = isTrustedDownloadUrl(rel.windows.downloadUrl) ? rel.windows.downloadUrl : '/download/windows';

    const primaryLink = document.getElementById('primary-download');
    const primaryLabel = document.getElementById('primary-download-label');
    const secondaryLink = document.getElementById('secondary-download');
    const secondaryLabel = document.getElementById('secondary-download-label');

    if (primaryLink && primaryLabel) {
      primaryLink.href = isWin ? winHref : macHref;
      primaryLabel.textContent = isWin ? dict.downloadWinPrimary : dict.downloadMacPrimary;
    }

    if (secondaryLink && secondaryLabel) {
      secondaryLink.href = isWin ? macHref : winHref;
      secondaryLabel.textContent = isWin ? dict.downloadMacSecondary : dict.downloadWinSecondary;
    }

    const macCardLink = document.getElementById('card-macos-link');
    const winCardLink = document.getElementById('card-windows-link');
    if (macCardLink && winCardLink) {
      macCardLink.href = macHref;
      winCardLink.href = winHref;
      macCardLink.className = `btn ${isWin ? 'btn-solid' : 'btn-accent'} tile-btn`;
      winCardLink.className = `btn ${isWin ? 'btn-accent' : 'btn-solid'} tile-btn`;
    }

    const macMeta = document.getElementById('macos-meta');
    const winMeta = document.getElementById('windows-meta');
    const macSize = formatBytes(rel.macos.size);
    const winSize = formatBytes(rel.windows.size);

    if (macMeta) {
      const macFile = rel.macos.name || `aion-${FALLBACK_VERSION}.dmg`;
      macMeta.textContent = macSize ? `Universal · ${macFile} · ${macSize}` : `Universal · ${macFile}`;
    }

    if (winMeta) {
      const winFile = rel.windows.name || `aion-setup-${FALLBACK_VERSION}-amd64.exe`;
      winMeta.textContent = winSize ? `x64 · ${winFile} · ${winSize}` : `x64 · ${winFile}`;
    }
  }

  function renderPreview(key) {
    const preview = PREVIEWS[key] || PREVIEWS.board;
    state.preview = key in PREVIEWS ? key : 'board';

    document.querySelectorAll('[data-preview]').forEach((btn) => {
      btn.setAttribute('aria-selected', String(btn.dataset.preview === state.preview));
    });

    const panel = document.getElementById('panel-preview');
    if (panel) panel.setAttribute('aria-labelledby', preview.tabId);

    const img = document.getElementById('preview-image');
    if (img) {
      const targetUrl = new URL(preview.src, window.location.origin).href;
      if (img.src !== targetUrl) {
        img.classList.add('is-switching');
        img.onload = () => img.classList.remove('is-switching');
        img.onerror = () => img.classList.remove('is-switching');
        img.src = preview.src;
      }
    }
  }

  function renderCodeTab(key) {
    state.codeTab = key in CODE_SNIPPETS ? key : 'cli';

    document.querySelectorAll('[data-code-tab]').forEach((btn) => {
      btn.setAttribute('aria-selected', String(btn.dataset.codeTab === state.codeTab));
    });

    const snippetEl = document.getElementById('code-snippet');
    if (snippetEl) {
      snippetEl.textContent = CODE_SNIPPETS[state.codeTab];
    }
  }

  function applyLanguage(lang, persist = false) {
    state.lang = lang === 'en' ? 'en' : 'zh';
    const dict = I18N[state.lang];

    document.documentElement.dataset.lang = state.lang;
    document.documentElement.lang = state.lang === 'en' ? 'en' : 'zh-CN';

    document.querySelectorAll('[data-i18n]').forEach((el) => {
      const key = el.dataset.i18n;
      if (key in dict) {
        el.textContent = dict[key];
      }
    });

    document.querySelectorAll('[data-i18n-aria]').forEach((el) => {
      const key = el.dataset.i18nAria;
      if (key in dict) {
        el.setAttribute('aria-label', dict[key]);
      }
    });

    const langToggleText = document.getElementById('lang-toggle-text');
    if (langToggleText) {
      langToggleText.textContent = dict.langToggleNext;
    }

    renderRelease();

    if (persist) {
      try {
        localStorage.setItem('aion-lang', state.lang);
      } catch (_) {}
      const url = new URL(window.location.href);
      if (url.searchParams.has('lang')) {
        url.searchParams.set('lang', state.lang);
        window.history.replaceState({}, '', url);
      }
    }
  }

  function initControls() {
    const langBtn = document.getElementById('lang-toggle');
    if (langBtn) {
      langBtn.addEventListener('click', () => {
        applyLanguage(state.lang === 'zh' ? 'en' : 'zh', true);
      });
    }

    const themeBtn = document.getElementById('theme-toggle');
    if (themeBtn) {
      themeBtn.addEventListener('click', () => {
        const current = document.documentElement.dataset.theme;
        const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
        const effectiveDark = current ? current === 'dark' : prefersDark;
        const next = effectiveDark ? 'light' : 'dark';
        document.documentElement.dataset.theme = next;
        try {
          localStorage.setItem('aion-theme', next);
        } catch (_) {}
      });
    }

    const previewTabs = Array.from(document.querySelectorAll('[data-preview]'));
    previewTabs.forEach((btn, idx) => {
      btn.addEventListener('click', () => renderPreview(btn.dataset.preview));
      btn.addEventListener('keydown', (event) => {
        if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
        event.preventDefault();
        const nextIdx = (idx + (event.key === 'ArrowRight' ? 1 : -1) + previewTabs.length) % previewTabs.length;
        previewTabs[nextIdx].focus();
        renderPreview(previewTabs[nextIdx].dataset.preview);
      });
    });

    const codeTabs = Array.from(document.querySelectorAll('[data-code-tab]'));
    codeTabs.forEach((btn, idx) => {
      btn.addEventListener('click', () => renderCodeTab(btn.dataset.codeTab));
      btn.addEventListener('keydown', (event) => {
        if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
        event.preventDefault();
        const nextIdx = (idx + (event.key === 'ArrowRight' ? 1 : -1) + codeTabs.length) % codeTabs.length;
        codeTabs[nextIdx].focus();
        renderCodeTab(codeTabs[nextIdx].dataset.codeTab);
      });
    });

    const copyBtn = document.getElementById('copy-code-btn');
    const copyLabel = document.getElementById('copy-code-label');
    let copyTimer = null;
    if (copyBtn && copyLabel) {
      copyBtn.addEventListener('click', async () => {
        try {
          await navigator.clipboard.writeText(CODE_SNIPPETS[state.codeTab] || '');
          copyLabel.textContent = I18N[state.lang].copiedBtn;
          clearTimeout(copyTimer);
          copyTimer = setTimeout(() => {
            copyLabel.textContent = I18N[state.lang].copyBtn;
          }, 1600);
        } catch (_) {}
      });
    }
  }

  async function fetchLatestRelease() {
    try {
      const response = await fetch('/api/latest', {
        headers: { Accept: 'application/json' }
      });
      if (!response.ok) return;
      const data = await response.json();
      if (!data || typeof data !== 'object') return;

      if (typeof data.version === 'string' && data.version) {
        state.release.version = data.version;
      }
      if (data.assets && data.assets.macos) {
        const mac = data.assets.macos;
        state.release.macos = {
          name: mac.name || state.release.macos.name,
          size: typeof mac.size === 'number' ? mac.size : null,
          downloadUrl: isTrustedDownloadUrl(mac.downloadUrl) ? mac.downloadUrl : '/download/macos'
        };
      }
      if (data.assets && data.assets.windows) {
        const win = data.assets.windows;
        state.release.windows = {
          name: win.name || state.release.windows.name,
          size: typeof win.size === 'number' ? win.size : null,
          downloadUrl: isTrustedDownloadUrl(win.downloadUrl) ? win.downloadUrl : '/download/windows'
        };
      }
      renderRelease();
    } catch (_) {
      // Static fallback stays active when /api/latest is unavailable.
    }
  }

  function initHeroPixelBanner() {
    const banner = document.getElementById('hero-banner');
    const canvas = document.getElementById('hero-pixel-canvas');
    if (!banner || !canvas || !canvas.getContext) return;

    const ctx = canvas.getContext('2d');
    if (!ctx) return;

    const BAYER4 = [
      [0, 8, 2, 10],
      [12, 4, 14, 6],
      [3, 11, 1, 9],
      [15, 7, 13, 5]
    ];

    const reducedMotion = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const STEP = 10;
    const DOT = 6;

    let width = 0;
    let height = 0;
    let cols = 0;
    let rows = 0;
    let dpr = 1;
    let rafId = 0;
    let pointer = null;
    let ripples = [];
    let motes = [];

    function isDarkTheme() {
      const explicit = document.documentElement.dataset.theme;
      if (explicit === 'dark') return true;
      if (explicit === 'light') return false;
      return Boolean(window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches);
    }

    function seedMotes() {
      motes = [];
      const count = Math.max(18, Math.min(44, Math.floor(cols / 4)));
      for (let i = 0; i < count; i++) {
        // Seed motes mostly across left/right flanks and upper sky
        const lane = i % 2 === 0
          ? (i * 0.173) % 0.34
          : 0.66 + ((i * 0.239) % 0.34);
        motes.push({
          x: lane * cols,
          y: ((i * 0.317) % 0.82) * rows,
          vx: (i % 3 === 0 ? 1 : -1) * (0.8 + (i % 5) * 0.35),
          vy: -0.45 - (i % 4) * 0.22,
          phase: i * 1.37,
          accent: i % 5 === 0
        });
      }
    }

    function resize() {
      const rect = banner.getBoundingClientRect();
      width = Math.max(1, Math.round(rect.width));
      height = Math.max(1, Math.round(rect.height));
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      canvas.width = Math.round(width * dpr);
      canvas.height = Math.round(height * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      cols = Math.ceil(width / STEP);
      rows = Math.ceil(height / STEP);
      seedMotes();
    }

    function waveY(nx, t, layer) {
      if (layer === 0) {
        return 0.42 + Math.sin(nx * 5.2 + t * 0.45) * 0.11 + Math.sin(nx * 11.4 - t * 0.28) * 0.045;
      }
      if (layer === 1) {
        return 0.62 + Math.sin(nx * 6.8 - t * 0.68 + 1.4) * 0.10 + Math.cos(nx * 13.0 + t * 0.42) * 0.04;
      }
      return 0.78 + Math.sin(nx * 8.4 + t * 0.92 + 2.8) * 0.08 + Math.sin(nx * 16.5 - t * 0.55) * 0.03;
    }

    function draw(now) {
      const t = reducedMotion ? 1.8 : now / 1000;
      const dark = isDarkTheme();
      const inkRgb = dark ? '244,244,245' : '24,24,24';
      const accentRgb = dark ? '41,151,255' : '0,113,227';

      ctx.clearRect(0, 0, width, height);

      const offsetX = Math.floor((width - cols * STEP) / 2) + 2;
      const offsetY = Math.floor((height - rows * STEP) / 2) + 2;

      // Clean center readability zone (normalized ellipse around hero text/CTAs)
      const safeRx = Math.min(width * 0.34, 340);
      const safeRy = Math.min(height * 0.36, 165);
      const cx = width * 0.5;
      const cy = height * 0.50;

      // Prune expired click ripples
      ripples = ripples.filter((r) => now - r.born < 1400);

      for (let r = 0; r < rows; r++) {
        const py = offsetY + r * STEP;
        const ny = (r + 0.5) / rows;
        // Ordered dither fade near top & bottom edges (no CSS gradient)
        const edgeFade = Math.min(ny / 0.18, (1 - ny) / 0.16, 1);

        for (let c = 0; c < cols; c++) {
          const px = offsetX + c * STEP;
          const nx = (c + 0.5) / cols;
          const bayer = (BAYER4[r & 3][c & 3] + 0.5) / 16;

          if (edgeFade < bayer * 0.85) continue;

          // Center clarity attenuation so headline & buttons stay effortlessly legible
          const dx = (px - cx) / safeRx;
          const dy = (py - cy) / safeRy;
          const centerDist = Math.hypot(dx, dy);
          const centerMask = centerDist < 0.85
            ? 0.08
            : centerDist < 1.38
              ? 0.08 + ((centerDist - 0.85) / 0.53) * 0.92
              : 1;

          const w0 = waveY(nx, t, 0);
          const w1 = waveY(nx, t, 1);
          const w2 = waveY(nx, t, 2);

          let level = 0;
          let isAccent = false;

          // Subtle architectural pixel matrix background dots on flanks
          if ((r + c) % 2 === 0 && centerMask > 0.25) {
            level = 0.045;
          }

          // Layered stepped pixel horizon bands
          if (ny >= w0) {
            const dist0 = ny - w0;
            if (dist0 < 0.032) {
              level = Math.max(level, 0.20);
            } else if (dist0 < 0.22 && bayer < (1 - dist0 / 0.22) * 0.65) {
              level = Math.max(level, 0.09);
            }
          }

          if (ny >= w1) {
            const dist1 = ny - w1;
            if (dist1 < 0.032) {
              level = Math.max(level, 0.28);
              // Traveling accent pulse along mid-wave crest
              const pulse = Math.sin(nx * 10 - t * 2.1);
              if (pulse > 0.82 && centerMask > 0.45) {
                isAccent = true;
                level = 0.48;
              }
            } else if (dist1 < 0.26 && bayer < (1 - dist1 / 0.26) * 0.72) {
              level = Math.max(level, 0.12);
            }
          }

          if (ny >= w2) {
            const dist2 = ny - w2;
            if (dist2 < 0.035) {
              level = Math.max(level, 0.34);
              const pulse2 = Math.sin(nx * 14 + t * 2.7);
              if (pulse2 > 0.88 && centerMask > 0.35) {
                isAccent = true;
                level = 0.56;
              }
            } else if (bayer < 0.55) {
              level = Math.max(level, 0.15);
            }
          }

          // Interactive cursor hover illumination
          if (pointer) {
            const pd = Math.hypot(c - pointer.c, r - pointer.r);
            if (pd < 6.5) {
              const boost = (1 - pd / 6.5) * 0.38;
              level = Math.max(level, level + boost);
              if (pd > 1.8 && pd < 3.6 && bayer < 0.65) {
                isAccent = true;
              }
            }
          }

          // Interactive click ripples
          for (let i = 0; i < ripples.length; i++) {
            const rp = ripples[i];
            const age = (now - rp.born) / 1000;
            const radius = age * 26;
            const rd = Math.abs(Math.hypot(c - rp.c, r - rp.r) - radius);
            if (rd < 1.6) {
              const fade = 1 - age / 1.4;
              level = Math.max(level, fade * 0.55);
              isAccent = true;
            }
          }

          if (level <= 0.01) continue;

          const finalAlpha = Math.min(dark ? 0.68 : 0.52, level * centerMask * edgeFade);
          if (finalAlpha < 0.015) continue;

          ctx.fillStyle = `rgba(${isAccent ? accentRgb : inkRgb}, ${finalAlpha.toFixed(3)})`;
          ctx.fillRect(px, py, DOT, DOT);
        }
      }

      // Drifting pixel motes across the flanks
      for (let i = 0; i < motes.length; i++) {
        const m = motes[i];
        const mx = ((m.x + t * m.vx) % cols + cols) % cols;
        const my = ((m.y + t * m.vy) % rows + rows) % rows;
        const mc = Math.floor(mx);
        const mr = Math.floor(my);
        const px = offsetX + mc * STEP;
        const py = offsetY + mr * STEP;

        const dx = (px - cx) / safeRx;
        const dy = (py - cy) / safeRy;
        if (Math.hypot(dx, dy) < 1.05) continue;

        const ny = (mr + 0.5) / rows;
        const edgeFade = Math.min(ny / 0.16, (1 - ny) / 0.16, 1);
        const twinkle = 0.45 + 0.55 * Math.sin(t * 2.4 + m.phase);
        const alpha = (m.accent ? 0.52 : 0.30) * twinkle * edgeFade;
        if (alpha < 0.04) continue;

        ctx.fillStyle = `rgba(${m.accent ? accentRgb : inkRgb}, ${alpha.toFixed(3)})`;
        ctx.fillRect(px, py, DOT, DOT);
      }
    }

    function loop(now) {
      if (document.hidden) {
        rafId = 0;
        return;
      }
      draw(now);
      rafId = requestAnimationFrame(loop);
    }

    function start() {
      if (reducedMotion) {
        draw(performance.now());
        return;
      }
      if (!rafId) {
        rafId = requestAnimationFrame(loop);
      }
    }

    resize();
    start();

    window.addEventListener('resize', () => {
      resize();
      if (reducedMotion) draw(performance.now());
    });

    document.addEventListener('visibilitychange', () => {
      if (!document.hidden) start();
    });

    const themeObserver = new MutationObserver(() => {
      if (reducedMotion) draw(performance.now());
    });
    themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['data-theme']
    });

    banner.addEventListener('pointermove', (event) => {
      const rect = banner.getBoundingClientRect();
      pointer = {
        c: (event.clientX - rect.left) / STEP,
        r: (event.clientY - rect.top) / STEP
      };
    });

    banner.addEventListener('pointerleave', () => {
      pointer = null;
    });

    banner.addEventListener('click', (event) => {
      if (event.target.closest('a, button')) return;
      const rect = banner.getBoundingClientRect();
      ripples.push({
        c: (event.clientX - rect.left) / STEP,
        r: (event.clientY - rect.top) / STEP,
        born: performance.now()
      });
    });
  }

  initControls();
  initHeroPixelBanner();
  renderPreview(state.preview);
  renderCodeTab(state.codeTab);
  applyLanguage(state.lang, false);
  fetchLatestRelease();
})();
