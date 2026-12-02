export const GITHUB_REPO = 'Games55k/Aion';
export const GITHUB_API_LATEST = `https://api.github.com/repos/${GITHUB_REPO}/releases/latest`;
export const FALLBACK_RELEASES_URL = `https://github.com/${GITHUB_REPO}/releases/latest`;
export const CACHE_TTL_SECONDS = 300;
const CACHE_KEY_URL = 'https://aion.sleepwf.dev/__cache/latest-release/v1';
const FETCH_TIMEOUT_MS = 5000;

export function isTrustedGitHubReleaseUrl(url) {
  if (typeof url !== 'string' || !url) return false;
  try {
    const parsed = new URL(url);
    return (
      parsed.protocol === 'https:' &&
      parsed.hostname === 'github.com' &&
      parsed.pathname.startsWith(`/${GITHUB_REPO}/releases/`)
    );
  } catch {
    return false;
  }
}

export function normalizePlatform(raw) {
  const value = String(raw || '').trim().toLowerCase();
  if (value === 'macos' || value === 'mac' || value === 'darwin' || value === 'dmg') {
    return 'macos';
  }
  if (value === 'windows' || value === 'win' || value === 'win64' || value === 'exe') {
    return 'windows';
  }
  return null;
}

function toAssetSummary(asset) {
  if (!asset || typeof asset !== 'object') return null;
  const name = typeof asset.name === 'string' ? asset.name : '';
  const downloadUrl = typeof asset.browser_download_url === 'string' ? asset.browser_download_url : '';
  if (!name || !isTrustedGitHubReleaseUrl(downloadUrl)) return null;
  return {
    name,
    size: typeof asset.size === 'number' && Number.isFinite(asset.size) ? asset.size : null,
    downloadUrl
  };
}

export function pickPlatformAssets(assets) {
  const list = Array.isArray(assets) ? assets : [];
  const valid = list.map(toAssetSummary).filter(Boolean);

  const macos =
    valid.find((a) => /^aion-.*\.dmg$/i.test(a.name)) ||
    valid.find((a) => /\.dmg$/i.test(a.name)) ||
    null;

  const windows =
    valid.find((a) => /^aion-setup-.*-amd64\.exe$/i.test(a.name)) ||
    valid.find((a) => /^aion-setup-.*\.exe$/i.test(a.name)) ||
    valid.find((a) => /\.exe$/i.test(a.name)) ||
    null;

  return { macos, windows };
}

export function parseReleasePayload(raw) {
  if (!raw || typeof raw !== 'object') return null;
  const version = typeof raw.tag_name === 'string' && raw.tag_name.trim() ? raw.tag_name.trim() : null;
  if (!version) return null;

  const releaseUrl = isTrustedGitHubReleaseUrl(raw.html_url)
    ? raw.html_url
    : FALLBACK_RELEASES_URL;

  return {
    version,
    publishedAt: typeof raw.published_at === 'string' ? raw.published_at : null,
    releaseUrl,
    assets: pickPlatformAssets(raw.assets)
  };
}

function getDefaultCache(override) {
  if (override !== undefined) return override;
  if (typeof caches !== 'undefined' && caches && caches.default) {
    return caches.default;
  }
  return null;
}

export async function getLatestRelease({
  env = {},
  waitUntil = null,
  fetchImpl = fetch,
  cache = undefined
} = {}) {
  const edgeCache = getDefaultCache(cache);
  const cacheKey = new Request(CACHE_KEY_URL, { method: 'GET' });

  if (edgeCache) {
    try {
      const cached = await edgeCache.match(cacheKey);
      if (cached) {
        const parsed = await cached.json();
        if (parsed && parsed.version) {
          return parsed;
        }
      }
    } catch (_) {}
  }

  const headers = {
    Accept: 'application/vnd.github+json',
    'User-Agent': 'aion-website/1.0 (+https://aion.sleepwf.dev)',
    'X-GitHub-Api-Version': '2022-11-28'
  };
  if (env && typeof env.GITHUB_TOKEN === 'string' && env.GITHUB_TOKEN.trim()) {
    headers.Authorization = `Bearer ${env.GITHUB_TOKEN.trim()}`;
  }

  const controller = new AbortController();
  const timeoutId = setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS);

  let response;
  try {
    response = await fetchImpl(GITHUB_API_LATEST, {
      headers,
      signal: controller.signal
    });
  } finally {
    clearTimeout(timeoutId);
  }

  if (!response || !response.ok) {
    return null;
  }

  const raw = await response.json();
  const parsed = parseReleasePayload(raw);
  if (!parsed) {
    return null;
  }

  if (edgeCache) {
    const cacheResponse = new Response(JSON.stringify(parsed), {
      status: 200,
      headers: {
        'Content-Type': 'application/json; charset=utf-8',
        'Cache-Control': `public, max-age=${CACHE_TTL_SECONDS}`
      }
    });
    const putPromise = edgeCache.put(cacheKey, cacheResponse).catch(() => {});
    if (typeof waitUntil === 'function') {
      waitUntil(putPromise);
    } else {
      await putPromise;
    }
  }

  return parsed;
}
