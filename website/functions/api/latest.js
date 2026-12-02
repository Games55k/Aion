import {
  CACHE_TTL_SECONDS,
  FALLBACK_RELEASES_URL,
  getLatestRelease
} from '../../lib/release.js';

export async function onRequestGet(context) {
  try {
    const release = await getLatestRelease({
      env: context.env,
      waitUntil: typeof context.waitUntil === 'function' ? context.waitUntil.bind(context) : null
    });

    if (!release) {
      return new Response(
        JSON.stringify({
          error: 'release_unavailable',
          releaseUrl: FALLBACK_RELEASES_URL
        }),
        {
          status: 503,
          headers: {
            'Content-Type': 'application/json; charset=utf-8',
            'Cache-Control': 'no-store'
          }
        }
      );
    }

    return new Response(JSON.stringify(release), {
      status: 200,
      headers: {
        'Content-Type': 'application/json; charset=utf-8',
        'Cache-Control': `public, max-age=${CACHE_TTL_SECONDS}, stale-while-revalidate=${CACHE_TTL_SECONDS * 2}`
      }
    });
  } catch {
    return new Response(
      JSON.stringify({
        error: 'release_lookup_failed',
        releaseUrl: FALLBACK_RELEASES_URL
      }),
      {
        status: 503,
        headers: {
          'Content-Type': 'application/json; charset=utf-8',
          'Cache-Control': 'no-store'
        }
      }
    );
  }
}
