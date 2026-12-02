import {
  CACHE_TTL_SECONDS,
  FALLBACK_RELEASES_URL,
  getLatestRelease,
  isTrustedGitHubReleaseUrl,
  normalizePlatform
} from '../../lib/release.js';

export async function onRequestGet(context) {
  const platform = normalizePlatform(context.params && context.params.platform);
  if (!platform) {
    return new Response('Unknown platform. Supported: macos, windows.\n', {
      status: 404,
      headers: {
        'Content-Type': 'text/plain; charset=utf-8',
        'Cache-Control': 'no-store'
      }
    });
  }

  try {
    const release = await getLatestRelease({
      env: context.env,
      waitUntil: typeof context.waitUntil === 'function' ? context.waitUntil.bind(context) : null
    });

    const asset = release && release.assets ? release.assets[platform] : null;
    if (asset && isTrustedGitHubReleaseUrl(asset.downloadUrl)) {
      return new Response(null, {
        status: 302,
        headers: {
          Location: asset.downloadUrl,
          'Cache-Control': `public, max-age=${CACHE_TTL_SECONDS}`
        }
      });
    }

    const fallback = release && isTrustedGitHubReleaseUrl(release.releaseUrl)
      ? release.releaseUrl
      : FALLBACK_RELEASES_URL;

    return new Response(null, {
      status: 302,
      headers: {
        Location: fallback,
        'Cache-Control': 'no-store'
      }
    });
  } catch {
    return new Response(null, {
      status: 302,
      headers: {
        Location: FALLBACK_RELEASES_URL,
        'Cache-Control': 'no-store'
      }
    });
  }
}
