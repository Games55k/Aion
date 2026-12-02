import assert from 'node:assert/strict';
import test from 'node:test';

import {
  FALLBACK_RELEASES_URL,
  getLatestRelease,
  isTrustedGitHubReleaseUrl,
  normalizePlatform,
  parseReleasePayload,
  pickPlatformAssets
} from '../lib/release.js';
import { onRequestGet as handleApiLatest } from '../functions/api/latest.js';
import { onRequestGet as handleDownload } from '../functions/download/[platform].js';
import worker from '../worker.js';

function createMemoryCache() {
  const store = new Map();
  return {
    async match(request) {
      const hit = store.get(request.url);
      return hit ? hit.clone() : undefined;
    },
    async put(request, response) {
      store.set(request.url, response.clone());
    },
    size() {
      return store.size;
    }
  };
}

const SAMPLE_GITHUB_RELEASE = {
  tag_name: 'v0.2.1',
  published_at: '2026-12-02T12:00:00Z',
  html_url: 'https://github.com/Games55k/Aion/releases/tag/v0.2.1',
  assets: [
    {
      name: 'SHA256SUMS',
      size: 512,
      browser_download_url: 'https://github.com/Games55k/Aion/releases/download/v0.2.1/SHA256SUMS'
    },
    {
      name: 'aion-0.2.1.dmg.sig',
      size: 128,
      browser_download_url: 'https://github.com/Games55k/Aion/releases/download/v0.2.1/aion-0.2.1.dmg.sig'
    },
    {
      name: 'aion-0.2.1.dmg',
      size: 18454937,
      browser_download_url: 'https://github.com/Games55k/Aion/releases/download/v0.2.1/aion-0.2.1.dmg'
    },
    {
      name: 'aion-setup-0.2.1-amd64.exe',
      size: 15204352,
      browser_download_url: 'https://github.com/Games55k/Aion/releases/download/v0.2.1/aion-setup-0.2.1-amd64.exe'
    }
  ]
};

test('normalizePlatform maps supported platform aliases and rejects unknown values', () => {
  assert.equal(normalizePlatform('macos'), 'macos');
  assert.equal(normalizePlatform('MAC'), 'macos');
  assert.equal(normalizePlatform('darwin'), 'macos');
  assert.equal(normalizePlatform('dmg'), 'macos');
  assert.equal(normalizePlatform('windows'), 'windows');
  assert.equal(normalizePlatform('win64'), 'windows');
  assert.equal(normalizePlatform('exe'), 'windows');
  assert.equal(normalizePlatform('linux'), null);
  assert.equal(normalizePlatform(''), null);
});

test('isTrustedGitHubReleaseUrl only allows HTTPS URLs under Games55k/Aion/releases', () => {
  assert.equal(
    isTrustedGitHubReleaseUrl('https://github.com/Games55k/Aion/releases/download/v0.2.1/aion-0.2.1.dmg'),
    true
  );
  assert.equal(
    isTrustedGitHubReleaseUrl('http://github.com/Games55k/Aion/releases/download/v0.2.1/aion-0.2.1.dmg'),
    false
  );
  assert.equal(
    isTrustedGitHubReleaseUrl('https://evil.example/Games55k/Aion/releases/download/v0.2.1/aion-0.2.1.dmg'),
    false
  );
  assert.equal(
    isTrustedGitHubReleaseUrl('https://github.com/OtherUser/Aion/releases/download/v0.2.1/aion-0.2.1.dmg'),
    false
  );
});

test('pickPlatformAssets selects installer binaries and drops untrusted or non-installer assets', () => {
  const picked = pickPlatformAssets([
    ...SAMPLE_GITHUB_RELEASE.assets,
    {
      name: 'aion-9.9.9.dmg',
      size: 100,
      browser_download_url: 'https://evil.example/aion-9.9.9.dmg'
    }
  ]);

  assert.equal(picked.macos.name, 'aion-0.2.1.dmg');
  assert.equal(picked.macos.size, 18454937);
  assert.equal(picked.windows.name, 'aion-setup-0.2.1-amd64.exe');
  assert.equal(picked.windows.size, 15204352);
});

test('parseReleasePayload falls back to canonical releases URL when html_url is untrusted', () => {
  const parsed = parseReleasePayload({
    ...SAMPLE_GITHUB_RELEASE,
    html_url: 'https://evil.example/phish'
  });
  assert.equal(parsed.version, 'v0.2.1');
  assert.equal(parsed.releaseUrl, FALLBACK_RELEASES_URL);
});

test('getLatestRelease caches successful GitHub responses and sends optional GITHUB_TOKEN', async () => {
  const cache = createMemoryCache();
  let fetchCalls = 0;
  let capturedAuth = null;
  const pending = [];

  const fetchImpl = async (_url, init) => {
    fetchCalls += 1;
    capturedAuth = init.headers.Authorization;
    return new Response(JSON.stringify(SAMPLE_GITHUB_RELEASE), {
      status: 200,
      headers: { 'Content-Type': 'application/json' }
    });
  };

  const first = await getLatestRelease({
    env: { GITHUB_TOKEN: 'ghp_test_token' },
    waitUntil: (promise) => pending.push(promise),
    fetchImpl,
    cache
  });
  await Promise.all(pending);

  assert.equal(fetchCalls, 1);
  assert.equal(capturedAuth, 'Bearer ghp_test_token');
  assert.equal(first.version, 'v0.2.1');
  assert.equal(cache.size(), 1);

  const second = await getLatestRelease({ fetchImpl, cache });
  assert.equal(fetchCalls, 1);
  assert.deepEqual(second, first);
});

test('getLatestRelease returns null without caching when GitHub returns an error status', async () => {
  const cache = createMemoryCache();
  const result = await getLatestRelease({
    fetchImpl: async () => new Response('rate limited', { status: 403 }),
    cache
  });
  assert.equal(result, null);
  assert.equal(cache.size(), 0);
});

test('Pages Functions return expected JSON and 302 redirects with safe fallbacks', async () => {
  const originalFetch = globalThis.fetch;
  try {
    globalThis.fetch = async () =>
      new Response(JSON.stringify(SAMPLE_GITHUB_RELEASE), {
        status: 200,
        headers: { 'Content-Type': 'application/json' }
      });

    const apiResp = await handleApiLatest({ env: {} });
    assert.equal(apiResp.status, 200);
    const body = await apiResp.json();
    assert.equal(body.version, 'v0.2.1');
    assert.equal(body.assets.macos.name, 'aion-0.2.1.dmg');
    assert.equal(body.assets.windows.name, 'aion-setup-0.2.1-amd64.exe');

    const macResp = await handleDownload({ params: { platform: 'macos' }, env: {} });
    assert.equal(macResp.status, 302);
    assert.equal(
      macResp.headers.get('Location'),
      'https://github.com/Games55k/Aion/releases/download/v0.2.1/aion-0.2.1.dmg'
    );

    const winResp = await handleDownload({ params: { platform: 'windows' }, env: {} });
    assert.equal(winResp.status, 302);
    assert.equal(
      winResp.headers.get('Location'),
      'https://github.com/Games55k/Aion/releases/download/v0.2.1/aion-setup-0.2.1-amd64.exe'
    );

    const unknownResp = await handleDownload({ params: { platform: 'plan9' }, env: {} });
    assert.equal(unknownResp.status, 404);

    // Failure fallback redirects safely to GitHub Releases instead of failing the download click.
    globalThis.fetch = async () => new Response('upstream error', { status: 502 });
    const fallbackApi = await handleApiLatest({ env: {} });
    assert.equal(fallbackApi.status, 503);

    const fallbackDownload = await handleDownload({ params: { platform: 'macos' }, env: {} });
    assert.equal(fallbackDownload.status, 302);
    assert.equal(fallbackDownload.headers.get('Location'), FALLBACK_RELEASES_URL);
    assert.equal(fallbackDownload.headers.get('Cache-Control'), 'no-store');
  } finally {
    globalThis.fetch = originalFetch;
  }
});

test('Cloudflare Worker entrypoint routes /api/latest, /download/* (GET/HEAD), and static assets', async () => {
  const originalFetch = globalThis.fetch;
  try {
    globalThis.fetch = async () =>
      new Response(JSON.stringify(SAMPLE_GITHUB_RELEASE), {
        status: 200,
        headers: { 'Content-Type': 'application/json' }
      });

    let assetCalls = 0;
    const env = {
      ASSETS: {
        async fetch(req) {
          assetCalls += 1;
          return new Response(`asset:${new URL(req.url).pathname}`, { status: 200 });
        }
      }
    };

    const apiResp = await worker.fetch(new Request('https://aion.sleepwf.dev/api/latest'), env);
    assert.equal(apiResp.status, 200);
    assert.equal((await apiResp.json()).version, 'v0.2.1');

    const headApi = await worker.fetch(new Request('https://aion.sleepwf.dev/api/latest', { method: 'HEAD' }), env);
    assert.equal(headApi.status, 200);
    assert.equal(await headApi.text(), '');

    const macHead = await worker.fetch(new Request('https://aion.sleepwf.dev/download/macos', { method: 'HEAD' }), env);
    assert.equal(macHead.status, 302);
    assert.equal(
      macHead.headers.get('Location'),
      'https://github.com/Games55k/Aion/releases/download/v0.2.1/aion-0.2.1.dmg'
    );

    const winGet = await worker.fetch(new Request('https://aion.sleepwf.dev/download/windows'), env);
    assert.equal(winGet.status, 302);
    assert.equal(
      winGet.headers.get('Location'),
      'https://github.com/Games55k/Aion/releases/download/v0.2.1/aion-setup-0.2.1-amd64.exe'
    );

    const nestedInvalid = await worker.fetch(new Request('https://aion.sleepwf.dev/download/macos/extra'), env);
    assert.equal(nestedInvalid.status, 404);

    const staticResp = await worker.fetch(new Request('https://aion.sleepwf.dev/'), env);
    assert.equal(staticResp.status, 200);
    assert.equal(await staticResp.text(), 'asset:/');
    assert.equal(assetCalls, 1);
  } finally {
    globalThis.fetch = originalFetch;
  }
});
