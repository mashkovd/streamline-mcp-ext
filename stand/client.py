"""The official Python SDK (mcp 2.x) against the stand: <python with mcp> stand/client.py plain|404|route"""
import asyncio
import base64
import http.cookiejar
import json
import re
import subprocess
import sys
import urllib.parse as U
import urllib.request as R
from pathlib import Path

import httpx2 as httpx
from mcp import Client, ClientSession
from mcp.client.auth import AuthorizationCodeResult, OAuthClientProvider
from mcp.client.streamable_http import streamable_http_client
from mcp.shared.auth import OAuthClientMetadata

BACK = 'http://127.0.0.1:9/callback'
stand = subprocess.Popen(['python3', '-I', str(Path(__file__).with_name('serve.py')), sys.argv[1]], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
s, back = json.loads(stand.stdout.readline()), {}


class NoRedirect(R.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


browser = R.build_opener(R.ProxyHandler({}), NoRedirect, R.HTTPCookieProcessor(http.cookiejar.CookieJar()))


def go(url, headers={}, data=None):
    try:
        r = browser.open(R.Request(url, data, headers))
    except R.HTTPError as e:
        r = e
    return r.read().decode(), r.headers.get('Location')


class Store:
    tokens = client = None

    async def get_tokens(self): return self.tokens
    async def set_tokens(self, v): self.tokens = v
    async def get_client_info(self): return self.client
    async def set_client_info(self, v): self.client = v


async def consent(url):
    page, _ = go(url)
    _, key = go(re.search('id="allow" href="([^"]+)"', page)[1])
    _, to = go(key, {'Authorization': 'Basic ' + base64.b64encode(f"x:{s['keys']['member']}".encode()).decode()})
    back.update(U.parse_qsl(U.urlparse(to).query))


async def callback():
    return AuthorizationCodeResult(code=back['code'], state=back['state'], iss=back['iss'])


async def main():
    go(s['url'] + '/auth/login', {'Content-Type': 'application/json', 'Origin': s['url']}, json.dumps({'email': 'member@example.test', 'password': s['password']}).encode())
    store = Store()
    auth = OAuthClientProvider(server_url=s['mcp'], storage=store, redirect_handler=consent, callback_handler=callback, client_metadata_url='https://client.test/oauth/client.json',
                               client_metadata=OAuthClientMetadata(client_name='py', redirect_uris=[BACK], token_endpoint_auth_method='none'))
    async with httpx.AsyncClient(auth=auth, follow_redirects=True, trust_env=False) as hc, streamable_http_client(s['mcp'], http_client=hc) as streams, \
            ClientSession(streams[0], streams[1]) as c:
        await c.initialize()
        tools, queue = (await c.list_tools()).tools, await c.call_tool('download_queue', {})
        old = store.tokens
        auth.context.current_tokens = old.model_copy(update={'access_token': 'slat_expired'})
        auth.context.token_expiry_time = 1  # so it refreshes before the next call
        again = await c.call_tool('search_movie_titles', {'query': 'dune'})
        assert len(tools) == 16 and '"items"' in queue.content[0].text and 'Dune' in again.content[0].text and store.tokens.refresh_token != old.refresh_token, (tools, queue, again)
        print(f'PASS  Python SDK, {sys.argv[1]}: signed in, 16 tools, a call, a refresh')


async def newer():
    """The client that knows the revision without a handshake tries that one first, as the two chats do, and goes on to initialize."""
    sent = []

    async def note(r):
        await r.request.aread()
        sent.append((json.loads(r.request.content or b'{}').get('method'), r.status_code))
    async with httpx.AsyncClient(headers={'X-API-Key': s['keys']['member']}, event_hooks={'response': [note]}, follow_redirects=True, trust_env=False) as hc:
        async with Client(streamable_http_client(s['mcp'], http_client=hc), mode='auto') as c:
            tools, version = (await c.list_tools()).tools, c.protocol_version
    posts = [x for x in sent if x[0]]
    assert posts[:3] == [('server/discover', 400), ('initialize', 200), ('notifications/initialized', 202)] and all(x[1] == 200 for x in posts[3:]) \
        and version == '2025-11-25' and len(tools) == 16, (sent, version)
    print(f'PASS  Python SDK, {sys.argv[1]}: tries the newer revision once, then connects with {version}')


failed = 0
try:
    asyncio.run(main())
    asyncio.run(newer())
except BaseException as e:
    while getattr(e, 'exceptions', None):
        e = e.exceptions[0]
    print(f'FAIL  Python SDK, {sys.argv[1]}: {type(e).__name__} {str(e)[:300]}')
    failed = 1
finally:
    stand.stdin.close()
    stand.wait()
sys.exit(failed)
