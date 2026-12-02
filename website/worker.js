import { onRequestGet as handleApiLatest } from './functions/api/latest.js';
import { onRequestGet as handleDownload } from './functions/download/[platform].js';

function maybeStripBody(response, method) {
  if (method !== 'HEAD') return response;
  return new Response(null, {
    status: response.status,
    statusText: response.statusText,
    headers: response.headers
  });
}

export default {
  async fetch(request, env = {}, ctx = null) {
    const url = new URL(request.url);
    const method = (request.method || 'GET').toUpperCase();
    const waitUntil = ctx && typeof ctx.waitUntil === 'function' ? ctx.waitUntil.bind(ctx) : null;

    if (url.pathname === '/api/latest' && (method === 'GET' || method === 'HEAD')) {
      const response = await handleApiLatest({ request, env, waitUntil });
      return maybeStripBody(response, method);
    }

    if (url.pathname.startsWith('/download/') && (method === 'GET' || method === 'HEAD')) {
      const rawPlatform = url.pathname.slice('/download/'.length).replace(/\/+$/, '');
      if (!rawPlatform.includes('/')) {
        const response = await handleDownload({
          request,
          env,
          params: { platform: rawPlatform },
          waitUntil
        });
        return maybeStripBody(response, method);
      }
      return new Response('Not Found\n', {
        status: 404,
        headers: {
          'Content-Type': 'text/plain; charset=utf-8',
          'Cache-Control': 'no-store'
        }
      });
    }

    if (env && env.ASSETS && typeof env.ASSETS.fetch === 'function') {
      return env.ASSETS.fetch(request);
    }

    return new Response('Not Found\n', {
      status: 404,
      headers: { 'Content-Type': 'text/plain; charset=utf-8' }
    });
  }
};
