#!/usr/bin/env python3
"""End-to-end stand: the MCP extension inside a real, temporary Streamline. Tests what openspec/specs promises, not the guest's code.

    python3 -I stand/test.py [scenario ...]

STAND_SERVER  server binary built by stand/build-server.py
STAND_WASM    extension module (default: mcp.wasm as build.sh leaves it; refused when older than guest/)
STAND_TMP     where the temporary servers live (default: the system's temporary directory)
STAND_KEEP=1  keep that directory
"""
import contextlib
import hashlib
import json
import os
import re
import shutil
import socket
import sys
import tempfile
import threading
import time
import urllib.parse as U
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
sys.dont_write_bytecode = True
from harness import INDEXER_SECRET, RAW, Host, Jellyfin, clone_rows, request, serve  # noqa: E402
from oauth import BACK, CHATGPT, CLAUDE, CLIENT, CODE, GATE, READ, WRITE, Documents, SignIn, discover, form, get  # noqa: E402

SERVER = os.environ.get('STAND_SERVER', 'stand-server')
LIMIT = 10_000_000_000
TOOLS = {t['name']: t for t in json.loads((HERE / 'tools.json').read_text())}
OWN_TOOLS = ['cancel_download', 'download_alternatives', 'get_playback_status', 'replace_download']
STAYS_INSIDE = ['add_movie_to_library', 'add_series_to_library', 'control_download', 'download_queue', 'download_status']
READ_TOOLS = ['download_queue', 'download_status', 'get_playback_status', 'get_series_details', 'search_movie_titles', 'search_series_titles']
GUIDE = re.findall(r'```yaml\n(.*?)```', (HERE.parent / 'docs/wiki/MCP.md').read_text(), re.S)
WHOLE = next((b for b in GUIDE if b.startswith('extensions:') and 'jellyfin_paths' in b), None)
# Answers with a status of success that Streamline never gives to a change.
SENSELESS = {'a page of a proxy': dict(body='<!doctype html><title>Sign in</title>', ctype='text/html'), 'other JSON': dict(body='{"error":"sign in"}'), 'empty': dict(body='')}
# Answers without a status of success that Streamline does not give either.
UNKNOWN_WORDS = dict(code=403, body='{"message":"policy denied"}')  # a refusal in Streamline's form that it never gives
NO_ROLE = dict(code=403, body='{"message":"editor role required"}')  # Streamline has no such role
NO_KEY = dict(code=401, body='{"message":"authentication required"}')  # Streamline's words for a request without a key, and a gateway's for any
OWN_PAGE = dict(code=200, body='<!doctype html><title>Streamline</title><div id="app">Gateway: login required</div>', ctype='text/html')  # with the marks of Streamline's page
OWN_CODE = dict(code=422, body='{"code":"grab_rejected","message":"Gateway failed after successful dispatch"}')  # Streamline's code, and not its words
FOREIGN = {"a page like Streamline's own": OWN_PAGE, "Streamline's code with other words": OWN_CODE, "a proxy's JSON": UNKNOWN_WORDS, 'a role that does not exist': NO_ROLE, 'a demand for a key': NO_KEY, 'a redirect': dict(code=302, body=''), 'HTTP 408': dict(code=408, body=''), "a proxy's 403": dict(code=403, body='<html>no</html>', ctype='text/html'),
           "a proxy's 404": dict(code=404, body='<html>no</html>', ctype='text/html')}
results, answers, scenarios = [], [], []
issued = SignIn.secrets  # every code and token a sign-in gave


def check(name, ok, detail=''):
    results.append((name, bool(ok)))
    print(('PASS  ' if ok else 'FAIL  ') + name + ('' if ok else f'\n      got: {str(detail)[:400]}'), flush=True)
    return bool(ok)


def scenario(f):
    scenarios.append(f)
    return f


# --- MCP client -------------------------------------------------------------------------------------------------

def post(host, body, headers, method='POST'):
    code, text, h = request(host.http, method, host.url + '/extensions/mcp/', body,
                            {'Accept': 'application/json, text/event-stream', **headers})
    answers.append(text)
    answers.append(str(h))
    return code, text, h


def rpc(host, key, method, params=None, headers=None, id=1):
    msg = {'jsonrpc': '2.0', 'id': id, 'method': method, **({} if params is None else {'params': params})}
    code, text, _ = post(host, msg, {**({'X-API-Key': host.keys[key]} if key else {}), **(headers or {})})
    try:
        return code, json.loads(text)
    except ValueError:
        return code, text


class Answer:
    """A tools/call outcome. `ok` only when HTTP, JSON-RPC and the tool all report success."""

    def __init__(self, code, body):
        self.code, self.body = code, body
        result = body.get('result') if isinstance(body, dict) else None
        self.ok = code == 200 and isinstance(result, dict) and not result.get('isError')
        self.data = (result or {}).get('structuredContent') or {}
        self.text = ' '.join(c.get('text', '') for c in (result or {}).get('content', []))
        if isinstance(body, dict) and 'error' in body:
            self.text = str(body['error'].get('message'))
        # An error the extension reported itself; a crash or timeout is the host's plain text, not this.
        self.failed = isinstance(body, dict) and not self.ok and bool(self.text)

    def __repr__(self):
        return f'HTTP {self.code} {json.dumps(self.body)}'


def call(host, tool, args=None, key='member', headers=None):
    return Answer(*rpc(host, key, 'tools/call', {'name': tool, 'arguments': args or {}}, headers))


def says(answer, pattern):
    return re.search(pattern, answer.text, re.I)


# --- library helpers (through the host's own API) ----------------------------------------------------------------

def movie(host, tmdb):
    code, page = host.rest('GET', '/movies?limit=100')
    assert code == 200, page
    return next((m for m in page['items'] if m['tmdb_id'] == tmdb), None)


def ensure_movie(host, tmdb):
    if m := movie(host, tmdb):
        return m['id']
    code, m = host.rest('POST', '/movies', {'tmdb_id': tmdb})
    assert code == 201, m
    return m['id']


def series(host, tvdb):
    code, page = host.rest('GET', '/series?limit=100')
    assert code == 200, page
    row = next((s for s in page['items'] if s['tvdb_id'] == tvdb), None)
    return row and host.rest('GET', f"/series/{row['id']}")[1]


def ensure_series(host, tvdb):
    if not (s := series(host, tvdb)):
        code, s = host.rest('POST', '/series', {'tvdb_id': tvdb, 'preset': 'none'})
        assert code == 201, s
    return s['id']


def queue(host):
    code, q = host.rest('GET', '/activity/queue')
    assert code == 200, q
    return q['items']


def blocked(host):
    """Titles of the releases that Streamline blocks. Up to 4.2.0 its API does not tell them."""
    with host.core_db() as db:
        return [t for t, in db.execute('select title from download_records where rejected')]


def titled(host, title):
    return [q for q in queue(host) if q['title'] == title]


def offer(host, tool, args, *releases, key='member'):
    """Put releases on the indexer, search through the extension, return {title: option}."""
    host.fakes.releases = list(releases)
    a = call(host, tool, args, key)
    assert a.ok, f'{tool} {args}: {a}'
    return {r['title']: r for r in a.data['releases']}


def pack(show, season, size, count=12):
    return [(f"{show.replace(' ', '.')}.S{season:02}E{n:02}.1080p.mkv", size) for n in range(1, count + 1)]


def choice_table(db):
    """The guest's choices table and its expiry column, found by meaning: the contract names neither."""
    for (t,) in db.execute("select name from sqlite_master where type='table'"):
        if t.startswith('oauth_'):
            continue
        columns = db.execute(f'pragma table_info("{t}")').fetchall()
        expiry = next((c[1] for c in columns if re.search('expir', c[1], re.I)), None)
        if expiry:
            return t, expiry, columns
    raise AssertionError('no table with an expiry column in the extension store')


def as_seconds(v):
    if isinstance(v, str) and not re.fullmatch(r'\d+(\.\d+)?', v):
        t = datetime.fromisoformat(re.sub(r'(\.\d{6})\d*', r'\1', v).replace('Z', '+00:00').replace(' +0000 UTC', '+00:00'))
        return t.replace(tzinfo=t.tzinfo or timezone.utc).timestamp()
    v = float(v)
    while v > 1e11:
        v /= 1000
    return v


# --- scenarios ----------------------------------------------------------------------------------------------------

@scenario
def protocol(h, _):
    init = {'protocolVersion': '2025-06-18', 'capabilities': {}, 'clientInfo': {'name': 'stand', 'version': '1'}}
    code, b = rpc(h, 'admin', 'initialize', init)
    r = b.get('result', {}) if isinstance(b, dict) else {}
    check('initialize answers with version, server info, tools and resources',
          code == 200 and r.get('protocolVersion') == '2025-06-18' and r.get('serverInfo', {}).get('name')
          and 'tools' in r.get('capabilities', {}) and 'resources' in r.get('capabilities', {}), b)
    code, b = rpc(h, 'admin', 'initialize', {**init, 'protocolVersion': '1999-01-01'})
    offered = b.get('result', {}).get('protocolVersion') if isinstance(b, dict) else None
    code, b2 = rpc(h, 'admin', 'initialize', {**init, 'protocolVersion': offered})
    check('an unknown protocol version is answered with one the server supports',
          offered and offered != '1999-01-01' and b2.get('result', {}).get('protocolVersion') == offered, b)
    auth = {'X-API-Key': h.keys['member']}
    code, text, _ = post(h, {'jsonrpc': '2.0', 'method': 'notifications/initialized'}, auth)
    check('a notification answers 202 with no body', (code, text) == (202, ''), (code, text))
    check('ping answers an empty result', rpc(h, 'member', 'ping') == (200, {'jsonrpc': '2.0', 'id': 1, 'result': {}}),
          rpc(h, 'member', 'ping'))
    code, b = rpc(h, 'member', 'ping', id='text-id')
    check('a string id comes back unchanged', isinstance(b, dict) and b.get('id') == 'text-id', b)
    code, b = rpc(h, 'member', 'no/such')
    check('an unknown method is -32601', isinstance(b, dict) and b.get('error', {}).get('code') == -32601, b)
    code, text, _ = post(h, b'{"jsonrpc": "2.0", "id": 1,', auth)
    check('bad JSON is -32700', '-32700' in text, (code, text))
    code, text, _ = post(h, [{'jsonrpc': '2.0', 'id': 1, 'method': 'ping'}, {'jsonrpc': '2.0', 'id': 2, 'method': 'ping'}], auth)
    check('a batch array is refused', code in (200, 400) and '"error"' in text and '"result"' not in text, (code, text))
    for method in ('GET', 'DELETE'):
        code, text, _ = post(h, None, auth, method)
        check(f'{method} answers 405', code == 405, (code, text))
    code, b = rpc(h, 'member', 'ping', headers={'MCP-Protocol-Version': '1999-01-01'})
    check('an unsupported MCP-Protocol-Version header answers 400', code == 400, (code, b))
    code, b = rpc(h, 'member', 'ping', headers={'MCP-Protocol-Version': '2025-06-18'})
    check('a supported MCP-Protocol-Version header is accepted', code == 200, (code, b))

    # What newer clients send first: the revision without a handshake. This server has only the older ones, and the
    # specification of 2026-07-28 tells them to go on to initialize after a 400 without one of its own error codes.
    new = '2026-07-28'
    code, b = rpc(h, 'member', 'server/discover', {'_meta': {'io.modelcontextprotocol/protocolVersion': new, 'io.modelcontextprotocol/clientCapabilities': {}}},
                  {'MCP-Protocol-Version': new, 'Mcp-Method': 'server/discover'}, 'discover-1')
    check('a probe for the newer revision: 400, no error of that revision, and the versions there are', code == 400 and b['id'] == 'discover-1'
          and not -32099 <= b['error']['code'] <= -32020 and '2025-11-25' in b['error']['message'], (code, b))
    code, b = rpc(h, 'member', 'resources/list')
    listed = b.get('result', {}).get('resources', []) if isinstance(b, dict) else []
    check('resources/list has the two cards', [x.get('name') for x in listed] == ['streamline-downloads', 'streamline-titles'], b)
    uri = listed[1]['uri']
    code, b = rpc(h, 'member', 'resources/read', {'uri': uri})
    got = (b.get('result', {}).get('contents') or [{}])[0] if isinstance(b, dict) else {}
    check('resources/read returns the page', got.get('uri') == uri and '<html' in got.get('text', '').lower()
          and got.get('mimeType') == 'text/html;profile=mcp-app', b)
    old = uri[:-len('0123456789ab.html')] + '0123456789ab.html'
    earlier = rpc(h, 'member', 'resources/read', {'uri': old})[1]
    page = (earlier.get('result', {}).get('contents') or [{}])[0] if isinstance(earlier, dict) else {}
    check('an earlier address of a card opens the present page', page == {**got, 'uri': old}, earlier)
    code, b = rpc(h, 'member', 'resources/read', {'uri': 'ui://streamline/none'})
    check('an unknown resource is an error', isinstance(b, dict) and 'error' in b, b)


@scenario
def tool_list(h, _):
    code, b = rpc(h, 'member', 'tools/list')
    tools = {t['name']: t for t in b['result']['tools']}
    check('tools/list has exactly the 16 tools',
          sorted(tools) == sorted([*TOOLS, *OWN_TOOLS]), sorted(tools))
    changed = {'get_series_details': ({'tvdb_id', 'season', 'offset'}, {'tvdb_id'}),
               'add_series_to_library': ({'tvdb_id', 'confirm'}, {'tvdb_id', 'confirm'})}
    for name, fixed in TOOLS.items():
        s, f = tools.get(name, {}).get('inputSchema', {}), fixed['inputSchema']
        want = changed.get(name, (set(f.get('properties', {})), set(f.get('required', []))))
        got = set(s.get('properties', {})), set(s.get('required', []))
        check(f'{name}: arguments as in the contract', got == want and s.get('additionalProperties') is False, s)
        # Without these two hints clients take adding a movie for something destructive.
        hints = {'destructiveHint': False, 'readOnlyHint': False} if name == 'add_movie_to_library' else fixed.get('annotations')
        hints = {'idempotentHint': False, 'openWorldHint': name not in STAYS_INSIDE, **hints}  # every tool tells these two
        check(f'{name}: annotations as in the contract', tools.get(name, {}).get('annotations') == hints,
              tools.get(name, {}).get('annotations'))
    links = {n: t['_meta'] for n, t in tools.items() if '_meta' in t}
    check('the searches and the two lists point at a card, no other tool does', set(links) == {'download_queue', 'download_status', 'search_movie_titles',
          'search_series_titles', 'search_movie_releases', 'search_series_releases'} and all(list(m) == ['ui'] for m in links.values()), links)
    code, b = rpc(h, 'member', 'tools/call', {'name': 'no_such_tool', 'arguments': {}})
    check('an unknown tool is a JSON-RPC error', isinstance(b, dict) and 'error' in b and 'result' not in b, b)
    mark = len(h.proxy.log)
    for tool, args in (('search_movie_titles', {}), ('search_movie_titles', {'query': 5}),
                       ('search_movie_titles', {'query': 'dune', 'extra': 1}),
                       ('search_movie_titles', {'query': 'dune', 'year': 70000}),
                       ('search_movie_releases', {'movie_id': -1}), ('search_movie_releases', {'movie_id': '1'}),
                       ('search_series_releases', {'series_id': 1, 'season': 1, 'episode': 0}),
                       ('add_movie_to_library', {'tmdb_id': 603, 'confirm': 'true'}),
                       ('add_series_to_library', {'tmdb_tv_id': 1, 'confirm': True}),
                       ('control_download', {'id': 1, 'action': 'delete'})):
        a = call(h, tool, args, 'admin')
        check(f'bad arguments refused: {tool} {json.dumps(args)}', a.failed and a.text, a)
    writes = [e for e in h.proxy.since(mark) if not re.search('/auth/me', e['path'])]
    check('bad arguments never reach the host', not writes, writes)


@scenario
def credentials(h, _):
    k = h.keys
    mark = len(h.proxy.log)
    add = {'jsonrpc': '2.0', 'id': 1, 'method': 'tools/call',
           'params': {'name': 'search_movie_titles', 'arguments': {'query': 'dune'}}}
    cases = {'no key': {}, 'empty X-API-Key': {'X-API-Key': ''}, 'blank X-API-Key': {'X-API-Key': '  '},
             'empty Bearer': {'Authorization': 'Bearer '}, 'Basic instead of Bearer': {'Authorization': 'Basic YTpi'},
             'two different keys': {'X-API-Key': k['admin'], 'Authorization': 'Bearer ' + k['member']}}
    for name, headers in cases.items():
        codes = [post(h, {'jsonrpc': '2.0', 'id': 1, 'method': m}, headers)[0]
                 for m in ('initialize', 'tools/list', 'ping')] + [post(h, add, headers)[0]]
        check(f'{name}: 401 on initialize, tools/list, ping and a tool', codes == [401] * 4, codes)
    check('none of those calls reached the host', not h.proxy.since(mark), h.proxy.since(mark))
    init = {'jsonrpc': '2.0', 'id': 1, 'method': 'initialize', 'params': {
        'protocolVersion': '2025-06-18', 'capabilities': {}, 'clientInfo': {'name': 's', 'version': '1'}}}
    listing = {'jsonrpc': '2.0', 'id': 1, 'method': 'tools/list'}
    for name, body in (('initialize', init), ('tools/list', listing)):
        code = post(h, body, {'X-API-Key': 'sl_wrong'})[0]
        check(f'a key the host refuses: 401 on {name}', code == 401, code)
        check(f'Bearer works on {name}', post(h, body, {'Authorization': 'Bearer ' + k['member']})[0] == 200)
    same = post(h, listing, {'X-API-Key': k['member'], 'Authorization': 'Bearer ' + k['member']})
    check('the same key in both headers is accepted', same[0] == 200, same[:2])
    with h.proxy.fault('.'):
        code, text, _ = post(h, init, {'X-API-Key': k['member']})
        check('initialize while the host fails is neither success nor 401',
              code != 401 and '"result"' not in text, (code, text))
    for name, reply in {'no account': dict(body='{}'), **SENSELESS}.items():
        with h.proxy.fault('/auth/me$', code=200, **reply):
            got = [post(h, body, {'X-API-Key': k['admin']})[:2] for body in (init, listing, add)]
        check(f'a success without a readable account ({name}): 502 on initialize, tools/list and a tool, and the reason',
              all(code == 502 and 'could not be checked whose API key this is' in text and '"result"' not in text for code, text in got), got)
    for name, reply in {**FOREIGN, "a proxy's 401": dict(code=401, body='<html>no</html>', ctype='text/html'), "a proxy's 401 in JSON": dict(UNKNOWN_WORDS, code=401)}.items():
        with h.proxy.fault('/auth/me$', **reply):
            code, text, _ = post(h, init, {'X-API-Key': k['admin']})
        check(f'{name} instead of an account is no verdict on the key: 502', code == 502 and 'could not be checked whose API key this is' in text, (code, text))
    mark = len(h.proxy.log)
    call(h, 'search_movie_titles', {'query': 'dune'}, headers={'X-Forwarded-For': '10.6.6.6'})
    seen = [{a.lower(): b for a, b in e['headers'].items()}.get('x-forwarded-for', '') for e in h.proxy.since(mark)]
    check("the caller's address goes on as X-Forwarded-For, a claimed one does not replace it",
          seen and all(s.split(',')[-1].strip() == '127.0.0.1' for s in seen), seen)


@scenario
def roles(h, _):
    m = ensure_movie(h, 157336)
    mark = len(h.proxy.log)
    a = call(h, 'add_movie_to_library', {'tmdb_id': 949, 'confirm': True}, 'request_only')
    check('request_only cannot add a movie, and is told it is the role',
          a.failed and says(a, r'role|request') and not says(a, 'read-only') and not movie(h, 949), a)
    a = call(h, 'add_series_to_library', {'tvdb_id': 269613, 'confirm': True}, 'request_only')
    check('request_only cannot add a series', a.failed and not series(h, 269613), a)
    for tool, args in (('add_movie_to_library', {'tmdb_id': 949, 'confirm': True}),
                       ('add_series_to_library', {'tvdb_id': 269613, 'confirm': True}),
                       ('search_movie_releases', {'movie_id': m})):
        a = call(h, tool, args, 'admin_read')
        check(f'a read-only key is told so: {tool}', a.failed and says(a, 'read-only'), a)
    a = call(h, 'search_movie_titles', {'query': 'interstellar'}, 'admin_read')
    check('a read-only key can read', a.ok and a.data['movies'][0]['tmdb_id'] == 157336, a)
    a = call(h, 'search_movie_releases', {'movie_id': m}, 'request_only')
    check('request_only cannot search releases', a.failed, a)
    done = [e for e in h.proxy.since(mark, '^(POST|PATCH)') if e.get('status', 0) < 300]
    check('no write of these was accepted by the host', not done, done)
    told = {who: call(h, 'download_queue', {}, who).body['result']['_meta'].get('streamline/control') for who in ('admin', 'member', 'request_only', 'admin_read')}
    check('the answers tell the cards whose role may change downloads', told == {'admin': True, 'member': False, 'request_only': False, 'admin_read': True}, told)


@scenario
def movie_titles(h, _):
    mid = ensure_movie(h, 157336)
    a = call(h, 'search_movie_titles', {'query': 'interstellar'})
    row = (a.data.get('movies') or [{}])[0]
    check('search_movie_titles: a library movie has its movie_id',
          a.ok and row.get('movie_id') == mid and row.get('already_added') is True and row['title'] == 'Interstellar'
          and row['year'] == 2014 and row['tmdb_id'] == 157336 and row['original_title'] == 'Interstellar', a)
    check('the text content carries the same data', json.dumps(157336) in a.text, a)
    a = call(h, 'search_movie_titles', {'query': 'arrival'})
    row = (a.data.get('movies') or [{}])[0]
    check('search_movie_titles: a new title has no movie_id',
          a.ok and row.get('tmdb_id') == 329865 and not row.get('movie_id') and not row.get('already_added'), a)
    a = call(h, 'search_movie_titles', {'query': 'dune', 'year': 1984})
    check('and is the exact match', a.data['movies'][0].get('exact_match') is True, a)
    b = call(h, 'search_movie_titles', {'query': 'dune'})
    check('two films of one name: neither is', b.ok and len(b.data['movies']) == 2 and not any('exact_match' in m for m in b.data['movies']), b)
    check('search_movie_titles: the year narrows', a.ok and [x['tmdb_id'] for x in a.data['movies']] == [841], a)
    a = call(h, 'search_movie_titles', {'query': 'zzz nothing'})
    check('search_movie_titles: nothing found is an empty list', a.ok and a.data.get('movies') == [], a)
    a = call(h, 'search_movie_titles', {'query': 'provider down'})
    check('search_movie_titles: a failing provider is an error', a.failed, a)
    # More library rows than one page of the host's list, all matching the title.
    alien = ensure_movie(h, 348)
    with h.core_db() as db:
        clone_rows(db, 'movies', 'tmdb_id=348', 230, lambda i: {
            'tmdb_id': 9_000_000 + i, 'title': f'Alien {"A" if i % 2 else "z"} {i}',
            'create_time': ('2001' if i % 2 else '2098') + '-01-01 00:00:00+00:00'})
    try:
        assert h.rest('GET', '/movies?with_total=true')[1].get('total', 231) >= 231
        a = call(h, 'search_movie_titles', {'query': 'alien'})
        row = (a.data.get('movies') or [{}])[0]
        check('the movie_id is found in a library of several pages, or the answer says it is partial',
              a.ok and row.get('movie_id') == alien or says(a, 'partial|incomplete'), a)
    finally:
        with h.core_db() as db:
            db.execute('delete from movies where tmdb_id >= 9000000')


@scenario
def add_movie(h, _):
    mark = len(h.proxy.log)
    for args in ({'tmdb_id': 603}, {'tmdb_id': 603, 'confirm': False}):
        a = call(h, 'add_movie_to_library', args)
        check(f'add_movie without confirm:true is refused: {args}', a.failed and not movie(h, 603), a)
    check('and nothing was posted', not h.proxy.since(mark, '^(POST|PATCH) /api/v1/movies'))
    a = call(h, 'add_movie_to_library', {'tmdb_id': 603, 'confirm': True})
    real = movie(h, 603) or {}
    check('a member adds a movie with monitoring off',
          a.ok and a.data.get('monitored') is False and real.get('monitored') is False
          and a.data.get('movie_id') == a.data.get('id') == real.get('id')
          and (a.data['title'], a.data['tmdb_id'], a.data['year']) == ('The Matrix', 603, 1999), (a, real))
    h.rest('PATCH', f"/movies/{real['id']}", {'monitored': True})
    a = call(h, 'add_movie_to_library', {'tmdb_id': 603, 'confirm': True})
    check('an existing movie keeps its settings',
          a.ok and a.data.get('monitored') is True and a.data.get('movie_id') == real['id']
          and movie(h, 603)['monitored'] is True, a)
    a = call(h, 'add_movie_to_library', {'tmdb_id': 999999, 'confirm': True})
    check('adding an unknown movie is an error', a.failed, a)
    with h.proxy.fault('^POST /api/v1/movies$', code=None, forward=True):
        a = call(h, 'add_movie_to_library', {'tmdb_id': 348, 'confirm': True})
    assert movie(h, 348), 'the scenario needs the host to have added it'
    check('added, but the answer was lost: says that it is there and monitored, not that it failed',
          a.failed and says(a, 'in the library.*IS monitored.*not certain'), a)
    for name, reply in FOREIGN.items():
        h.rest('DELETE', f"/movies/{movie(h, 348)['id']}")
        with h.proxy.fault('^POST /api/v1/movies$', forward=True, **reply):
            a = call(h, 'add_movie_to_library', {'tmdb_id': 348, 'confirm': True})
        check(f'added, but answered with {name}: says that it is there and monitored', movie(h, 348) and a.failed and says(a, 'in the library.*IS monitored') and not says(a, 'nothing was changed|already'), a)
    for name, words in (('a refusal of the role in the right words', '{"message":"member role required"}'), ("Streamline's words for a film that is there", '{"message":"movie already exists: tmdb_id 348"}')):
        h.rest('DELETE', f"/movies/{movie(h, 348)['id']}")
        with h.proxy.fault('^POST /api/v1/movies$', forward=True, code=409 if 'exists' in words else 403, body=words):
            a = call(h, 'add_movie_to_library', {'tmdb_id': 348, 'confirm': True})
        check(f'added, but answered with {name}: does not say who added it', movie(h, 348)['monitored'] and says(a, 'IS monitored') and says(a, 'not certain|Who added it is not known') and not says(a, 'nothing was changed|already'), a)
    # The library tells what is there after an answer that is not Streamline's.
    added, mark = movie(h, 348), len(h.proxy.log)
    with h.proxy.fault('^POST /api/v1/movies$', **UNKNOWN_WORDS):
        a = call(h, 'add_movie_to_library', {'tmdb_id': 348, 'confirm': True})
    check('there before and monitored, and the add refused in words that are not known: says so and leaves its monitoring', a.failed and says(a, f'library ID {added["id"]} and IS monitored.*not certain')
          and not says(a, 'nothing was changed') and movie(h, 348)['monitored'] is True and not h.proxy.since(mark, '^PATCH'), a)
    h.rest('PATCH', f"/movies/{added['id']}", {'monitored': False})
    with h.proxy.fault('^POST /api/v1/movies$', **UNKNOWN_WORDS):
        a = call(h, 'add_movie_to_library', {'tmdb_id': 348, 'confirm': True})
    check('there before and not monitored: that is what was asked for', a.ok and a.data['movie_id'] == added['id'] and a.data['monitored'] is False, a)
    h.rest('DELETE', f"/movies/{added['id']}")
    with h.proxy.fault('^POST /api/v1/movies$', **UNKNOWN_WORDS):
        a = call(h, 'add_movie_to_library', {'tmdb_id': 348, 'confirm': True})
    check('not there: not known, and not called refused', a.failed and says(a, 'not known whether.*not in the library now') and not movie(h, 348), a)
    with h.proxy.fault('^POST /api/v1/movies$', forward=True, **UNKNOWN_WORDS), h.proxy.fault('^GET /api/v1/movies[?]'):
        a = call(h, 'add_movie_to_library', {'tmdb_id': 348, 'confirm': True})
    check('and with the library unreadable: not known, and may be monitored', a.failed and says(a, 'not known whether.*could not be read.*may be monitored'), a)
    h.rest('DELETE', f"/movies/{movie(h, 348)['id']}")
    with h.proxy.fault('^PATCH /api/v1/movies/', forward=True, **UNKNOWN_WORDS):
        a = call(h, 'add_movie_to_library', {'tmdb_id': 348, 'confirm': True})
    check('monitoring was turned off, but something else answered: the film itself proves it', a.ok and a.data['monitored'] is False and movie(h, 348)['monitored'] is False, a)
    unconfirmed(h, 'add_movie_to_library', 'tmdb_id', 'movies', [438631, 841, 329865, 949, 348], movie)


def unconfirmed(h, tool, arg, table, ids, read):
    """Adding works, turning monitoring off does not (or the host does not confirm it)."""
    broken = {
        'PATCH refused with 500': dict(code=500),
        'PATCH drops the connection': dict(code=None),
        'PATCH answers 200 without JSON': dict(code=200, body=f'<html>{RAW}</html>', ctype='text/html'),
        'PATCH answers 200 with monitored:true': dict(code=200, body='{"id":1,"title":"x","monitored":true,"year":1}'),
        'PATCH answers 200 with {}': dict(code=200, body='{}')}
    for (name, reply), id in zip(broken.items(), ids):
        if had := read(h, id):
            code, _ = h.rest('DELETE', f'/{table}/{had["id"]}')
            assert code in (200, 204), code
        with h.proxy.fault(rf'^PATCH /api/v1/{table}/', **reply):
            a = call(h, tool, {arg: id, 'confirm': True})
        real = read(h, id) or {}
        assert real.get('monitored') is True, f'the scenario needs a monitored row: {real}'
        check(f'{tool}: {name}: says it was added and is monitored, never monitored:false',
              a.code == 200 and a.data.get('monitored') is not False and says(a, 'added|in the library')
              and says(a, 'monitor') and not re.search(r'"monitored"\s*:\s*false', a.text), a)


@scenario
def movie_releases(h, _):
    mid = ensure_movie(h, 157336)
    rel, t = h.fakes.release, 'Interstellar 2014 1080p BluRay x264-'
    rows = [rel(t + 'OK', 3 * 10**9), rel(t + 'EXACT', LIMIT), rel(t + 'OVER', LIMIT + 1), rel(t + 'ZERO', 0),
            rel('Interstellar 2014 480p BluRay x264-LOW', 10**9), rel(t + 'NEGATIVE', -5)]
    h.fakes.releases = rows
    code, direct = h.rest('POST', f'/movies/{mid}/search')
    rejected = {r['title'][-4:]: r['rejected'] for r in direct}
    check('control: the host itself returns the oversized, unknown-size and rejected releases',
          code == 200 and {'OVER', 'ZERO'} <= set(rejected) and rejected.get('-LOW'), direct)
    got = offer(h, 'search_movie_releases', {'movie_id': mid}, *rows)
    check('only eligible releases are offered, exactly 10 GB included', set(got) == {t + 'OK', t + 'EXACT'}, got)
    a = call(h, 'search_movie_releases', {'movie_id': mid})
    left = a.data.get('left_out_by_size', {})
    check('what was left out for its size is counted, with the limit and who can change it', left.get('limit_gb') == 10 and left.get('larger') == 1
          and left.get('unknown_size', 0) >= 1 and says(a, r'limit of 10 GB') and says(a, "max_release_gb.*configuration file"), a)
    row = got.get(t + 'OK', {})
    check('an option has id, title, size, seeders, resolution, indexer and no link',
          row.get('id') and row.get('size_bytes') == 3 * 10**9 and row.get('seeders') == 9
          and row.get('resolution') == '1080p' and row.get('indexer') == 'fake'
          and set(row) <= {'id', 'title', 'size_bytes', 'seeders', 'resolution', 'indexer'}, row)
    got = offer(h, 'search_movie_releases', {'movie_id': mid}, rel(t + 'NOCOUNT', 10**9, seeders=None), rel(t + 'NOBODY', 10**9, seeders=0))
    check('an unknown number of seeders is left out, a reported zero is not', len(got) == 2 and 'seeders' not in got[t + 'NOCOUNT'] and got[t + 'NOBODY'].get('seeders') == 0, got)
    got = offer(h, 'search_movie_releases', {'movie_id': mid}, *[rel(f'{t}N{i}', 10**9) for i in range(25)])
    check('at most 15 options', len(got) == 15, len(got))
    check('choice ids are long and unique', len({r['id'] for r in got.values()}) == len(got)
          and min(len(r['id']) for r in got.values()) >= 16, got)
    a = call(h, 'search_movie_releases', {'movie_id': mid})
    check('the answer names its film; the text stays the releases alone', a.ok and (a.data.get('title'), a.data.get('year')) == ('Interstellar', 2014)
          and 'poster_url' not in a.data and '"year"' not in a.text, a)
    call(h, 'search_movie_titles', {'query': 'dune', 'year': 2021})  # Streamline tells a poster here only
    dune, poster = ensure_movie(h, 438631), 'https://image.tmdb.org/t/p/w185/v1tRXZ4JtD2Iv6fjkPvT4GiwslV.jpg'
    mark = len(h.proxy.log)
    a = call(h, 'search_movie_releases', {'movie_id': dune})
    check('and has the poster of the title search, without another one', a.ok and a.data.get('poster_url') == poster and not h.proxy.since(mark, '/search/movie'), a)
    h.fakes.releases = [rel('Dune 2021 1080p BluRay x264-OK', 10**9)]
    with h.proxy.fault(rf'^GET /api/v1/movies/{dune}$', code=500):
        a = call(h, 'search_movie_releases', {'movie_id': dune})
    check('a film that cannot be read costs only its name', a.ok and set(a.data) == {'releases'} and a.data['releases'], a)
    h.rest('PATCH', f'/movies/{dune}', {'monitored': True})
    mark = len(h.proxy.log)
    a = call(h, 'add_movie_to_library', {'tmdb_id': 438631, 'confirm': True})
    b = call(h, 'search_movie_releases', {'movie_id': a.data.get('movie_id')})
    check('an old card adds a film that is there already: its releases, and no setting is changed', b.ok and b.data['releases'] and a.data['movie_id'] == dune
          and movie(h, 438631)['monitored'] is True and not h.proxy.since(mark, '^(PATCH|PUT|DELETE)'), (a, b))
    check('no eligible release is an empty list', offer(h, 'search_movie_releases', {'movie_id': mid}) == {})
    h.fakes.down = True
    try:
        a = call(h, 'search_movie_releases', {'movie_id': mid})
    finally:
        h.fakes.down = False
    check('no indexer answering is an error, not an empty list', a.failed, a)
    a = call(h, 'search_movie_releases', {'movie_id': 424242})
    check('releases of a movie not in the library: an error', a.failed, a)


@scenario
def movie_choice(h, _):
    mid = ensure_movie(h, 157336)
    title = 'Interstellar 2014 1080p BluRay x264-PICK'
    pick = offer(h, 'search_movie_releases', {'movie_id': mid}, h.fakes.release(title, 3 * 10**9))[title]['id']
    adds, mark = h.fakes.adds, len(h.proxy.log)
    start = {'choice_id': pick, 'confirm': True}
    for name, tool, args, key in (
            ('without confirm', 'start_movie_download', {'choice_id': pick}, 'member'),
            ('with confirm:false', 'start_movie_download', {'choice_id': pick, 'confirm': False}, 'member'),
            ("with another user's key", 'start_movie_download', start, 'admin'),
            ("with the same user's other key", 'start_movie_download', start, 'member2'),
            ('through the series tool', 'start_series_download', start, 'member'),
            ('an invented id', 'start_movie_download', {'choice_id': 'x' * 32, 'confirm': True}, 'member')):
        a = call(h, tool, args, key)
        check(f'a choice is refused {name}', a.failed, a)
    check('none of those reached the grab', h.fakes.adds == adds and not h.proxy.since(mark, '/grab'))
    a = call(h, 'start_movie_download', start)
    real = titled(h, title)
    check('and is still good for its owner: the download starts',
          a.ok and h.fakes.adds == adds + 1 and len(real) == 1 and a.data.get('movie_id') == mid
          and a.data.get('dispatched_at'), a)
    check('download_id is the real queue record', real and a.data.get('download_id') == real[0]['id'], (a, real))
    mark = len(h.proxy.log)
    a = call(h, 'start_movie_download', start)
    check('a used choice is refused before the grab', a.failed and not h.proxy.since(mark, '/grab'), a)

    title = 'Interstellar 2014 1080p BluRay x264-RACE'
    pick = offer(h, 'search_movie_releases', {'movie_id': mid}, h.fakes.release(title, 3 * 10**9))[title]['id']
    adds, mark, gate = h.fakes.adds, len(h.proxy.log), threading.Barrier(6)

    def go(_):
        gate.wait()
        return call(h, 'start_movie_download', {'choice_id': pick, 'confirm': True})
    with ThreadPoolExecutor(6) as pool:
        out = list(pool.map(go, range(6)))
    grabs = h.proxy.since(mark, '/grab')
    check('six parallel uses of one choice: one success, one grab, one torrent',
          sum(a.ok for a in out) == 1 and len(grabs) == 1 and h.fakes.adds == adds + 1, (out, len(grabs)))


@scenario
def grab_truth(h, _):
    mid = ensure_movie(h, 157336)
    t = 'Interstellar 2014 1080p BluRay x264-'

    def started(name, size=3 * 10**9):
        return {'choice_id': offer(h, 'search_movie_releases', {'movie_id': mid},
                                   h.fakes.release(t + name, size))[t + name]['id'], 'confirm': True}
    first = call(h, 'start_movie_download', started('TWIN'))
    before = {q['id'] for q in titled(h, t + 'TWIN')}
    second = call(h, 'start_movie_download', started('TWIN', 4 * 10**9))
    new = {q['id'] for q in titled(h, t + 'TWIN')} - before
    check('two downloads of one name: download_id is the new record, or left out and said so',
          first.ok and second.ok and len(new) == 1
          and (second.data.get('download_id') in new or 'download_id' not in second.data and len(second.text) > 20),
          (second, before, new))
    sizes = [2 * 10**9, 5 * 10**9]
    h.fakes.releases = [h.fakes.release(t + 'PAIR', s) for s in sizes]
    found = call(h, 'search_movie_releases', {'movie_id': mid}).data['releases']
    with ThreadPoolExecutor(2) as pool:
        pair = list(pool.map(lambda r: (r['size_bytes'], call(h, 'start_movie_download', {
            'choice_id': r['id'], 'confirm': True})), found))
    time.sleep(2.1)  # the host serves one queue snapshot for two seconds
    real = {q['size']: q['id'] for q in titled(h, t + 'PAIR')}
    check('two downloads of one name started at once: each download_id is its own record, or left out',
          sorted(real) == sizes and all(a.ok and a.data.get('download_id', real[s]) == real[s] for s, a in pair),
          (pair, real))
    args, adds = started('LOST'), h.fakes.adds
    with h.proxy.fault('/activity/'):
        a = call(h, 'start_movie_download', args)
    check('queue unreadable after the grab: started, no download_id, and said so',
          a.ok and h.fakes.adds == adds + 1 and 'download_id' not in a.data
          and says(a, r'download.?id|could not|unknown|not certain|queue'), a)
    for name, reply in (('500', dict(code=500)), ('a dropped connection', dict(code=None))):
        args, adds = started('BLIND' + name[:3].upper().replace(' ', '')), h.fakes.adds
        with h.proxy.fault('^POST .*/grab', forward=True, **reply):
            a = call(h, 'start_movie_download', args)
        check(f'the host grabbed but answered {name}: an error that sends the user to the queue',
              a.failed and h.fakes.adds == adds + 1 and says(a, 'queue|unconfirmed|may have|not confirmed'), a)
        a = call(h, 'start_movie_download', args)
        check(f'after {name} the choice is spent, no second grab', a.failed and h.fakes.adds == adds + 1, a)
    for name, reply in SENSELESS.items():
        args, adds = started('ODD' + name[:3].upper()), h.fakes.adds
        with h.proxy.fault('^POST .*/grab', code=200, **reply):
            a = call(h, 'start_movie_download', args)
        check(f'a success that is {name}: not called started, and the queue is named', a.failed and says(a, 'unconfirmed.*queue'), a)
        a = call(h, 'start_movie_download', args)
        check(f'after {name} the choice is spent too', a.failed and h.fakes.adds == adds and says(a, 'already used'), a)
    for name, reply in FOREIGN.items():
        args, adds = started('FOREIGN' + name[-3:].upper()), h.fakes.adds
        with h.proxy.fault('^POST .*/grab', forward=True, **reply):
            a = call(h, 'start_movie_download', args)
        check(f'started, but answered with {name}: unconfirmed', a.failed and h.fakes.adds == adds + 1 and says(a, 'unconfirmed.*queue'), a)
        a = call(h, 'start_movie_download', args)
        check(f'after {name} no second start', a.failed and h.fakes.adds == adds + 1 and says(a, 'already used'), a)
    args, adds = started('AGAIN'), h.fakes.adds
    call(h, 'start_movie_download', args)
    same = h.fakes.releases[0]
    again = offer(h, 'search_movie_releases', {'movie_id': mid}, same)[t + 'AGAIN']['id']
    a = call(h, 'start_movie_download', {'choice_id': again, 'confirm': True})
    check('a torrent already in the client is an error, in the words that Streamline has for it', a.failed and h.fakes.adds == adds + 1 and says(a, 'already exists in the download client'), a)
    args, adds = started('SPENT'), h.fakes.adds
    with h.store_db() as db:
        release, = db.execute('select release from choices where id=?', (args['choice_id'],)).fetchone()
        db.execute('update choices set release=? where id=?', (json.dumps({**json.loads(release), 'download_url': 'slr1.x'}), args['choice_id']))
    a = call(h, 'start_movie_download', args)
    check('and so is a link that Streamline no longer takes', a.failed and h.fakes.adds == adds and says(a, 'release link has expired'), a)


@scenario
def whose_download(h, _):
    """Streamline does not name the download that a start has made. A later one of the same release must not be taken for it."""
    film, show = {'movie_id': ensure_movie(h, 157336)}, {'series_id': ensure_series(h, 81189), 'season': 2}
    kinds = {'a film': ('movie', film, 'Interstellar 2014 1080p BluRay x264-{}'), 'an episode': ('series', {**show, 'episode': 11}, 'Breaking Bad S02E11 1080p BluRay x264-{}')}
    for kind, (word, where, name) in kinds.items():
        def pick(title, release, key='member'):
            return {'choice_id': offer(h, f'search_{word}_releases', where, release, key=key)[title]['id'], 'confirm': True}

        def clear():
            for q in fresh_queue(h):
                assert h.rest('DELETE', f"/activity/queue/{q['id']}")[0] == 204
        # Streamline tells only whole seconds for an episode, so more than one start.
        named = []
        for n in range(1 if word == 'movie' else 4):
            clear()
            title = name.format(f'PLAIN{n}')
            a = call(h, f'start_{word}_download', pick(title, h.fakes.release(title, 10**9)))
            named.append(a.ok and [a.data.get('download_id')] == [q['id'] for q in titled(h, title)])
        check(f'{kind}: a start names its download', all(named), (named, a))
        row = titled(h, title)[0]
        print('NOTE  created_at', row['created_at'], 'after an answer', a.data['dispatched_at'])

        for replacing in (False, True):
            clear()
            title = name.format('TWICE' + str(int(replacing)))
            release = h.fakes.release(title, 10**9)
            if replacing:
                old = name.format('BEFORE')
                a = call(h, f'start_{word}_download', pick(old, h.fakes.release(old, 10**9)))
                offered = alternatives(h, a.data['download_id'], release)
                args, tool, key = {'id': a.data['download_id'], 'choice_id': offered.data['releases'][0]['id'], 'confirm': True}, 'replace_download', 'admin'
            else:
                args, tool, key = pick(title, release), f'start_{word}_download', 'member'
            # An episode that is loading is wanted no more and cannot be searched, so then that is done later.
            other = pick(title, release, 'member2') if word == 'movie' or not replacing else None
            made = []

            def again():
                """Somebody removes the new download and starts the same release once more, before the answer arrives."""
                made.append(next(q['id'] for q in fresh_queue(h) if q['title'] == title))
                assert h.rest('DELETE', f'/activity/queue/{made[0]}')[0] == 204
                if word == 'series':
                    with h.core_db() as db:
                        db.execute("update episodes set status='wanted' where number=11 and season_episodes in (select id from seasons where tv_show_seasons=? and number=2)", (show['series_id'],))
                b = call(h, f'start_{word}_download', other or pick(title, release, 'member2'), 'member2')
                assert b.ok and b.data.get('download_id'), b
                made.append(b.data['download_id'])
            with h.proxy.fault('^POST .*/grab$', then=again):
                a = call(h, tool, args, key)
            left = [q['id'] for q in fresh_queue(h) if q['title'] == title]
            assert left == made[1:] and made[0] != made[1], (left, made)
            check(f'{kind}, {"replaced" if replacing else "started"}: the new download was removed and started again by somebody else before the answer came: no ID is given', a.ok and 'download_id' not in a.data and says(a, 'could not be determined with certainty|could not be found in the queue with certainty'), (a, made))
    clear()


@scenario
def store(h, _):
    mid = ensure_movie(h, 157336)
    title = 'Interstellar 2014 1080p BluRay x264-STORE'
    rel = h.fakes.release(title, 3 * 10**9)
    pick = offer(h, 'search_movie_releases', {'movie_id': mid}, rel)[title]['id']
    with h.store_db() as db:
        table, expiry, columns = choice_table(db)
        idcol = next((c[1] for c in columns if any(
            pick == str(v[0]) for v in db.execute(f'select "{c[1]}" from "{table}"'))), None)
        assert idcol, 'the choice id is in no column of the choices table'
        value = db.execute(f'select "{expiry}" from "{table}" where "{idcol}"=?', (pick,)).fetchone()[0]
        left = as_seconds(value) - time.time()
        check('a choice expires ten minutes ahead', 570 <= left <= 605, (value, left))
        past = '2001-01-01T00:00:00Z' if isinstance(value, str) else type(value)(value * .9)
        db.execute(f'update "{table}" set "{expiry}"=? where "{idcol}"=?', (past, pick))
    adds = h.fakes.adds
    a = call(h, 'start_movie_download', {'choice_id': pick, 'confirm': True})
    check('an expired choice is refused', a.failed and h.fakes.adds == adds, a)
    fresh = offer(h, 'search_movie_releases', {'movie_id': mid}, rel)[title]['id']
    with h.store_db() as db:
        left = db.execute(f'select count(*) from "{table}" where "{idcol}"=?', (pick,)).fetchone()[0]
        check('expired rows are deleted', left == 0, left)
        row = db.execute(f'select * from "{table}" where "{idcol}"=?', (fresh,)).fetchone()
        owner = columns[row.index(hashlib.sha256(h.keys['member'].encode()).hexdigest())][1]
        have = db.execute(f'select count(*) from "{table}"').fetchone()[0]
        # Rows of many other keys, with room for two more.
        clone_rows(db, f'"{table}"', f"\"{idcol}\"='{fresh}'", 510 - have,
                   lambda i: {idcol: f'filler{i:026}', owner: f'{i:064}'})
    h.fakes.releases = [h.fakes.release(f'{title}{i}', 10**9) for i in range(5)]
    for name in ('almost full', 'full'):
        a = call(h, 'search_movie_releases', {'movie_id': mid})
        check(f'with the table {name} a search gives all its choices or a clear refusal, not a shorter list',
              a.ok and len(a.data['releases']) == 5 or a.failed and says(a, 'many|full|pending'), a)
        with h.store_db() as db:
            total = db.execute(f'select count(*) from "{table}"').fetchone()[0]
        check(f'the choices table never exceeds 512 rows ({name})', 512 >= total > 500, (total, a))
    with h.store_db() as db:
        db.execute(f'delete from "{table}" where "{idcol}" like \'filler%\'')


@scenario
def one_busy_key(h, _):
    """36 searches with 15 releases each are more choices than the table holds."""
    mid, t = ensure_movie(h, 157336), 'Interstellar 2014 1080p BluRay x264-BUSY'
    other = offer(h, 'search_movie_releases', {'movie_id': mid}, h.fakes.release(t, 10**9), key='member2')[t]['id']
    h.fakes.releases = [h.fakes.release(f'{t}{i}', 10**9) for i in range(15)]
    found = [call(h, 'search_movie_releases', {'movie_id': mid}) for _ in range(36)]
    check('one key can go on searching and always gets the whole list',
          all(a.ok and len(a.data['releases']) == 15 for a in found), found[-1])
    a = call(h, 'search_movie_releases', {'movie_id': mid}, 'admin')
    check("one key's searches do not keep another key from searching", a.ok and len(a.data['releases']) == 15, a)
    a = call(h, 'start_movie_download', {'choice_id': other, 'confirm': True}, 'member2')
    check("nor take another key's choice away", a.ok and a.data.get('movie_id') == mid, a)
    recent = next((x.data['releases'] for x in reversed(found) if x.ok), [{}])
    a = call(h, 'start_movie_download', {'choice_id': recent[0].get('id'), 'confirm': True})
    check('the choices of its latest search work', a.ok and a.data.get('movie_id') == mid, a)


@scenario
def size_limit(_, hosts):
    """max_release_gb: a server that allows 25 GB, then the same one with the setting taken away, then 1000 GB."""
    h, limit = hosts['limit'], 25 * 10**9
    rel, t, mid, sid = h.fakes.release, 'Interstellar 2014 1080p BluRay x264-', ensure_movie(h, 157336), ensure_series(h, 81189)
    rows = [rel(t + n, size) for n, size in (('SMALL', 9 * 10**9), ('BELOW', limit - 1), ('AT', limit), ('ABOVE', limit + 1), ('ZERO', 0))]
    where, show = {'series_id': sid, 'season': 1}, 'Breaking Bad S01 1080p BluRay x264-'
    full = pack('Breaking Bad', 1, 25 * 10**8, 10)  # 25 GB exactly, although 2 GB are advertised

    def start(option, tool='start_movie_download', **more):
        return call(h, tool, {'choice_id': option['id'], 'confirm': True, **more}, 'admin')
    names = lambda a, gb: a.failed and says(a, rf'limit of {gb} GB') and says(a, 'max_release_gb.*configuration file') and says(a, 'nothing was started')  # noqa: E731
    got = offer(h, 'search_movie_releases', {'movie_id': mid}, *rows, key='admin')
    check('25 GB: up to exactly the limit is offered, one byte more is not', set(got) == {t + 'SMALL', t + 'BELOW', t + 'AT'}, set(got))
    a = call(h, 'search_movie_releases', {'movie_id': mid}, 'admin')
    check('and the answer names this limit, not the usual one', a.data['left_out_by_size']['limit_gb'] == 25 and a.data['left_out_by_size']['larger'] == 1
          and says(a, 'limit of 25 GB') and '10 GB' not in a.text, a)
    adds, mark = h.fakes.adds, len(h.proxy.log)
    a = start(got[t + 'AT'], max_release_gb=1000)
    check('a caller cannot set it', a.failed and says(a, 'unknown argument'), a)
    a = start(got[t + 'AT'])
    check('a film of exactly the limit starts', a.ok and h.fakes.adds == adds + 1, a)
    running = a.data.get('download_id')
    shows = offer(h, 'search_series_releases', where, rel(show + 'AT', 2 * 10**9, full), rel(show + 'OVER', 2 * 10**9, full + [('info.nfo', 1)]),
                  rel(show + 'LATER', 2 * 10**9, full), rel(show + 'ABOVE', limit + 1), key='admin')
    check('25 GB for TV: the advertised size decides about the offer', set(shows) == {show + 'AT', show + 'OVER', show + 'LATER'}, set(shows))
    a = start(shows[show + 'OVER'], 'start_series_download')
    check('and the files about the start: one byte over is refused', names(a, 25) and h.fakes.adds == adds + 1, a)
    fresh_queue(h)
    a = alternatives(h, running, rel(t + 'NEW', limit), rel(t + 'HUGE', limit + 1), rel(t + 'NOSIZE', 0))
    why = {e['title'].split('-')[-1]: e['reason'] for e in a.data.get('excluded', [])}
    check('alternatives go by it and say so', a.ok and [r['title'] for r in a.data['releases']] == [t + 'NEW'] and '25 GB' in why.get('HUGE', '') and 'unknown size' in why.get('NOSIZE', '')
          and a.data['left_out_by_size']['larger'] == 1 and says(a, 'max_release_gb'), a)
    swap = {'id': running, 'choice_id': a.data['releases'][0]['id'], 'confirm': True}
    many, config = offer(h, 'search_movie_releases', {'movie_id': mid}, *rows, key='admin'), h.dir / 'c.yaml'

    def limited(old, new):
        text = config.read_text()
        assert text.count(old) == 1, old
        config.write_text(text.replace(old, new))
        h.restart()
    # The choices outlive a restart, the limit under which they were offered does not.
    limited(', "max_release_gb": 25', '')
    adds, mark = h.fakes.adds, len(h.proxy.log)
    a = start(many[t + 'BELOW'])
    check('without the setting it is 10 GB again, also for a choice from before', names(a, 10), a)
    a = start(shows[show + 'LATER'], 'start_series_download')
    check('for the files of a TV release too', names(a, 10), a)
    a = call(h, 'replace_download', swap, 'admin')
    check('and for a replacement, which leaves the old download alone', names(a, 10) and running in ids(h), a)
    check('none of those reached the grab', h.fakes.adds == adds and not h.proxy.since(mark, '/grab|^DELETE'), h.proxy.since(mark))
    a = start(many[t + 'SMALL'])
    check('a choice within the new limit still works', a.ok and h.fakes.adds == adds + 1, a)
    limited('"writes": true', '"writes": true, "max_release_gb": 1000')
    got = offer(h, 'search_movie_releases', {'movie_id': mid}, rel(t + 'MOST', 1000 * 10**9), rel(t + 'MORE', 1000 * 10**9 + 1), rel(t + 'ZERO', 0), key='admin')
    check('1000 GB is the largest, and an unknown size is not offered even there', set(got) == {t + 'MOST'}, set(got))
    for name in ('limit zero', 'limit text', 'limit fraction', 'limit above'):
        x = hosts[name]
        check(f'{name}: the extension does not start and the log says why', not x.ready and re.search('max_release_gb.{0,3} must be a whole number from 1 to 1000', x.log()), x.log()[-600:])


@scenario
def downloads(h, _):
    mid = ensure_movie(h, 157336)
    title = 'Interstellar 2014 1080p BluRay x264-QUEUE'
    pick = offer(h, 'search_movie_releases', {'movie_id': mid}, h.fakes.release(title, 3 * 10**9))[title]['id']
    assert call(h, 'start_movie_download', {'choice_id': pick, 'confirm': True}).ok
    real = titled(h, title)[0]
    a = call(h, 'download_queue')
    row = next((x for x in a.data.get('items', []) if x['id'] == real['id']), {})
    check('download_queue lists the download', a.ok and row.get('title') == title and row.get('status') and 'progress' in row and row.get('size_bytes') == 3 * 10**9
          and a.data.get('refreshed_at') and len(a.data['items']) == len(queue(h)), a)
    ident = {'id': real['id']}
    torrent = h.fakes.torrents[real['torrent_hash']]
    a = call(h, 'control_download', {**ident, 'action': 'pause'})
    check('a member cannot pause: it is the role', a.failed and says(a, 'admin|role') and torrent['status'] == 4, a)
    a = call(h, 'control_download', {**ident, 'action': 'pause'}, 'admin')
    check('an admin pauses', a.ok and a.data == {**ident, 'action': 'pause'} and torrent['status'] == 0, a)
    a = call(h, 'control_download', {**ident, 'action': 'resume'}, 'admin')
    check('an admin resumes', a.ok and a.data == {**ident, 'action': 'resume'} and torrent['status'] == 4, a)
    for action, runs in (('pause', 4), ('resume', 0)):
        torrent['status'] = runs
        for name, reply in SENSELESS.items():
            with h.proxy.fault(f'/{action}$', code=200, **reply):
                a = call(h, 'control_download', {**ident, 'action': action}, 'admin')
            check(f'{action} with a success that is {name}: not known', a.failed and says(a, f'not known whether.*{action}d.*download_queue') and torrent['status'] == runs, a)
    for name, reply in FOREIGN.items():
        torrent['status'] = 4
        with h.proxy.fault('/pause$', forward=True, **reply):
            a = call(h, 'control_download', {**ident, 'action': 'pause'}, 'admin')
        check(f'paused, but answered with {name}: not known', a.failed and says(a, 'not known whether.*paused.*download_queue') and torrent['status'] == 0, a)
    torrent['status'] = 4
    a = call(h, 'control_download', {'id': 999999, 'action': 'pause'}, 'admin')
    check('pausing an unknown download is an error', a.failed, a)
    # The host's queue has no time of last change, so the snapshot's time under its own name is fine too.
    a = call(h, 'download_status', {'download_id': real['id']})
    check('download_status of an active download', a.ok and a.data.get('download_id') == real['id']
          and a.data.get('title') == title and a.data.get('status') == 'downloading'
          and (a.data.get('updated_at') or a.data.get('refreshed_at'))
          and a.data.get('jellyfin') != 'ready', a)
    # Finished records: more than one page of the host's history (at most 200).
    with h.core_db() as db:
        def finished(i):
            when = f'2026-12-{1 + i // 24:02} {i % 24:02}:00:00+00:00'
            return {'title': f'done {i}', 'status': 'completed', 'torrent_hash': f'{i:040x}', 'create_time': when,
                    'update_time': when, 'imported_at': when}
        clone_rows(db, 'download_records', f"id={real['id']}", 260, finished)
        old, new = (db.execute('select id from download_records where title=?', (t,)).fetchone()[0]
                    for t in ('done 0', 'done 259'))
    total = h.rest('GET', '/activity/history?limit=200')[1]
    assert len(total['items']) == 200 and total.get('next_cursor'), 'the scenario needs a second history page'
    for name, id, n in (('newest', new, 259), ('oldest, on a later page', old, 0)):
        a = call(h, 'download_status', {'download_id': id})
        check(f'download_status of an imported download ({name})',
              a.ok and a.data.get('title') == f'done {n}' and a.data.get('status') == 'completed'
              and a.data.get('imported_at') and a.data.get('updated_at'), a)
        check(f'jellyfin is unknown for an imported movie ({name})', a.data.get('jellyfin') == 'unknown', a)
    a = call(h, 'download_status', {'download_id': 999999})
    check('an unknown download is not found', a.failed and says(a, 'not found|no download|unknown'), a)
    for name, match in (('queue', '/activity/queue'), ('history', '/activity/history'), ('second page', 'cursor=')):
        mark = len(h.proxy.log)
        with h.proxy.fault(match):
            a = call(h, 'download_status', {'download_id': 999999})
        if any(e.get('fault') for e in h.proxy.since(mark)):
            check(f'{name} unreadable: "could not read", not "not found"',
                  a.failed and not says(a, 'not found|no download|unknown download|does not exist'), a)
        else:
            check(f'{name} is read before saying "not found"', False, [e['path'] for e in h.proxy.since(mark)])


@scenario
def series_titles(h, _):
    a = call(h, 'search_series_titles', {'query': 'the wire'})
    row = (a.data.get('series') or [{}])[0]
    check('search_series_titles: a new show has tvdb_id and no series_id',
          a.ok and (row.get('title'), row.get('year'), row.get('tvdb_id')) == ('The Wire', 2002, 79126)
          and not row.get('series_id'), a)
    sid = ensure_series(h, 81189)
    a = call(h, 'search_series_titles', {'query': 'breaking'})
    row = (a.data.get('series') or [{}])[0]
    check('search_series_titles: a library show has its series_id', a.ok and row.get('series_id') == sid, a)
    a = call(h, 'search_series_titles', {'query': 'breaking', 'year': 1950})
    check('search_series_titles: the year narrows', a.ok and a.data.get('series') == [], a)
    a = call(h, 'search_series_titles', {'query': 'provider down'})
    check('search_series_titles: a failing provider is an error', a.failed, a)
    with h.core_db() as db:
        clone_rows(db, 'tv_shows', 'tvdb_id=81189', 230, lambda i: {
            'tvdb_id': 9_000_000 + i, 'title': f'Breaking Bad {"A" if i % 2 else "z"} {i}',
            'create_time': ('2001' if i % 2 else '2098') + '-01-01 00:00:00+00:00'})
    try:
        a = call(h, 'search_series_titles', {'query': 'breaking bad'})
        row = (a.data.get('series') or [{}])[0]
        check('the series_id is found in a library of several pages, or the answer says it is partial',
              a.ok and row.get('series_id') == sid or says(a, 'partial|incomplete'), a)
    finally:
        with h.core_db() as db:
            db.execute('delete from tv_shows where tvdb_id >= 9000000')

    a = call(h, 'get_series_details', {'tvdb_id': 81189})
    counts = {e['season']: e.get('count') for e in a.data.get('entries', [])}
    check('get_series_details: seasons with their real episode counts', a.ok and counts == {0: 2, 1: 12, 2: 45, 3: 7}, a)
    pages = [call(h, 'get_series_details', {'tvdb_id': 81189, 'season': 2, 'offset': o}) for o in (0, 40, 80)]
    numbers = [[e['episode'] for e in p.data.get('entries', [])] for p in pages]
    check('get_series_details: 40 episodes a page', all(p.ok for p in pages)
          and numbers == [list(range(1, 41)), list(range(41, 46)), []], numbers)
    check('get_series_details: episodes have titles', pages[1].data['entries'][0].get('title') == 'Chapter 2-41', pages[1])
    a = call(h, 'get_series_details', {'tvdb_id': 81189, 'season': 0})
    check('get_series_details: season 0 is a season', a.ok and len(a.data.get('entries', [])) == 2, a)
    mark = len(h.proxy.log)
    a = call(h, 'get_series_details', {'tvdb_id': 78874})
    check('details of a show outside the library: real seasons or a plain explanation, never an empty list',
          (a.ok and a.data.get('entries') or len(a.text) > 20) and a.data.get('entries') != [], a)
    check('and asking adds nothing to the library',
          not h.proxy.since(mark, '^(POST|PATCH|PUT|DELETE)') and not series(h, 78874))
    a = call(h, 'get_series_details', {'tvdb_id': 5})
    check('details of an unknown show: an error', a.failed, a)


@scenario
def add_series(h, _):
    mark = len(h.proxy.log)
    for args in ({'tvdb_id': 79126}, {'tvdb_id': 79126, 'confirm': False}):
        a = call(h, 'add_series_to_library', args)
        check(f'add_series without confirm:true is refused: {args}', a.failed and not series(h, 79126), a)
    check('and nothing was posted', not h.proxy.since(mark, '^(POST|PATCH) /api/v1/series'))
    a = call(h, 'add_series_to_library', {'tvdb_id': 79126, 'confirm': True})
    real = series(h, 79126) or {'seasons': []}
    watched = [e for s in real['seasons'] for e in [s, *s.get('episodes', [])] if e['monitored']]
    check('a member adds a series; the show, its seasons and episodes are unmonitored',
          a.ok and a.data.get('monitored') is False and real.get('monitored') is False and not watched
          and a.data.get('series_id') == real.get('id')
          and (a.data.get('title'), a.data.get('year'), a.data.get('tvdb_id')) == ('The Wire', 2002, 79126), (a, watched))
    h.rest('PATCH', f"/series/{real['id']}", {'monitored': True})
    a = call(h, 'add_series_to_library', {'tvdb_id': 79126, 'confirm': True})
    check('an existing series keeps its settings', a.ok and a.data.get('monitored') is True
          and a.data.get('series_id') == real['id'] and series(h, 79126)['monitored'] is True, a)
    for name, reply in (('a role that does not exist', NO_ROLE), ('words that are not known', UNKNOWN_WORDS), ('a refusal of the role in the right words', dict(code=403, body='{"message":"member role required"}'))):
        assert h.rest('DELETE', f"/series/{series(h, 79126)['id']}")[0] in (200, 204)
        with h.proxy.fault('^POST /api/v1/series$', forward=True, **reply):
            a = call(h, 'add_series_to_library', {'tvdb_id': 79126, 'confirm': True})
        check(f'added, but answered with {name}: says that it is there and monitored, and not who added it', series(h, 79126)['monitored'] and a.failed
              and says(a, 'in the library.*IS monitored.*not certain') and not says(a, 'nothing was changed|already'), a)
    unconfirmed(h, 'add_series_to_library', 'tvdb_id', 'series', [269613, 78874, 79126, 269613, 78874], series)


@scenario
def series_download(h, _):
    sid = ensure_series(h, 81189)
    rel, t = h.fakes.release, 'Breaking Bad S01 1080p BluRay x264-'
    where = {'series_id': sid, 'season': 1}
    exact = pack('Breaking Bad', 1, 10**9, 9) + [('Breaking.Bad.S01E10.1080p.mkv', 10**9)]
    rows = [rel(t + 'GOOD', 2 * 10**9, exact), rel(t + 'BIG', 2 * 10**9, pack('Breaking Bad', 1, 10**9)),
            rel(t + 'EXTRA', 2 * 10**9, pack('Breaking Bad', 1, 10**8) + [('extras.iso', 9 * 10**9)]),
            rel(t + 'ONEOVER', 2 * 10**9, exact + [('info.nfo', 1)]),
            rel(t + 'MAGNET', 2 * 10**9, magnet=True), rel(t + 'OVER', LIMIT + 1), rel(t + 'ZERO', 0),
            rel('Breaking Bad S01 480p BluRay x264-LOW', 10**9), rel(t + 'BLIND', 10**9), rel(t + 'EMPTY', 10**9),
            rel(t + 'MOVED', 10**9)]
    got = offer(h, 'search_series_releases', where, *rows)
    check('search_series_releases offers only eligible packs', set(got) == {t + n for n in (
        'GOOD', 'BIG', 'EXTRA', 'ONEOVER', 'MAGNET', 'BLIND', 'EMPTY', 'MOVED')}, set(got))
    a = call(h, 'search_series_releases', where)
    check('and names the show', a.data.get('series_id') == sid and a.data.get('series_title') == 'Breaking Bad' and a.data.get('year') == 2008, a)

    def start(name, key='member', tool='start_series_download', confirm=True):
        return call(h, tool, {'choice_id': got[t + name]['id'], 'confirm': confirm}, key)
    adds, mark = h.fakes.adds, len(h.proxy.log)
    for name, why in (('BIG', '12 GB in the files, 2 GB advertised'), ('EXTRA', 'over the limit with a non-video file'),
                      ('ONEOVER', 'one byte over'), ('MAGNET', 'a magnet has no file list')):
        a = start(name)
        check(f'a TV release is refused before the grab: {why}', a.failed and a.text, a)
    for name, reply in (('BLIND', dict(code=500)), ('EMPTY', dict(code=200, body='{"files":[],"episodes":[]}'))):
        with h.proxy.fault('/release-files', **reply):
            a = start(name)
        check(f'a TV release is refused when its file list is {name.lower()}', a.failed, a)
    with h.core_db() as db:
        episode = db.execute('select e.id, e.air_date from episodes e join seasons s on s.id=e.season_episodes '
                             'where s.tv_show_seasons=? and s.number=1 limit 1', (sid,)).fetchone()
        db.execute("update episodes set air_date='2099-01-01 00:00:00+00:00' where id=?", (episode[0],))
    a = start('MOVED')
    with h.core_db() as db:
        db.execute('update episodes set air_date=? where id=?', (episode[1], episode[0]))
    check('a TV choice whose target episodes changed is refused', a.failed, a)
    for name, a in (('without confirm', start('GOOD', confirm=False)), ('by another key', start('GOOD', 'member2')),
                    ('through the movie tool', start('GOOD', tool='start_movie_download'))):
        check(f'a TV choice is refused {name}', a.failed, a)
    check('none of those reached the grab', h.fakes.adds == adds and not h.proxy.since(mark, '/grab'))
    a = start('GOOD')
    real = titled(h, t + 'GOOD')
    check('exactly 10,000,000,000 bytes of files is allowed: the pack starts',
          a.ok and h.fakes.adds == adds + 1 and len(real) == 1 and a.data.get('series_id') == sid
          and a.data.get('season') == 1 and a.data.get('dispatched_at'), a)
    check('download_id is the real queue record (TV)', real and a.data.get('download_id') == real[0]['id'], (a, real))
    mark = len(h.proxy.log)
    a = start('GOOD')
    check('a used TV choice is refused before the grab', a.failed and not h.proxy.since(mark, '/grab'), a)

    title = 'Breaking Bad S02E03 1080p BluRay x264-ONE'
    got = offer(h, 'search_series_releases', {'series_id': sid, 'season': 2, 'episode': 3}, rel(title, 2 * 10**9))
    a = call(h, 'start_series_download', {'choice_id': got[title]['id'], 'confirm': True})
    real = titled(h, title)
    check('one episode starts, for that episode only', a.ok and a.data.get('episode') == 3 and a.data.get('season') == 2
          and len(real) == 1 and (real[0]['episode']['scope'], real[0]['episode']['episode']) == ('episode', 3)
          and a.data.get('download_id') == real[0]['id'], (a, real))
    with h.core_db() as db:
        when = '2026-12-01 00:00:00+00:00'
        clone_rows(db, 'download_records', f"id={real[0]['id']}", 1, lambda i: {
            'title': 'done TV', 'status': 'completed', 'torrent_hash': 'f' * 40, 'create_time': when, 'update_time': when,
            'imported_at': when})
        done = db.execute("select id from download_records where title='done TV'").fetchone()[0]
    a = call(h, 'download_status', {'download_id': done})
    check('jellyfin is not_applicable for an imported TV download', a.ok and a.data.get('status') == 'completed'
          and a.data.get('imported_at') and a.data.get('jellyfin') == 'not_applicable', a)
    for name, args in (('an episode that has not aired', {'series_id': sid, 'season': 3, 'episode': 7}),
                       ('an episode that does not exist', {'series_id': sid, 'season': 2, 'episode': 99}),
                       ('a season that does not exist', {'series_id': sid, 'season': 9}),
                       ('a series that is not in the library', {'series_id': 424242, 'season': 1})):
        a = call(h, 'search_series_releases', args)
        check(f'no releases for {name}: an error', a.failed, a)


# --- writing: the two switches ------------------------------------------------------------------------------------

def tool_names(h, key):
    code, b = rpc(h, key, 'tools/list')
    return sorted(t['name'] for t in b['result']['tools'])


WRITE_CALLS = {
    'add_movie_to_library': {'tmdb_id': 949, 'confirm': True}, 'add_series_to_library': {'tvdb_id': 269613, 'confirm': True},
    'search_movie_releases': {'movie_id': 1}, 'search_series_releases': {'series_id': 1, 'season': 1},
    'start_movie_download': {'choice_id': 'x', 'confirm': True}, 'start_series_download': {'choice_id': 'x', 'confirm': True},
    'control_download': {'id': 1, 'action': 'pause'}, 'cancel_download': {'id': 1, 'confirm': True},
    'download_alternatives': {'id': 1}, 'replace_download': {'id': 1, 'choice_id': 'x', 'confirm': True}}


def all_refused(h, key, why):
    """Every write tool is refused with this reason, and Streamline is asked for the key's account only."""
    mark = len(h.proxy.log)
    got = {t: call(h, t, args, key) for t, args in WRITE_CALLS.items()}
    sent = [e['path'] for e in h.proxy.since(mark) if e['path'] != '/api/v1/auth/me']
    return (sorted([*got, *READ_TOOLS]) == sorted([*TOOLS, *OWN_TOOLS]) and not sent
            and all(a.failed and a.text.startswith('WRITES_OFF: ') and says(a, why) for a in got.values())), (sent, got)


@scenario
def writes_default(_, hosts):
    """A server whose configuration says nothing about writing."""
    h = hosts['defaults']
    for key in ('admin', 'member', 'request_only', 'admin_read'):
        check(f'by default {key} sees the reading tools only', tool_names(h, key) == READ_TOOLS, tool_names(h, key))
    ok, got = all_refused(h, 'admin', 'writes: true.*administrator can turn on.*Settings, Users')
    check('by default each write tool is refused, naming both switches, with no request to the host', ok, got)
    code, text = h.allow('admin', True)
    check("a user's switch can be set while the server's is off", code == 204, (code, text))
    ok, got = all_refused(h, 'admin', 'writes: true')
    check("and is not enough: the server's switch is needed too", ok and tool_names(h, 'admin') == READ_TOOLS, got)
    check('and the text names only what is missing', not says(got[1]['cancel_download'], 'administrator can turn on'), got)
    code, b = rpc(h, 'admin', 'initialize', {'protocolVersion': '2025-06-18', 'capabilities': {}, 'clientInfo': {
        'name': 's', 'version': '1'}})
    check('initialize says that the server is read-only', 'read-only' in b['result'].get('instructions', ''), b)
    a = call(h, 'search_movie_titles', {'query': 'dune'}, 'admin')
    check('reading works with writing off', a.ok and a.data['movies'], a)
    for name, why in (('writes text', '"?writes.{0,3} must be true or false'), ('unknown setting', 'unknown extension setting')):
        x = hosts[name]
        check(f'{name}: the extension does not start and the log says why', not x.ready and re.search(why, x.log()), x.log()[-600:])


@scenario
def writes_per_user(h, _):
    mid = ensure_movie(h, 157336)
    everything = sorted([*TOOLS, *OWN_TOOLS])
    code, b, _x = request(h.sessions['admin'], 'GET', f"{h.url}/api/v1/users/{h.uid('member')}/extensions",
                              None, {'Origin': h.url})
    card = (json.loads(b) or [{}])[0]
    check('the web UI is given one switch for the user, with its value',
          code == 200 and (card.get('extension'), card.get('card')) == ('mcp', 'mcp')
          and [f['kind'] for f in card['fields']] == ['switch'] and card['values'] == {'allow_changes': True}, b)
    title = 'Interstellar 2014 1080p BluRay x264-SWITCH'
    pick = offer(h, 'search_movie_releases', {'movie_id': mid}, h.fakes.release(title, 3 * 10**9))[title]['id']
    code, text = h.allow('member', False, key='admin')
    check("an API key cannot flip the switch, not even an administrator's", code == 403 and tool_names(h, 'member') == everything, text)
    assert h.allow('member', False)[0] == 204
    try:
        check('switched off for one user, both keys of that user lose the tools at once',
              tool_names(h, 'member') == tool_names(h, 'member2') == READ_TOOLS, tool_names(h, 'member'))
        check('and another user keeps them', tool_names(h, 'admin') == everything, tool_names(h, 'admin'))
        ok, got = all_refused(h, 'member', 'administrator can turn on')
        check('each write tool is refused for that user, with no request to the host', ok, got)
        adds = h.fakes.adds
        a = call(h, 'start_movie_download', {'choice_id': pick, 'confirm': True})
        check('a choice made before does not start', a.failed and says(a, 'WRITES_OFF') and h.fakes.adds == adds, a)
        a = call(h, 'download_queue')
        check('that user can still read', a.ok, a)
    finally:
        assert h.allow('member', True)[0] == 204
    a = call(h, 'start_movie_download', {'choice_id': pick, 'confirm': True})
    check('switched on again without a restart: the choice was not spent and starts', a.ok and h.fakes.adds == adds + 1, a)
    code, text = request(h.sessions['admin'], 'PUT', f"{h.url}/api/v1/users/{h.uid('member')}/extensions/mcp/cards/mcp",
                         {'values': {'allow_changes': 'yes'}}, {'Origin': h.url})[:2]
    check('a value that is no boolean is refused and changes nothing', code == 422 and tool_names(h, 'member') == everything, text)
    r = request(h.sessions['admin'], 'POST', h.url + '/api/v1/users',
                {'email': 'newcomer@example.test', 'password': h.password, 'role': 'admin'}, {'Origin': h.url})
    assert r[0] == 201, r[:2]
    r = request(h.login('newcomer@example.test'), 'POST', h.url + '/api/v1/auth/me/api-keys',
                {'name': 'n', 'scope': 'full'}, {'Origin': h.url})
    h.keys['newcomer'] = json.loads(r[1])['raw_token']
    check('a new user starts with writing off, administrator or not', tool_names(h, 'newcomer') == READ_TOOLS)
    with h.store_db() as db:
        db.execute('alter table writers rename column user_id to other')
    try:
        ok, got = all_refused(h, 'admin', 'could not be read')
        check('a switch that cannot be read is off, and the text says so', ok and tool_names(h, 'admin') == READ_TOOLS, got)
    finally:
        with h.store_db() as db:
            db.execute('alter table writers rename column other to user_id')
    # What a client sends to the addresses Streamline itself uses.
    for path in ('hooks/settings', 'cards/mcp'):
        code, text, _x = request(h.http, 'PUT', f'{h.url}/extensions/mcp/{path}', {'values': {'allow_changes': True}},
                                 {'X-API-Key': h.keys['newcomer']})
        check(f'a client cannot reach /{path}', code == 404 and tool_names(h, 'newcomer') == READ_TOOLS, (code, text))


# --- queue actions ------------------------------------------------------------------------------------------------

def begin(h, name, mid=None, size=3 * 10**9, **more):
    """Starts a download through the extension; gives its queue entry."""
    title = f'Interstellar 2014 1080p BluRay x264-{name}'
    pick = offer(h, 'search_movie_releases', {'movie_id': mid or ensure_movie(h, 157336)}, h.fakes.release(title, size, **more))[title]['id']
    a = call(h, 'start_movie_download', {'choice_id': pick, 'confirm': True})
    assert a.ok and a.data.get('download_id'), a
    return next(q for q in fresh_queue(h) if q['id'] == a.data['download_id'])


def fresh_queue(h):
    time.sleep(2.1)  # the host serves one snapshot for two seconds
    return queue(h)


def ids(h):
    return {q['id'] for q in fresh_queue(h)}


def set_status(h, id, status):
    with h.core_db() as db:
        db.execute('update download_records set status=? where id=?', (status, id))


def empty(h):
    """Takes everything out of the queue. Streamline's own import can have put a finished one on hold by now, and gives that up only after a decision."""
    for q in fresh_queue(h):
        code, answer = h.rest('DELETE', f"/activity/queue/{q['id']}")
        if code == 409:
            set_status(h, q['id'], 'downloading')
            code, answer = h.rest('DELETE', f"/activity/queue/{q['id']}")
        assert code == 204, (code, answer, q)


def alone(h):
    """Takes away what other scenarios have left: another download of the title, also one in the history, can forbid a removal."""
    empty(h)
    while past := h.rest('GET', '/activity/history?limit=200')[1]['items']:
        for x in past:
            assert h.rest('DELETE', f"/activity/history/{x['id']}")[0] == 204


@scenario
def cancel(h, _):
    alone(h)
    d = begin(h, 'CANCEL')
    args, hash = {'id': d['id'], 'confirm': True}, d['torrent_hash']
    mark = len(h.proxy.log)
    for name, change in (('without confirm', {'id': d['id']}), ('with confirm:false', {**args, 'confirm': False})):
        a = call(h, 'cancel_download', change, 'admin')
        check(f'cancel is refused {name}', a.failed, a)
    for key, why in (('member', 'admin|role'), ('request_only', 'role|request-only'), ('admin_read', 'read-only')):
        a = call(h, 'cancel_download', args, key)
        check(f'cancel is refused for {key}, and says why', a.failed and says(a, why), a)
    for status in ('importing', 'held', 'completed', 'failed'):
        set_status(h, d['id'], status)
        a = call(h, 'cancel_download', args, 'admin')
        check(f'a download that is {status} is NOT_CANCELLABLE', a.failed and a.text.startswith('NOT_CANCELLABLE'), a)
    set_status(h, d['id'], 'downloading')
    h.fakes.torrents[hash]['percentDone'] = 1
    a = call(h, 'cancel_download', args, 'admin')
    check('a complete download not yet imported is NOT_CANCELLABLE', a.failed and a.text.startswith('NOT_CANCELLABLE'), a)
    h.fakes.torrents[hash]['percentDone'] = .1
    fresh_queue(h)  # the host repeats this progress as long as it cannot read the torrent
    h.fakes.client_down = True
    a = call(h, 'cancel_download', args, 'admin')
    h.fakes.client_down = False
    check('with the download client down nothing is cancelled, and it says that the state is not known',
          a.failed and says(a, 'not known'), a)
    h.fakes.torrents[hash]['percentDone'], h.fakes.blind = 1, True
    seen = next(q for q in fresh_queue(h) if q['id'] == d['id'])
    a = call(h, 'cancel_download', args, 'admin')
    h.fakes.torrents[hash]['percentDone'], h.fakes.blind = .1, False
    check('complete, but the host cannot read it and shows an old progress: not cancelled, and running again',
          seen['progress'] == .1 and a.failed and says(a, 'could not show that it read the torrent') and h.fakes.torrents[hash]['status'] == 4, (seen, a))
    for name, match, text in (('queue', '/activity/queue$', 'nothing was changed'), ('stopping', '/pause$', 'not cancelled')):
        for fault in (dict(code=500), dict(code=None), dict(code=None, forward=True)):
            with h.proxy.fault(match, **fault):
                a = call(h, 'cancel_download', args, 'admin')
            check(f'cancel with the {name} failing ({fault}): not cancelled, and it runs on',
                  a.failed and says(a, text) and h.fakes.torrents[hash]['status'] == 4, a)
    check('none of those asked the host to cancel', not h.proxy.since(mark, '^DELETE') and hash in h.fakes.torrents)
    a = call(h, 'cancel_download', args, 'admin')
    check('an administrator cancels a running download',
          a.ok and (a.data['id'], a.data['status']) == (d['id'], 'cancelled') and d['id'] not in ids(h), a)
    check('and it does not promise that the client removed the torrent', a.data['client_removal'] == 'not_confirmed' and 'does not say whether that happened' in a.data['note'], a)
    check('its torrent is removed with the partial files', (hash, True) in h.fakes.removed, h.fakes.removed)
    sent = [e['path'] for e in h.proxy.since(mark, '^DELETE')]
    check('without blocklisting the release', sent == [f"/api/v1/activity/queue/{d['id']}"]
          and d['title'] not in blocked(h), sent)
    mark = len(h.proxy.log)
    a = call(h, 'cancel_download', args, 'admin')
    check('a repeat is harmless and says that it is gone', a.failed and says(a, 'cancelled already') and not h.proxy.since(mark, '^DELETE'), a)
    with h.proxy.fault('/activity/history'):
        a = call(h, 'cancel_download', args, 'admin')
    check('with the history unreadable it does not say that it is gone', a.failed and not says(a, 'cancelled already'), a)

    d, twin = begin(h, 'SIDE1'), begin(h, 'SIDE2')
    a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
    check('cancelled beside another download of the title: says that common files could not be ruled out',
          a.ok and a.data['status'] == 'cancelled' and a.data.get('shared_files') == 'unknown' and 'could not be checked' in a.data.get('note', ''), a)
    a = call(h, 'cancel_download', {'id': twin['id'], 'confirm': True}, 'admin')
    check('and without another one it says nothing of that', a.ok and 'shared_files' not in a.data and 'Another download' not in a.data['note'], a)

    d, twin = begin(h, 'NAME1'), begin(h, 'NAME2')
    names = json.dumps({'items': [{'hash': x['torrent_hash'], 'name': 'one name'} for x in (d, twin)]})
    with h.proxy.fault('/torrents$', code=200, body=names):
        a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
    check('cancelled beside one whose files are known to have the same name: says that they went too',
          a.ok and a.data.get('shared_files') == 'same' and 'loses its files as well and will probably fail' in a.data.get('note', '') and 'could not be checked' not in a.data['note'], a)
    call(h, 'cancel_download', {'id': twin['id'], 'confirm': True}, 'admin')

    d = begin(h, 'LOST')
    torrent = h.fakes.torrents.pop(d['torrent_hash'])
    a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
    check('a torrent gone from its client: not cancelled, and the web UI is named', a.failed and says(a, 'web UI') and d['id'] in ids(h), a)
    h.fakes.torrents[d['torrent_hash']] = torrent
    with h.proxy.fault('^DELETE ', code=404, body='{"message":"ent: download_record not found"}', forward=True):
        a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
    check('another call removed it first: cancelled', a.ok and a.data['status'] == 'cancelled' and d['id'] not in ids(h), a)

    d = begin(h, 'PAUSED')
    assert call(h, 'control_download', {'id': d['id'], 'action': 'pause'}, 'admin').ok
    a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
    check('a paused download can be cancelled', a.ok and d['id'] not in ids(h), a)

    page = dict(code=200, **SENSELESS['a page of a proxy'])
    d = begin(h, 'PAGE')
    with h.proxy.fault('/pause$', **page):
        a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
    check('a page in place of the stop: not removed, as the queue shows it running', a.failed and says(a, 'not cancelled.*could not show') and d['id'] in ids(h), a)
    with h.proxy.fault('/pause$', forward=True, **page):
        a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
    check('a page after the stop: the queue proves it, cancelled', a.ok and d['id'] not in ids(h), a)

    others = {name: FOREIGN[name] for name in ('a redirect', "a proxy's 404", "a proxy's JSON", "a page like Streamline's own")}  # each costs two or three waits for a new queue
    for name, fault in others.items():
        d = begin(h, 'OTHER' + name[-3:].upper())
        with h.proxy.fault('/pause$', **fault):
            a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
        check(f'{name} in place of the stop: not called gone, and it runs on', a.failed and says(a, 'not cancelled.*could not show')
              and h.fakes.torrents[d['torrent_hash']]['status'] == 4, a)
        with h.proxy.fault('/pause$', forward=True, **fault):
            a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
        check(f'{name} after the stop: the queue proves it, cancelled', a.ok and d['id'] not in ids(h), a)

    for name, fault in (('lost', dict(code=None)), ('500', dict(code=500)), ('a page', page), *others.items()):
        d = begin(h, 'GONE' + name)
        with h.proxy.fault('^DELETE ', forward=True, **fault):
            a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
        check(f'done, but the answer was {name}: queue and history prove it', a.ok and a.data['status'] == 'cancelled', a)
        d = begin(h, 'STAYS' + name)
        with h.proxy.fault('^DELETE ', **fault):
            a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
        check(f'not done, and the answer was {name}: says that it is still there, and it runs on', a.failed and says(a, 'still in the queue')
              and d['id'] in ids(h) and h.fakes.torrents[d['torrent_hash']]['status'] == 4, a)
    with h.proxy.fault('^DELETE ', code=None, forward=True), no_history_after(h, 'torrent-remove'):
        a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
    check('answer lost and history unreadable: the outcome is reported as unknown', a.failed and says(a, 'not known whether'), a)


@contextlib.contextmanager
def meanwhile(h, method, do, nth=1):
    """Runs do() in the download client right after its nth call of this method."""
    rpc, seen = h.fakes.rpc, []

    def between(name, args):
        out = rpc(name, args)
        if name == method:
            seen.append(name)
            if len(seen) == nth:
                do()
        return out
    h.fakes.rpc = between
    try:
        yield
    finally:
        h.fakes.rpc = rpc


@contextlib.contextmanager
def no_history_after(h, method, nth=1):
    """The download history can be read until the nth call of this method of the download client, and not after it."""
    rule = {'match': '/activity/history', 'code': 500, 'body': b'{}', 'ctype': 'application/json', 'forward': False, 'then': None}
    try:
        with meanwhile(h, method, lambda: h.proxy.rules.append(rule), nth):
            yield
    finally:
        if rule in h.proxy.rules:
            h.proxy.rules.remove(rule)


@scenario
def cancel_proof(h, _):
    """When Streamline cannot read a torrent, its queue repeats the last status and progress. That must not cost a finished download."""
    alone(h)
    def finish(t):
        t.update(status=6, percentDone=1, leftUntilDone=0)

    def attempt(name, first='running', prepare=lambda t: None, during=None):
        """Gives the answer, whether the torrent is still in its client, and what was sent. `during`: (method, what happens, which call)."""
        h.fakes.blind = h.fakes.client_down = False
        d = begin(h, name)
        hash, state = d['torrent_hash'], {'running': {}, 'paused': {'status': 0, 'rateDownload': 0, 'eta': -1}, 'error': {'status': 0, 'error': 3, 'rateDownload': 0, 'eta': -1}}[first]
        t = h.fakes.torrents[hash]
        t.update(state)
        seen = next(q for q in fresh_queue(h) if q['id'] == d['id'])
        assert seen['status'] == ('downloading' if first == 'running' else first), seen
        prepare(t)
        mark = len(h.proxy.log)
        with meanwhile(h, during[0], lambda: during[1](t), *during[2:]) if during else contextlib.nullcontext():
            a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
        there, sent = hash in h.fakes.torrents, [e['path'].split('/')[-1] if e['method'] == 'POST' else 'DELETE' for e in h.proxy.since(mark, '^DELETE|/(pause|resume)$')]
        listed = h.rest('DELETE', f"/activity/queue/{d['id']}")[0] == 204
        h.fakes.blind = h.fakes.client_down = False
        h.fakes.torrents.pop(hash, None)
        return a, there, sent, listed, t

    def blind(_=None):
        h.fakes.blind = True

    def down(_=None):
        h.fakes.client_down = True

    def refused(name, why, result, commands, status=None):
        a, there, sent, listed, t = result
        check(f'{name}: not cancelled, and nothing is removed', a.failed and says(a, why) and there and listed and sent == commands and (status is None or t['status'] == status), (a, sent, t['status']))

    a, there, sent, listed, _t = attempt('PROOFP', 'paused')
    check('a paused download runs for a moment, once, and is cancelled', a.ok and not there and not listed and sent == ['resume', 'pause', 'DELETE'], (a, sent))
    a, there, sent, listed, _t = attempt('PROOFE', 'error', during=('torrent-stop', lambda t: t.update(error=0)))
    check('an error that ends with the stop: cancelled', a.ok and not there and sent == ['pause', 'DELETE'], (a, sent))
    inerror = 'it is in an error, and Streamline could not show that it is unfinished.*not started again, so it may be paused now'
    noproof = 'not cancelled: Streamline could not show that it read the torrent'
    refused('paused at 10 percent when last read, finished since, unreadable', noproof, attempt('STALEP', 'paused', lambda t: (finish(t), blind())), ['resume', 'pause'], 0)
    refused('in error when last read, finished since, unreadable', inerror, attempt('STALEE', 'error', lambda t: (t.update(error=0), finish(t), blind())), ['pause'], 0)
    # Transmission's 2 is "checking its files", which Streamline shows as downloading.
    lost = attempt('RECHECK', 'error', lambda t: (t.update(percentDone=0), fresh_queue(h)), during=('torrent-start', lambda t: t.update(status=2, error=0, percentDone=.3)))
    refused('finished, but its files are out of sight, and a start would check them', inerror, lost, ['pause'], 0)
    refused('paused, and a start makes the client check the files', 'checking its files again', attempt('RECHECKP', 'paused', lambda t: (t.update(percentDone=.6), fresh_queue(h)), during=('torrent-start', lambda t: t.update(status=2, percentDone=.3))), ['resume', 'pause'], 0)
    refused('loses sight of its files when it is stopped', inerror, attempt('VANISH', during=('torrent-stop', lambda t: t.update(error=3, percentDone=0))), ['pause'], 0)
    refused('unreadable after the stop', noproof, attempt('BLIND1', during=('torrent-stop', blind)), ['pause', 'resume'], 4)
    refused('paused, unreadable after the start', noproof, attempt('BLIND2', 'paused', during=('torrent-start', blind)), ['resume', 'pause'], 0)
    refused('paused, unreadable after the second stop', noproof, attempt('BLIND3', 'paused', during=('torrent-stop', blind)), ['resume', 'pause'], 0)
    refused('finishes while it runs for the proof', '^NOT_CANCELLABLE', attempt('DONE1', 'paused', during=('torrent-start', finish)), ['resume'])
    refused('resumed by somebody else and finished after the stop', '^NOT_CANCELLABLE', attempt('DONE2', during=('torrent-stop', finish)), ['pause', 'resume'])
    refused('an error that stays', inerror, attempt('STAYS', 'error'), ['pause'], 0)
    waits = attempt('QUEUED', 'paused', during=('torrent-start', lambda t: t.update(status=0)))
    refused('paused, and a start changes nothing, as with one that waits in the queue of its client: says that it is paused now', 'queue of its own, this call has paused it', waits, ['resume', 'pause'], 0)
    a, there, sent, listed, _t = attempt('OUTSIDE', 'paused', lambda t: h.fakes.torrents.pop(t['hashString']))
    check('a torrent removed in the client: not cancelled, and the web UI is named', a.failed and says(a, 'web UI') and listed and 'DELETE' not in sent, (a, sent))

    # A stop that is answered late, while somebody else reads the queue: their reading falls into a short pause, then the torrent
    # finishes and cannot be read any more. The queue after the stop then says paused at 10 percent.
    over = threading.Event()

    def poll():
        while not over.is_set():
            h.rest('GET', '/activity/queue', key='member')
            time.sleep(.1)

    def slowly(t):
        time.sleep(2.6)
        finish(t)
        blind()
    reader = threading.Thread(target=poll, daemon=True)
    reader.start()
    try:
        refused('a stop that is answered late, with another reader of the queue', 'too slow to stop it', attempt('LATE', during=('torrent-stop', slowly)), ['pause', 'resume'])
        a, there, sent, *_ = attempt('POLLED')
        check('another reader alone does no harm', a.ok and not there, (a, sent))
    finally:
        over.set()
        reader.join()

    # Streamline answers 204 to the removal, whatever its client did.
    def offline(name):
        d = begin(h, name)
        rpc = h.fakes.rpc

        def leaves(method, args):
            out = rpc(method, args)
            # Right after it was read as stopped, and not by a reading of another torrent in the same queue.
            if method == 'torrent-get' and d['torrent_hash'] in args.get('ids', ()) and h.fakes.torrents[d['torrent_hash']]['status'] == 0:
                down()
            return out
        h.fakes.rpc = leaves
        try:
            a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
        finally:
            h.fakes.rpc, h.fakes.client_down = rpc, False
        assert d['torrent_hash'] in h.fakes.torrents and d['id'] not in ids(h), 'the scenario needs a torrent that stayed'
        return a
    a = offline('OFFLINE')
    check('the client goes away before the removal: out of the queue, and does not claim that the torrent is gone', 'cancel: remove torrent failed' in h.log()
          and a.ok and a.data['client_removal'] == 'not_confirmed' and 'does not say whether that happened' in a.data['note'], a)
    d = begin(h, 'HANGS')
    rpc, hung = h.fakes.rpc, threading.Event()

    def hangs(method, args):
        if method != 'torrent-get' and d['torrent_hash'] not in h.fakes.torrents:
            hung.wait(40)
        return rpc(method, args)
    h.fakes.rpc = hangs
    began, mark = time.time(), len(h.proxy.log)
    try:
        a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
    finally:
        h.fakes.rpc = rpc
        hung.set()
    check('the client removes it and then hangs: the answer still comes, as nothing more is asked of the client', a.ok and a.data['client_removal'] == 'not_confirmed' and d['torrent_hash'] not in h.fakes.torrents
          and time.time() - began < 15 and not h.proxy.since(mark, '/test$'), a)

    # Streamline removes the torrent first and its own entry last. If the second step fails, the entry proves nothing.
    @contextlib.contextmanager
    def undeletable():
        with h.core_db() as db:
            db.execute("create trigger stand_keep before delete on download_records begin select raise(abort, 'stand'); end")
        try:
            yield
        finally:
            with h.core_db() as db:
                db.execute('drop trigger stand_keep')
    d = begin(h, 'KEEPS')
    with undeletable():
        a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
        there = d['id'] in ids(h)
    assert there and d['torrent_hash'] not in h.fakes.torrents, 'the scenario needs an entry without its torrent'
    check('the entry could not be deleted after the torrent: says that the torrent may be gone', a.failed and says(a, 'still in the queue.*may be deleted already'), a)
    h.rest('DELETE', f"/activity/queue/{d['id']}")
    d = begin(h, 'KEEPSWAP')
    offered = alternatives(h, d['id'], h.fakes.release(d['title'] + 'NEW', 2 * 10**9))
    with undeletable():
        a = call(h, 'replace_download', {'id': d['id'], 'choice_id': offered.data['releases'][0]['id'], 'confirm': True}, 'admin')
    check('the same in a replacement: not told as kept', a.ok and a.data['status'] == 'started_old_unknown' and says(a, 'may be deleted already') and d['torrent_hash'] not in h.fakes.torrents, a)
    for q in fresh_queue(h):
        assert h.rest('DELETE', f"/activity/queue/{q['id']}")[0] == 204

    # Two torrents of one name write to one place, and Streamline does not tell the names of this client.
    for state in ('downloading', 'held', 'importing'):
        whole, d = begin(h, 'WHOLE' + state), begin(h, 'DOUBLE' + state)
        offered = alternatives(h, d['id'], h.fakes.release(d['title'] + 'NEW', 2 * 10**9))
        h.fakes.torrents[whole['torrent_hash']].update(status=6, percentDone=1)
        set_status(h, whole['id'], state)
        fresh_queue(h)
        mark, adds = len(h.proxy.log), h.fakes.adds
        a = call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')
        b = call(h, 'replace_download', {'id': d['id'], 'choice_id': offered.data['releases'][0]['id'], 'confirm': True}, 'admin')
        check(f'beside a finished download of the title ({state}): neither cancelled nor replaced', a.failed and says(a, '^NOT_CANCELLABLE: another download of this title has finished')
              and b.failed and says(b, '^NOT_REPLACEABLE: another download of this title has finished') and h.fakes.adds == adds and not h.proxy.since(mark, '^DELETE|/pause$')
              and h.fakes.torrents[d['torrent_hash']]['status'] == 4, (a, b))
        set_status(h, whole['id'], 'downloading')
        h.fakes.torrents[whole['torrent_hash']].update(status=4, percentDone=.1)
        for x in (whole, d):
            assert h.rest('DELETE', f"/activity/queue/{x['id']}")[0] == 204

    # The title is deleted from the library while its download is being cancelled.
    for first, method, order in (('running', 'torrent-stop', 'pause'), ('paused', 'torrent-start', 'resume')):
        mid = ensure_movie(h, 157336)
        a, there, sent, listed, _t = attempt('ORPHAN' + first[:1].upper(), first, during=(method, lambda t: h.rest('DELETE', f'/movies/{mid}')))
        check(f'its title is deleted meanwhile ({first}): says that the torrent may still be in the client, not that nothing was changed', a.failed and there and sent == [order]
              and says(a, 'title was deleted from the library.*may still be in the download client') and not says(a, 'nothing was changed'), (a, sent))

    d = begin(h, 'TWICE')
    with ThreadPoolExecutor(2) as pool:
        both = list(pool.map(lambda _: call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin'), 'ab'))
    check('cancelled twice at once: removed once, and nobody is told that it runs on', [r for r in h.fakes.removed if r[0] == d['torrent_hash']] == [(d['torrent_hash'], True)]
          and d['id'] not in ids(h) and any(a.ok for a in both) and all(a.ok or says(a, 'cancelled already|cancelled, by this call or another') for a in both), both)

    # The same proof guards a replacement: the new one is started, the old one stays.
    d = begin(h, 'SWAPOLD')
    title = d['title'] + 'NEW'
    a = alternatives(h, d['id'], h.fakes.release(title, 2 * 10**9))
    old = h.fakes.torrents[d['torrent_hash']]
    with meanwhile(h, 'torrent-stop', lambda: (finish(old), blind())):
        a = call(h, 'replace_download', {'id': d['id'], 'choice_id': a.data['releases'][0]['id'], 'confirm': True}, 'admin')
    h.fakes.blind = False
    check('replaced while the old one finishes unseen: the old one is kept', a.ok and a.data['status'] == 'started_old_kept' and d['torrent_hash'] in h.fakes.torrents and says(a, 'could not show'), a)
    old.update(status=4, percentDone=.1)
    for q in fresh_queue(h):
        if q['id'] in (d['id'], a.data.get('download_id')):
            assert h.rest('DELETE', f"/activity/queue/{q['id']}")[0] == 204


@scenario
def neighbour(h, _):
    """Another download of the title may write to the same files. The queue may only repeat what that one was doing: then nothing is removed."""
    unsure = 'does not show for certain that another download of this title'
    alone(h)

    def clear():
        h.fakes.hidden.clear()
        empty(h)

    def both(name):
        """Two downloads of one title that write to one file, and a release that could replace the first."""
        clear()
        file = [(f'Interstellar.2014.{name}.mkv', 3 * 10**9)]
        old, twin = begin(h, name + '1', files=file), begin(h, name + '2', files=file)
        offered = alternatives(h, old['id'], h.fakes.release(old['title'] + 'NEW', 2 * 10**9))
        return old, twin, h.fakes.torrents[twin['torrent_hash']], offered.data['releases'][0]['id']

    def finish(t):
        t.update(status=6, percentDone=1, leftUntilDone=0, rateDownload=0, eta=-1)

    def cancelled(d):
        return call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')

    def replaced(d, choice):
        return call(h, 'replace_download', {'id': d['id'], 'choice_id': choice, 'confirm': True}, 'admin')

    def untouched(d):
        return (d['torrent_hash'], True) not in h.fakes.removed and h.fakes.torrents[d['torrent_hash']]['status'] == 4
    # Transmission's 2 is "checking its files": the progress of a finished torrent rises then.
    for name, change in (('finished', finish), ('stalled', lambda t: t.update(rateDownload=0, eta=-1)), ('paused', lambda t: t.update(status=0, rateDownload=0, eta=-1)),
                         ('checked', lambda t: t.update(status=2, percentDone=.4, rateDownload=0, eta=-1))):
        old, twin, t, choice = both(name.upper())
        change(t)
        if name == 'finished':
            h.fakes.hidden.add(twin['torrent_hash'])
        seen = next(q for q in fresh_queue(h) if q['id'] == twin['id'])
        assert seen['progress'] < 1 and not seen.get('download_speed'), seen
        adds, mark = h.fakes.adds, len(h.proxy.log)
        a, b = cancelled(old), replaced(old, choice)
        check(f'beside one that is {name}, which the queue does not prove: neither cancelled nor replaced, and nothing is started', a.failed and says(a, unsure) and b.failed and says(b, 'nothing was changed: .*' + unsure)
              and h.fakes.adds == adds and untouched(old) and not h.proxy.since(mark, '^DELETE|/(pause|resume|grab)$'), (a, b))
    t.update(status=4, percentDone=.4, rateDownload=1000, eta=100)
    fresh_queue(h)
    a = cancelled(old)
    check('once that one shows a speed: cancelled', a.ok and a.data['shared_files'] == 'unknown' and (old['torrent_hash'], True) in h.fakes.removed, a)

    old, twin, t, choice = both('DURING')
    with meanwhile(h, 'torrent-stop', lambda: (finish(t), h.fakes.hidden.add(twin['torrent_hash']))):
        a = cancelled(old)
    check('the other one finishes unseen during the stop: not cancelled, and it runs on', a.failed and says(a, unsure) and untouched(old), a)
    old, twin, t, choice = both('AFTERADD')
    with meanwhile(h, 'torrent-add', lambda: (finish(t), h.fakes.hidden.add(twin['torrent_hash']))):
        a = replaced(old, choice)
    check('the other one finishes unseen when the new one is started: the old one is kept, and it says so', a.ok and a.data['status'] == 'started_old_kept' and says(a, unsure) and untouched(old), a)
    old, twin, t, choice = both('ATLAST')
    with meanwhile(h, 'torrent-stop', lambda: (finish(t), h.fakes.hidden.add(twin['torrent_hash']))):
        a = replaced(old, choice)
    check('and at the stop of the old one, too', a.ok and a.data['status'] == 'started_old_kept' and says(a, unsure) and untouched(old), a)
    old, twin, t, choice = both('RUNNING')
    a = replaced(old, choice)
    check('beside one that is seen to run: replaced', a.ok and a.data['status'] == 'replaced' and a.data['shared_files'] == 'unknown' and (old['torrent_hash'], True) in h.fakes.removed, a)

    # The new one of this very call is a neighbour as well.
    def fresh(name, change):
        clear()
        d = begin(h, name)
        offered = alternatives(h, d['id'], h.fakes.release(d['title'] + 'NEW', 2 * 10**9))
        with meanwhile(h, 'torrent-add', lambda: change(list(h.fakes.torrents.values())[-1])):
            return d, replaced(d, offered.data['releases'][0]['id'])
    d, a = fresh('SLOW', lambda t: t.update(percentDone=0, rateDownload=0, eta=-1))
    check('the new one has no speed yet: replaced all the same', a.ok and a.data['status'] == 'replaced' and (d['torrent_hash'], True) in h.fakes.removed, a)
    d, a = fresh('QUICK', finish)
    check('the new one has finished at once: the old one is kept', a.ok and a.data['status'] == 'started_old_kept' and says(a, 'the new one has finished already') and untouched(d), a)
    clear()


@scenario
def out_of_the_queue(h, _):
    """Another download of the title has ended: its import failed and its files are still there, or it was imported and is shared."""
    failed, folder = r'another download of this title \(id \d+\) has failed, and its files may still be there', '/somewhere'

    def end(d, status, **more):
        """Its download is complete, and Streamline has finished with it."""
        h.fakes.torrents[d['torrent_hash']].update(status=6, percentDone=1, leftUntilDone=0, rateDownload=0, eta=-1)
        with h.core_db() as db:
            for column, value in {'status': status, 'save_path': folder, **more}.items():
                db.execute(f'update download_records set {column}=? where id=?', (value, d['id']))
            if status == 'completed':
                db.execute('update download_records set imported_at=update_time where id=?', (d['id'],))

    def both(name):
        """Two downloads of one title that write to one file, and a release that could replace the first."""
        alone(h)
        file = [(f'Interstellar.2014.{name}.mkv', 3 * 10**9)]
        old, twin = begin(h, name + '1', files=file), begin(h, name + '2', files=file)
        offered = alternatives(h, old['id'], h.fakes.release(old['title'] + 'NEW', 2 * 10**9))
        return old, twin, offered.data['releases'][0]['id']

    def cancelled(d):
        return call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')

    def replaced(d, choice):
        return call(h, 'replace_download', {'id': d['id'], 'choice_id': choice, 'confirm': True}, 'admin')

    def deleted(d):
        return (d['torrent_hash'], True) in h.fakes.removed

    def kept(d):
        return not deleted(d) and h.fakes.torrents[d['torrent_hash']]['status'] == 4

    old, twin, choice = both('FAILED')
    end(twin, 'failed', failure_reason='import: permission denied')
    listed = [q['id'] for q in fresh_queue(h)]
    record = h.rest('GET', '/activity/history')[1]['items'][0]
    assert listed == [old['id']] and record['id'] == twin['id'] and record.get('retryable') in (True, None), (listed, record)
    adds, mark = h.fakes.adds, len(h.proxy.log)
    a, b = cancelled(old), replaced(old, choice)
    check('beside one whose import has failed: neither cancelled nor replaced, and nothing is started', a.failed and says(a, failed) and b.failed and says(b, 'nothing was changed: ' + failed)
          and h.fakes.adds == adds and kept(old) and not h.proxy.since(mark, '^DELETE|/(pause|resume|grab)$'), (a, b))
    with h.proxy.fault('/activity/history'):
        a, b = cancelled(old), replaced(old, choice)
    check('when the history cannot be read, that is not known: the same', a.failed and says(a, 'download history could not be read') and b.failed and says(b, 'nothing was changed: the download history') and h.fakes.adds == adds and kept(old), (a, b))
    if Host.new:
        assert h.rest('POST', f"/activity/history/{twin['id']}/block")[0] == 204
        assert h.rest('GET', '/activity/history')[1]['items'][0]['retryable'] is False
        a = cancelled(old)
        check('blocked by hand after it: its files are still there, so not cancelled', a.failed and says(a, failed) and kept(old), a)
    assert h.rest('DELETE', f"/activity/history/{twin['id']}")[0] == 204
    a = cancelled(old)
    check('once its entry is deleted: cancelled, as nobody needs its files', a.ok and 'shared_files' not in a.data and deleted(old), a)

    # A held one that a person has rejected: Streamline has removed its torrent and its files.
    old, twin, choice = both('REJECTED')
    end(twin, 'held')
    code, _ = h.rest('POST', f"/downloads/{twin['id']}/resolve", {'action': 'delete'})
    assert code == 204 and deleted(twin), code
    fresh_queue(h)
    a = cancelled(old)
    check('beside one that was rejected with its files: cancelled', a.ok and 'shared_files' not in a.data and deleted(old), a)

    old, twin, choice = both('IMPORTED')
    end(twin, 'completed')
    fresh_queue(h)
    a = cancelled(old)
    check('beside one that was imported: cancelled, and says what that one may have lost', a.ok and a.data['shared_files'] == 'imported' and says(a, 'was imported before.*file of its own in the library') and deleted(old), a)

    old, twin, choice = both('IMPORTEDSWAP')
    end(twin, 'completed')
    fresh_queue(h)
    a = replaced(old, choice)
    check('replaced beside one that was imported: says both, what the new one and what the imported one may have lost', a.ok and a.data['status'] == 'replaced' and (a.data['shared_files'], a.data['also_shared']) == ('unknown', ['imported'])
          and says(a, 'is in the queue. It could not be checked.*was imported before') and deleted(old), a)

    for status, done in (('failed', False), ('completed', True)):
        old, twin, choice = both('LEAVES' + status.upper())
        with meanwhile(h, 'torrent-stop', lambda: end(twin, status)):
            a = cancelled(old)
        if done:
            check('it is imported during the stop: cancelled, and says so', a.ok and a.data['shared_files'] == 'imported' and deleted(old), a)
        else:
            check('it fails and leaves the queue during the stop: not cancelled, and it runs on', a.failed and says(a, failed) and kept(old), a)
    old, twin, choice = both('REMOVED')
    with meanwhile(h, 'torrent-stop', lambda: h.rest('DELETE', f"/activity/queue/{twin['id']}")):
        a = cancelled(old)
    check('it leaves without a trace during the stop: not cancelled, and says to try again', a.failed and says(a, 'left the queue during this call.*Try again') and kept(old), a)
    a = cancelled(old)
    check('and again: cancelled', a.ok and deleted(old), a)
    for when in ('torrent-add', 'torrent-stop'):
        old, twin, choice = both('SWAP' + when[-3:].upper())
        with meanwhile(h, when, lambda: end(twin, 'failed')):
            a = replaced(old, choice)
        check(f'it fails and leaves the queue during a replacement ({when}): the old one is kept, and it says so', a.ok and a.data['status'] == 'started_old_kept' and says(a, failed) and kept(old), a)
    alone(h)


@scenario
def other_episodes(h, hosts):
    """Another episode of the series may share files. What is known counts like another download of the title, what is not known is said."""
    where, common = {'series_id': ensure_series(h, 81189), 'season': 2}, ('Season.nfo', 10**6)

    def begin_episode(h, episode, title):
        title = f'Breaking Bad {title} 1080p BluRay x264-STAND'
        pick = offer(h, 'search_series_releases', {**where, 'series_id': ensure_series(h, 81189), 'episode': episode}, h.fakes.release(title, 10**9))[title]['id']
        a = call(h, 'start_series_download', {'choice_id': pick, 'confirm': True})
        assert a.ok and a.data.get('download_id'), a
        return next(q for q in fresh_queue(h) if q['id'] == a.data['download_id'])

    def both(name, first='S02E07'):
        """Two episodes in one folder, with one file that both torrents have."""
        alone(h)
        all = []
        for n, title in ((7, first), (8, 'S02E08')):
            r = f'Breaking Bad {title} 1080p BluRay x264-STAND'
            files = [(f'Breaking.Bad.S02E{n:02}.1080p.mkv', 999 * 10**6), common]
            release = h.fakes.release('Breaking.Bad.S02.' + name, 10**9, files)
            release['title'] = r
            pick = offer(h, 'search_series_releases', {**where, 'episode': n}, release)[r]['id']
            a = call(h, 'start_series_download', {'choice_id': pick, 'confirm': True})
            assert a.ok, a
            all.append(next(q for q in fresh_queue(h) if q['id'] == a.data['download_id']))
        a, b = [{f['name'] for f in h.fakes.torrents[d['torrent_hash']]['files']} for d in all]
        assert len(a & b) == 1 and a != b, (a, b)
        return *all, h.fakes.torrents[all[1]['torrent_hash']]

    def finish(t):
        t.update(status=6, percentDone=1, leftUntilDone=0, rateDownload=0, eta=-1)

    def end(d, status):
        finish(h.fakes.torrents[d['torrent_hash']])
        with h.core_db() as db:
            db.execute("update download_records set status=?, save_path='/somewhere', failure_reason=?, imported_at=case when ?='completed' then update_time end where id=?",
                       (status, 'import: permission denied' if status == 'failed' else '', status, d['id']))

    def cancelled(d, h=h):
        return call(h, 'cancel_download', {'id': d['id'], 'confirm': True}, 'admin')

    def deleted(d):
        return (d['torrent_hash'], True) in h.fakes.removed
    for name, change in (('running', None), ('finished', lambda d: finish(h.fakes.torrents[d['torrent_hash']])), ('finished and not readable', lambda d: (finish(h.fakes.torrents[d['torrent_hash']]), h.fakes.hidden.add(d['torrent_hash']))), ('failed', lambda d: end(d, 'failed'))):
        old, other, t = both(name[:4].upper() + str(len(name)))
        if change:
            change(other)
        a = cancelled(old)
        h.fakes.hidden.clear()
        check(f'another episode of the season is {name}: cancelled, and says that common files could not be ruled out', a.ok and a.data['shared_files'] == 'season' and says(a, f"does not say whether download {other['id']}, of another episode of this season, had files in common") and deleted(old), a)
    old, other, t = both('IMPORTED')
    end(other, 'completed')
    a = cancelled(old)
    check('it was imported: nothing is said, as the library has it', a.ok and 'shared_files' not in a.data and deleted(old), a)

    old, other, t = both('SWAP')
    a = alternatives(h, old['id'], h.fakes.release('Breaking Bad S02E07 1080p BluRay x264-OTHER', 10**9))
    check('the same is said before a replacement is chosen', a.ok and says(a, 'The same goes for the downloads of other episodes of this season'), a)
    a = call(h, 'replace_download', {'id': old['id'], 'choice_id': a.data['releases'][0]['id'], 'confirm': True}, 'admin')
    check('and after it', a.ok and a.data['status'] == 'replaced' and a.data['shared_files'] == 'unknown' and a.data['also_shared'] == ['season'] and says(a, f"download {other['id']}, of another episode"), a)

    # The name of the release says that it has both episodes.
    for name, change, why in (('has finished', finish, '^NOT_CANCELLABLE: another download of this title has finished'), ('is not seen to be unfinished', lambda t: t.update(rateDownload=0, eta=-1), 'does not show for certain')):
        other, old, _ = both('PAIR' + str(len(name)), 'S02E07E08')
        t = h.fakes.torrents[other['torrent_hash']]
        offered = alternatives(h, old['id'], h.fakes.release('Breaking Bad S02E08 1080p BluRay x264-OTHER', 10**9)).data['releases'][0]['id']
        change(t)
        adds = h.fakes.adds
        a, b = cancelled(old), call(h, 'replace_download', {'id': old['id'], 'choice_id': offered, 'confirm': True}, 'admin')
        check(f'a release of both episodes, filed under the other one, {name}: neither cancelled nor replaced', a.failed and says(a, why) and b.failed and says(b, 'nothing was changed') and not deleted(old) and h.fakes.adds == adds and h.fakes.torrents[old['torrent_hash']]['status'] == 4, (a, b))
    t.update(status=4, rateDownload=1000, eta=100)
    a = cancelled(old)
    check('and once it shows a speed: cancelled', a.ok and a.data['shared_files'] == 'unknown' and deleted(old), a)
    alone(h)

    # A release can go on into the next season, and a pack of that one has the same episodes.
    def crossing(season, episode, title, files):
        release = h.fakes.release('Breaking.Bad.Both', 10**9, [(f'Breaking.Bad.S{s:02}E{e:02}.1080p.mkv', 10**8) for s, e in files])
        release['title'] = r = f'Breaking Bad {title} 1080p BluRay x264-STAND'
        pick = offer(h, 'search_series_releases', {**where, 'season': season, **({'episode': episode} if episode else {})}, release)[r]['id']
        a = call(h, 'start_series_download', {'choice_id': pick, 'confirm': True})
        assert a.ok and a.data.get('download_id'), a
        return next(q for q in fresh_queue(h) if q['id'] == a.data['download_id'])
    old, whole = crossing(1, 12, 'S01E12-S02E02', [(1, 12), (2, 1), (2, 2)]), crossing(2, None, 'S02', [(2, e) for e in range(1, 14)])
    assert [d['episode']['scope'] for d in (old, whole)] == ['episode', 'season'], (old, whole)
    assert len({f['name'] for f in h.fakes.torrents[old['torrent_hash']]['files']} & {f['name'] for f in h.fakes.torrents[whole['torrent_hash']]['files']}) == 2
    finish(h.fakes.torrents[whole['torrent_hash']])
    fresh_queue(h)
    a = cancelled(old)
    check('a release from one season into the next, beside the finished pack of that one: not cancelled', a.failed and says(a, '^NOT_CANCELLABLE: another download of this title has finished') and not deleted(old), a)
    alone(h)

    # The built-in client tells the names on disk, also those of another season.
    h = hosts['builtin']
    two = [begin_episode(h, n, f'S02E{n:02}') for n in (5, 6)]
    a, b = [cancelled(d, h) for d in two]
    check('two episodes cancelled one right after the other: nothing is said of the first, which is gone', a.ok and b.ok and 'shared_files' not in b.data and b.data['client_removal'] == 'confirmed', (a, b))
    old, other = [begin_episode(h, n, f'S02E{n:02}') for n in (7, 8)]
    a = cancelled(begin_episode(h, 9, 'S02E09'), h)
    check('the built-in client has other names for the other episodes: cancelled, and nothing is said', a.ok and 'shared_files' not in a.data, a)
    listed = h.rest('GET', '/torrents')[1]

    def alike(**state):
        return dict(code=200, body=json.dumps({**listed, 'items': [{**t, 'name': 'one name', **(state if t['hash'] == other['torrent_hash'] else {})} for t in listed['items']]}))
    mark = len(h.proxy.log)
    with h.proxy.fault('/torrents$', **alike(status='seeding', progress=1, size=9)):
        a = cancelled(old, h)
    check('it has one name for both and has finished the other one: not cancelled, and not stopped', a.failed and says(a, '^NOT_CANCELLABLE: another download') and not h.proxy.since(mark, '^DELETE|/pause$'), a)
    with h.proxy.fault('/torrents$', **alike(status='stalled', progress=.4, size=9)):
        a = cancelled(old, h)
    check('one name, and the other one is unfinished: cancelled, and says that they shared the files', a.ok and a.data['shared_files'] == 'same', a)
    assert h.rest('DELETE', f"/activity/queue/{other['id']}")[0] == 204


@scenario
def packs(h, hosts):
    """With download.selective_files, on by itself since 4.3.0, Streamline loads only the wanted episodes of a season pack, and a second start of it joins that download."""
    sid, title = ensure_series(h, 79126), 'The Wire S01 1080p BluRay x264-PACK'
    release = h.fakes.release(title, 6 * 10**8, pack('The Wire', 1, 10**8, 6))

    def wanted(first, last, status):
        with h.core_db() as db:
            db.execute('update episodes set status=? where number between ? and ? and season_episodes in (select id from seasons where tv_show_seasons=? and number=1)', (status, first, last, sid))

    def start():
        pick = offer(h, 'search_series_releases', {'series_id': sid, 'season': 1}, release)[title]['id']
        return call(h, 'start_series_download', {'choice_id': pick, 'confirm': True})
    wanted(3, 12, 'available')
    first = start()
    row = next(q for q in fresh_queue(h) if q['id'] == first.data['download_id'])
    joins = row.get('selection_state') == 'applied'
    shown = [x.get('size_bytes') for x in (*call(h, 'download_queue').data['items'], call(h, 'download_status', {'download_id': row['id']}).data) if row['id'] in (x.get('id'), x.get('download_id'))]
    check('the size is that of what is loaded', shown == [row['selected_bytes'] if joins else 6 * 10**8] * 2 and (not joins or 0 < row['selected_bytes'] < 6 * 10**8), (shown, row))
    print('NOTE  this Streamline', 'chooses the files of a release by itself' if joins else 'loads whole releases')
    wanted(3, 4, 'wanted')
    second = start()
    if joins:
        check('the pack once more, for other episodes: joins the download, and says how to find it', second.ok and 'download_id' not in second.data and says(second, 'joined to that download') and [q['id'] for q in titled(h, title)] == [row['id']], second)
    else:
        check('the pack once more, for other episodes: refused, as its client has it', second.failed and says(second, 'already exists in the download client'), second)
    a = call(h, 'cancel_download', {'id': row['id'], 'confirm': True}, 'admin')
    check('and it can be cancelled', a.ok and row['id'] not in ids(h), a)
    wanted(1, 12, 'wanted')

    # The built-in client takes no second torrent of one name. Streamline words a refusal differently for a season than for an episode.
    h = hosts['builtin']
    sid, made = ensure_series(h, 81189), []
    for season, episode in ((2, None), (3, None), (3, 1)):
        release = h.fakes.release('Breaking.Bad.One.Name', 6 * 10**8, [(f'Breaking.Bad.S{season:02}E{e:02}.mkv', 10**8) for e in range(1, 7)])
        release['title'] = r = f'Breaking Bad S{season:02}{f"E{episode:02}" if episode else ""} 1080p BluRay x264-NAME'
        pick = offer(h, 'search_series_releases', {'series_id': sid, 'season': season, **({'episode': episode} if episode else {})}, release)[r]['id']
        a = call(h, 'start_series_download', {'choice_id': pick, 'confirm': True})
        if season == 2:
            assert a.ok, a
            made = ids(h)
        else:
            check(f'{"an episode" if episode else "a season pack"} that the client refuses: says that nothing was started', a.failed and says(a, 'Streamline rejected this release; nothing was started') and ids(h) == made, a)
    alone(h)


@scenario
def magnet_links(main, hosts):
    """A magnet link that the user has, added to Streamline's own client, where that is turned on."""
    wanted = hashlib.sha1(b'stand magnet').hexdigest()
    args = {'magnet': f'magnet:?xt=urn:btih:{wanted}&dn=stand', 'confirm': True}
    a = call(main, 'add_magnet', args, 'admin')
    check('magnets are off by default: not listed, and refused', 'add_magnet' not in tool_names(main, 'admin') and a.failed and says(a, '^MAGNETS_OFF'), a)
    a = call(hosts['magnet elsewhere'], 'add_magnet', args, 'admin')
    check('with another client there is nothing to add it to', a.failed and says(a, '^NO_BUILTIN_CLIENT'), a)
    h = hosts['magnet']
    check('turned on: listed', 'add_magnet' in tool_names(h, 'admin'))
    a = call(h, 'add_magnet', args, 'member')
    check('a member may not', a.failed and says(a, 'nothing was added.*admin role required'), a)
    assert h.rest('GET', '/torrents/' + wanted)[0] == 404
    a = call(h, 'add_magnet', args, 'admin')
    check('an administrator may: added', a.ok and a.data['status'] == 'added' and a.data['hash'] == wanted, a)
    check('and the built-in client has it', h.rest('GET', '/torrents/' + wanted)[0] == 200)
    a = call(h, 'add_magnet', args, 'admin')
    check('once more: says that it is there already', a.ok and a.data['status'] == 'already_there', a)
    assert h.rest('DELETE', '/torrents/' + wanted)[0] == 204


@scenario
def built_in_client(_, hosts):
    """Streamline's own client can be asked about one torrent, before the removal and after it."""
    h = hosts['builtin']
    folder = h.dir / 'downloads'

    def own(name, whole=False):
        content = hashlib.sha256(name.encode()).digest() * 4096  # two pieces
        file = folder / f'Interstellar.2014.1080p.BluRay.x264-{name}.mkv'
        if whole:
            file.write_bytes(content)
        d = begin(h, name, size=len(content), content=content)
        return d, file, {'id': d['id'], 'confirm': True}

    def torrent(d):
        return h.rest('GET', '/torrents/' + d['torrent_hash'])
    for name, paused in (('RUNS', False), ('STOPPED', True)):
        d, file, args = own(name)
        if paused:
            assert h.rest('POST', f"/activity/queue/{d['id']}/pause")[0] == 204
        code, was = torrent(d)
        assert code == 200 and was['progress'] < 1 and (was['status'] == 'paused') == paused, was
        mark = len(h.proxy.log)
        a = call(h, 'cancel_download', args, 'admin')
        check(f'{name}: cancelled, and the client itself confirms the removal', a.ok and a.data == {'id': d['id'], 'status': 'cancelled', 'client_removal': 'confirmed'} and torrent(d)[0] == 404 and d['id'] not in ids(h), a)
        check(f'{name}: without starting it for a proof', not h.proxy.since(mark, '/resume$'))
    for name, stop in (('WHOLE', False), ('WHOLESTOP', True)):
        d, file, args = own(name, whole=True)
        deadline = time.time() + 20
        while torrent(d)[1]['progress'] < 1 and time.time() < deadline:
            time.sleep(.2)
        if stop:
            assert h.rest('POST', f"/activity/queue/{d['id']}/pause")[0] == 204
        assert torrent(d)[1]['progress'] == 1, torrent(d)
        # A queue from before, as when Streamline could not read it.
        code, q = h.rest('GET', '/activity/queue')
        old = json.dumps({**q, 'items': [{**x, 'status': 'paused', 'progress': .1} for x in q['items'] if x['id'] == d['id']]})
        assert '"progress": 0.1' in old, q
        with h.proxy.fault('/activity/queue$', code=200, body=old):
            a = call(h, 'cancel_download', args, 'admin')
        check(f'{name}: finished, and the queue says paused at 10 percent: left alone with its file', a.failed and says(a, '^NOT_CANCELLABLE') and torrent(d)[0] == 200 and file.exists(), a)
        assert h.rest('DELETE', f"/activity/queue/{d['id']}")[0] == 204

    d, file, args = own('LOCKED')
    file.write_bytes(b'x' * 100)
    folder.chmod(0o555)
    try:
        a = call(h, 'cancel_download', args, 'admin')
        pending = [p['hash'] for p in h.rest('GET', '/torrents')[1]['pending_removals']]
    finally:
        folder.chmod(0o755)
    assert d['torrent_hash'] in pending, 'the scenario needs a file that cannot be deleted'
    check('files that cannot be deleted: says so, and not where they are', a.ok and a.data['client_removal'] == 'files_pending' and 'could not be deleted yet' in a.data['note'] and str(folder) not in a.text, a)

    d, file, args = own('KEPT')
    for name, fault, why in (('its torrent is not there', dict(code=404, body='{"message":"torrent not found"}'), 'not in the built-in client'), ('it cannot be read', dict(code=500), 'could not read its torrent')):
        with h.proxy.fault('/torrents/[0-9a-f]{40}$', **fault):
            a = call(h, 'cancel_download', args, 'admin')
        check(f'{name}: not cancelled', a.failed and says(a, 'not cancelled.*' + why) and d['id'] in ids(h) and torrent(d)[1]['status'] != 'paused', a)
    with h.proxy.fault('/torrents$'):
        a = call(h, 'cancel_download', args, 'admin')
    check('cancelled, but the list cannot be read after it: the removal is not confirmed', a.ok and a.data['client_removal'] == 'not_confirmed' and torrent(d)[0] == 404, a)
    # Two torrents of the title have names of their own here: this client refuses a second one of the same name.
    d, file, args = own('PAIR1')
    twin, *_ = own('PAIR2')
    row = next(q for q in fresh_queue(h) if q['id'] == twin['id'])
    assert not row.get('download_speed'), row  # so the queue proves nothing
    listed = h.rest('GET', '/torrents')[1]
    names = {t['hash']: t['name'] for t in listed['items']}
    assert names[d['torrent_hash']] != names[twin['torrent_hash']], names

    def alike(**state):
        return dict(code=200, body=json.dumps({**listed, 'items': [{**t, 'name': 'one name', **(state if t['hash'] == twin['torrent_hash'] else {})} for t in listed['items']]}))
    mark = len(h.proxy.log)
    for name, fault, why in (('the list of torrents cannot be read', dict(code=500), 'does not show for certain'), ('same names, and the client is checking the other one', alike(status='checking', progress=.4, size=9), 'does not show for certain'),
                             ('same names, and the client has finished the other one', alike(status='seeding', progress=1, size=9), '^NOT_CANCELLABLE: another download')):
        with h.proxy.fault('/torrents$', **fault):
            a = call(h, 'cancel_download', args, 'admin')
        check(f'beside another one, {name}: not cancelled', a.failed and says(a, why) and torrent(d)[0] == 200, a)
    check('and it was not even stopped for that', not h.proxy.since(mark, '^DELETE|/pause$'))
    with h.proxy.fault('/torrents$', **alike(status='stalled', progress=.4, size=9)):
        a = call(h, 'cancel_download', args, 'admin')
    check('same names, and the client itself says that the other one is unfinished: cancelled, without a speed', a.ok and a.data['shared_files'] == 'same' and torrent(d)[0] == 404, a)
    d, file, args = own('PAIR3')
    a = call(h, 'cancel_download', args, 'admin')
    check('the names are known to differ: cancelled, and nothing is said of the other one', a.ok and 'shared_files' not in a.data and a.data['client_removal'] == 'confirmed' and torrent(twin)[0] == 200, a)
    assert h.rest('DELETE', f"/activity/queue/{twin['id']}")[0] == 204
    # So a replacement can say all of it.
    d, file, args = own('BEFORE')
    title = d['title'] + '2'
    content = b'y' * 131072
    a = alternatives(h, d['id'], h.fakes.release(title, len(content), content=content))
    check('the names on disk are known, so there is no warning', a.ok and 'note' not in a.data, a)
    a = call(h, 'replace_download', {'id': d['id'], 'choice_id': a.data['releases'][0]['id'], 'confirm': True}, 'admin')
    check('replaced, and the removal of the old one is confirmed', a.ok and a.data['status'] == 'replaced' and a.data['client_removal'] == 'confirmed' and 'note' not in a.data and torrent(d)[0] == 404, a)
    assert h.rest('DELETE', f"/activity/queue/{a.data['download_id']}")[0] == 204


@scenario
def other_kinds(h, _):
    """Films and series only: a book in the same queue is counted, and its ID is answered like one that does not exist."""
    for q in queue(h):
        assert h.rest('DELETE', f"/activity/queue/{q['id']}")[0] == 204
    film, d = begin(h, 'FILMSIDE'), begin(h, 'BOOK')
    title, ident = 'Test Book', d['id']
    with h.core_db() as db:
        book = db.execute("insert into books (create_time, update_time, hardcover_id, title, ebook_status) values (current_timestamp, current_timestamp, 42, ?, 'downloading')", (title,)).lastrowid
        db.execute("update download_records set movie_download_records=null, book_download_records=?, book_kind='ebook', title=? where id=?", (book, title, ident))
    assert next(q for q in fresh_queue(h) if q['id'] == ident)['book']['id'] == book
    for key in ('admin', 'admin_read', 'member'):
        a = call(h, 'download_queue', {}, key)
        check(f'the queue has the film and only counts the book ({key})', a.ok and [x['id'] for x in a.data['items']] == [film['id']] and a.data.get('not_shown') == 1 and title not in a.text, a)
    tools = {'download_status': {'download_id': ident}, 'control_download': {'id': ident, 'action': 'pause'}, 'cancel_download': {'id': ident, 'confirm': True},
             'download_alternatives': {'id': ident}, 'replace_download': {'id': ident, 'choice_id': 'x' * 26, 'confirm': True}}

    def closed(where):
        mark = len(h.proxy.log)
        for tool, args in tools.items():
            a, b = call(h, tool, args, 'admin'), call(h, tool, {k: 999999 if v == ident else v for k, v in args.items()}, 'admin')
            check(f'{tool}: a book {where} is answered like an ID that does not exist', a.failed and b.failed and a.text == b.text, (a, b))
        sent = [e for e in h.proxy.since(mark) if e['method'] != 'GET']
        check(f'and nothing was changed for the book {where}', not sent and h.fakes.torrents[d['torrent_hash']]['status'] == 4, sent)
    closed('in the queue')
    assert h.rest('DELETE', f"/activity/queue/{film['id']}")[0] == 204
    fresh_queue(h)
    a = call(h, 'download_queue')
    check('with the book alone, the empty list does not say that nothing is downloading', a.ok and a.data['items'] == [] and a.data.get('not_shown') == 1 and 'not of a film or a series' in a.data.get('note', ''), a)
    with h.core_db() as db:
        db.execute("update download_records set status='completed', imported_at=update_time where id=?", (ident,))
    fresh_queue(h)
    closed('in the history')
    a = call(h, 'download_queue')
    check('and an empty queue has no such note', a.ok and set(a.data) == {'items', 'refreshed_at'}, a)
    d = begin(h, 'UNTITLED')
    assert h.rest('DELETE', f"/movies/{ensure_movie(h, 157336)}")[0] in (200, 204)
    fresh_queue(h)
    a = call(h, 'download_queue')
    check('a film deleted from the library takes its download out of the queue, and the torrent goes on: the description of the tool says so', a.ok and set(a.data) == {'items', 'refreshed_at'}
          and h.fakes.torrents.pop(d['torrent_hash'])['status'] == 4 and 'deleted from the library' in next(t for t in rpc(h, 'member', 'tools/list')[1]['result']['tools'] if t['name'] == 'download_queue')['description'], a)


def alternatives(h, id, *releases, key='admin'):
    h.fakes.releases = list(releases)
    return call(h, 'download_alternatives', {'id': id}, key)


@scenario
def download_alternatives(h, _):
    mid, t = ensure_movie(h, 157336), 'Interstellar 2014 1080p BluRay x264-'
    d, twin = begin(h, 'ALT'), begin(h, 'TWIN2')
    now = datetime.now(timezone.utc).strftime('%Y-%m-%d %H:%M:%S+00:00')
    with h.core_db() as db:
        rows = [('FAILED', now, 0), ('OLDFAIL', '2020-01-01 00:00:00+00:00', 0), ('BLOCKED', '2020-01-01 00:00:00+00:00', 1)]
        clone_rows(db, 'download_records', f"id={d['id']}", 3, lambda i: {
            'title': t + rows[i][0], 'status': 'failed', 'torrent_hash': f'{i + 77:040x}', 'create_time': rows[i][1],
            'update_time': rows[i][1], 'rejected': rows[i][2],
            **({'rejected_at': rows[i][1], 'rejected_reason': 'by_hand'} if rows[i][2] and h.new else {})})
    rel, adds, mark = h.fakes.release, h.fakes.adds, len(h.proxy.log)
    listed = [rel(t + 'GOOD', 2 * 10**9), rel(d['title'].replace(' ', '.'), 2 * 10**9), rel(twin['title'], 2 * 10**9),
              rel(t + 'FAILED', 2 * 10**9), rel(t + 'OLDFAIL', 2 * 10**9), rel(t + 'BLOCKED', 2 * 10**9),
              rel('Interstellar 2014 Trailer 1080p x264-T', 10**8), rel('Interstellar 1996 1080p BluRay x264-YEAR', 2 * 10**9), rel(t + 'DEAD', 2 * 10**9, seeders=0),
              rel(t + 'HUGE', LIMIT + 1), rel('Interstellar 2014 480p BluRay x264-LOW', 10**9), rel(t + 'NOCOUNT', 2 * 10**9, seeders=None)]
    a = alternatives(h, d['id'], *listed)
    got = {r['title'][-8:].split('-')[-1]: r for r in a.data.get('releases', [])}
    # Streamline 4.2.0 does not tell that one is blocked, and the answer says so.
    real = {'GOOD', 'OLDFAIL', 'NOCOUNT'} if h.new else {'GOOD', 'OLDFAIL', 'NOCOUNT', 'BLOCKED'}
    check('alternatives: only real ones are offered', a.ok and set(got) == real and all(r.get('id') for r in got.values()), a)
    check('and whether it could be known which are blocked', ('blocklist_note' in a.data) == (not h.new), a)
    check('and one of them has no known number of seeders', 'seeders' not in got['NOCOUNT'] and got['GOOD']['seeders'] == 9, got)
    why = {e['title'].split('-')[-1]: e['reason'] for e in a.data.get('excluded', [])}
    check('and what was left out is listed with its reason', a.data.get('excluded_count') == 12 - len(real) and all(
        n in real or re.search(p, why.get(n, '')) for n, p in {'ALT': 'current', 'TWIN2': 'queue', 'FAILED': 'failed', 'BLOCKED': 'block',
                                                  'T': 'trailer', 'YEAR': 'another year', 'DEAD': 'seeders', 'HUGE': '10 GB', 'LOW': 'profile'}.items()), why)
    check('nothing is started or cancelled by asking', h.fakes.adds == adds and not h.proxy.since(mark, '^DELETE|/grab')
          and {d['id'], twin['id']} <= ids(h))
    check('no link in the answer', 'slr1.' not in a.text and 'http' not in a.text, a)
    a = alternatives(h, d['id'], *listed, key='member')
    check('a member can look at alternatives', a.ok and len(a.data['releases']) == len(real), a)
    for key, reason in (('request_only', 'role|request-only'), ('admin_read', 'read-only')):
        a = alternatives(h, d['id'], *listed, key=key)
        check(f'alternatives are refused for {key}', a.failed and says(a, reason), a)
    with h.core_db() as db:
        db.execute('update download_records set uploaded=1 where id=?', (d['id'],))
    fresh_queue(h)
    a = alternatives(h, d['id'], *listed)
    check('files that were uploaded are NOT_REPLACEABLE', a.failed and a.text.startswith('NOT_REPLACEABLE') and says(a, 'uploaded'), a)
    with h.core_db() as db:
        db.execute('update download_records set uploaded=0 where id=?', (d['id'],))
    fresh_queue(h)
    paths = ['/activity/queue$', f'/movies/{mid}$', '/activity/history', '/activity/blocklist', '/search$']
    bad = []
    for p in paths:
        for name, fault in (('500', dict(code=500)), ('null', dict(code=200, body='null')), ('HTML', dict(
                code=200, body=f'<html>{RAW}</html>', ctype='text/html')), ('dropped', dict(code=None))):
            with h.proxy.fault(p, **fault):
                a = alternatives(h, d['id'], *listed)
            if not a.failed:
                bad.append(f'{p} {name}: {a}')
    check('each broken host answer is an error, never a shorter list of exclusions', not bad, bad)
    set_status(h, d['id'], 'held')
    fresh_queue(h)
    a = alternatives(h, d['id'], *listed)
    check('a held download is NOT_REPLACEABLE', a.failed and a.text.startswith('NOT_REPLACEABLE'), a)
    set_status(h, d['id'], 'downloading')
    a = alternatives(h, 999999, *listed)
    check('an unknown download is an error', a.failed and says(a, 'neither in the queue'), a)
    alone(h)


@scenario
def replace(h, _):
    mid, t = ensure_movie(h, 157336), 'Interstellar 2014 1080p BluRay x264-'

    def setup(name):
        d = begin(h, name)
        a = alternatives(h, d['id'], h.fakes.release(f'{t}{name}NEW', 2 * 10**9))
        assert a.ok and len(a.data['releases']) == 1, a
        return d, {'id': d['id'], 'choice_id': a.data['releases'][0]['id'], 'confirm': True}, f'{t}{name}NEW'

    def running(d, title):
        q = fresh_queue(h)
        return d['id'] in [x['id'] for x in q], [x['id'] for x in q if x['title'] == title]

    d, args, title = setup('REPL')
    adds, mark = h.fakes.adds, len(h.proxy.log)
    for name, change, key in (('without confirm', {**args, 'confirm': False}, 'admin'), ('for a member', args, 'member'),
                              ('for request_only', args, 'request_only'), ('for a read-only key', args, 'admin_read'),
                              ('with an invented choice', {**args, 'choice_id': 'x' * 26}, 'admin'),
                              ('for another download', {**args, 'id': 999999}, 'admin')):
        a = call(h, 'replace_download', change, key)
        check(f'replace is refused {name}', a.failed, a)
    a = call(h, 'start_movie_download', {'choice_id': args['choice_id'], 'confirm': True}, 'admin')
    check('a choice to replace does not work as a plain start', a.failed, a)
    assert h.allow('admin', False)[0] == 204
    a = call(h, 'replace_download', args, 'admin')
    assert h.allow('admin', True)[0] == 204
    check('switched off with the choice outstanding: refused', a.failed and says(a, 'WRITES_OFF'), a)
    check('none of those started or cancelled anything', h.fakes.adds == adds and not h.proxy.since(mark, '^DELETE|/grab'))
    a = call(h, 'replace_download', args, 'admin')
    old, new = running(d, title)
    check('the chosen release takes the place of the old download', a.ok and a.data.get('status') == 'replaced'
          and not old and new == [a.data.get('download_id')] and a.data.get('title') == title, a)
    check('the old torrent went with its files', (d['torrent_hash'], True) in h.fakes.removed)
    order = [e['method'] + ' ' + e['path'].split('/')[-1] for e in h.proxy.since(mark, '^DELETE|/grab|/pause$|/replace$')]
    check("the new one was started before the old one was cancelled, and never by upstream's own replace",
          order == ['POST grab', 'POST pause', f"DELETE {d['id']}"], order)
    check('the old release is not blocklisted', d['title'] not in blocked(h))
    print('NOTE  the movie is', movie(h, 157336)['status'], 'in the library while its replacement is downloading')
    a = call(h, 'replace_download', args, 'admin')
    check('a repeat changes nothing', a.failed and running(d, title)[1] == new, a)

    # Another tracker's name for the same file: Streamline shows no file names of this client.
    d = begin(h, 'FILE')
    same = h.fakes.torrents[d['torrent_hash']]['name']
    a = alternatives(h, d['id'], h.fakes.release(t + 'OTHER', 2 * 10**9, [(same, 2 * 10**9)]))
    check('alternatives warn that file names are not known', a.ok and a.data['replaceable'] and 'does not say which files' in a.data.get('note', ''), a)
    a = call(h, 'replace_download', {'id': d['id'], 'choice_id': a.data['releases'][0]['id'], 'confirm': True}, 'admin')
    check('replaced by a release with the same file name: the answer says that this was not checked',
          a.ok and a.data['status'] == 'replaced' and 'could not be checked' in a.data.get('note', ''), a)

    # Two replacements of one download at once.
    d = begin(h, 'RACE')
    a = alternatives(h, d['id'], *(h.fakes.release(f'{t}RACE{i}', 2 * 10**9) for i in '12'))
    with ThreadPoolExecutor(2) as pool:
        both = list(pool.map(lambda r: call(h, 'replace_download', {'id': d['id'], 'choice_id': r['id'], 'confirm': True}, 'admin'),
                             a.data['releases']))
    check('replaced twice at once: only one says replaced, the other that it was not the one',
          sorted(str(a.data.get('status')) for a in both) == ['replaced', 'started_old_gone'] and any(says(a, 'replaced twice') for a in both)
          and d['id'] not in ids(h), both)

    # Faults between the steps.
    def attempt(name, *faults, before=lambda d: None):
        d, args, title = setup(name)
        before(d)
        with contextlib.ExitStack() as stack:
            for match, fault in faults:
                stack.enter_context(h.proxy.fault(match, **fault))
            a = call(h, 'replace_download', args, 'admin')
        return a, *running(d, title)
    gone, broken = dict(code=None), dict(code=500)
    for name, fault in (('refused', dict(code=422, body='{"code":"grab_rejected","message":"this search result has expired; search again to grab it"}')), ('answered 403', dict(code=403, body='{"message":"member role required"}'))):
        a, old, new = attempt('A' + name[:3].upper() + name[-1], ('/grab$', fault))
        check(f'start {name}: an error, the old download runs on', a.failed and old and not new and says(a, 'left as it was'), a)
    for name, fault, came in (('lost before it started', gone, False), ('lost after it started', dict(code=None, forward=True), True),
                              ('500 after it started', dict(code=500, forward=True), True),
                              ('page of a proxy', dict(code=200, **SENSELESS['a page of a proxy']), False),
                              ('redirected after it started', dict(FOREIGN['a redirect'], forward=True), True),
                              ('refused by a proxy after it started', dict(UNKNOWN_WORDS, forward=True), True),
                              ("a page like Streamline's own after it started", dict(OWN_PAGE, forward=True), True),
                              ("Streamline's code with other words after it started", dict(OWN_CODE, forward=True), True)):
        a, old, new = attempt('B' + name[0] + name.split()[1][0].upper(), ('/grab$', fault))
        check(f'start {name}: unconfirmed, the old download runs on',
              a.ok and a.data['status'] == 'unconfirmed' and a.data.get('note') and old and bool(new) == came, a)
    with no_history_after(h, 'torrent-add', 2):  # the first is the old one
        a, old, new = attempt('CHIST')
    check('started, but not found with certainty: the old one is kept and it says so',
          a.ok and a.data['status'] == 'started_old_kept' and a.data.get('note') and old and new, a)
    a, old, new = attempt('CNAMES', ('/torrents$', broken))
    check('torrent names unreadable: the old one is kept', a.ok and a.data['status'] == 'started_old_kept' and old and new, a)
    a, old, new = attempt('DWORDS', ('^DELETE ', UNKNOWN_WORDS))
    check('cancel refused in words that are not known: both are there, and it does not say that the old one was kept', a.ok and a.data['status'] == 'started_old_unknown' and old and new, a)
    a, old, new = attempt('DREF', ('^DELETE ', dict(code=403, body='{"message":"admin role required"}')))
    stopped = [x['title'] for x in queue(h) if x['status'] == 'paused']
    check('cancel refused: both run and it says so', not stopped and a.ok and a.data['status'] == 'started_old_kept' and old and new
          and a.data.get('download_id') == new[0], a)
    a, old, new = attempt('DLOST', ('^DELETE ', dict(code=None, forward=True)))
    check('cancel done but its answer lost: replaced', a.ok and a.data['status'] == 'replaced' and not old and new, a)
    a, old, new = attempt('DREDIR', ('^DELETE ', dict(FOREIGN['a redirect'], forward=True)))
    check('cancel done but answered with a redirect: replaced', a.ok and a.data['status'] == 'replaced' and not old and new, a)
    a, old, new = attempt('DNOPAGE', ('/pause$', FOREIGN["a proxy's 404"]))
    check("a proxy's 404 to the stop: both run, not called gone", a.ok and a.data['status'] == 'started_old_kept' and old and new, a)
    a, old, new = attempt('DGONE', ('^DELETE ', dict(code=404, body='{"message":"ent: download_record not found"}', forward=True)))
    check('another call cancelled the old one: not called replaced', a.ok and a.data['status'] == 'started_old_gone' and not old and new, a)
    a, old, new = attempt('DDROP', ('^DELETE ', gone))
    check('cancel never arrived: not called replaced', a.ok and a.data['status'] == 'started_old_unknown' and old and new, a)
    a, old, new = attempt('DSTOP', ('/pause$', broken))
    check('the old one cannot be stopped: both run and it says so', a.ok and a.data['status'] == 'started_old_kept' and old and new, a)
    d, args, title = setup('DOWN')
    adds = h.fakes.adds
    h.fakes.client_down = True
    a = call(h, 'replace_download', args, 'admin')
    h.fakes.client_down = False
    check('download client down: nothing is started', a.failed and says(a, 'nothing was changed') and h.fakes.adds == adds, a)
    adds = h.fakes.adds
    d, args, title = setup('LATE')
    h.fakes.torrents[d['torrent_hash']]['percentDone'] = 1
    a = call(h, 'replace_download', args, 'admin')
    check('the old download has finished: NOT_REPLACEABLE and nothing is started',
          a.failed and a.text.startswith('NOT_REPLACEABLE') and h.fakes.adds == adds + 1, a)
    h.fakes.torrents[d['torrent_hash']]['percentDone'] = .1

    # Television: an episode can be replaced, a season pack cannot.
    sid = ensure_series(h, 81189)
    show = 'Breaking Bad S02E07 1080p BluRay x264-'

    def tv(where, title, files):
        pick = offer(h, 'search_series_releases', where, h.fakes.release(title, 10**9, files))[title]['id']
        a = call(h, 'start_series_download', {'choice_id': pick, 'confirm': True})
        assert a.ok and a.data.get('download_id'), a
        return a.data['download_id']
    one = tv({'series_id': sid, 'season': 2, 'episode': 7}, show + 'OLD', None)
    big = [('Breaking.Bad.S02E07.1080p.mkv', LIMIT + 1)]
    a = alternatives(h, one, h.fakes.release(show + 'NEW', 10**9), h.fakes.release(show + 'BIG', 10**9, big))
    got = {r['title']: r['id'] for r in a.data.get('releases', [])}
    check('alternatives of an episode', a.ok and set(got) == {show + 'NEW', show + 'BIG'}, a)
    a = call(h, 'replace_download', {'id': one, 'choice_id': got.get(show + 'BIG'), 'confirm': True}, 'admin')
    check('a release over 10 GB inside is refused before the start', a.failed and one in ids(h), a)
    a = call(h, 'replace_download', {'id': one, 'choice_id': got.get(show + 'NEW'), 'confirm': True}, 'admin')
    now = {q['id']: q for q in fresh_queue(h)}
    episode = next(e for s in series(h, 81189)['seasons'] if s['number'] == 2 for e in s['episodes'] if e['number'] == 7)
    check('an episode is replaced and is still downloading', a.ok and a.data['status'] == 'replaced' and one not in now
          and now[a.data['download_id']]['episode']['episode'] == 7 and episode['status'] == 'downloading', (a, episode))
    pack_title = 'Breaking Bad S03 1080p BluRay x264-PACK'
    with h.core_db() as db:  # what it is for is not told, so a new Streamline leaves can_replace out, as an old one always does
        db.execute('update download_records set scope=null where id=?', (a.data['download_id'],))
    fresh_queue(h)
    a = alternatives(h, a.data['download_id'])
    check('a kind of download that cannot be replaced: refused, by Streamline or for want of its scope', a.failed and a.text.startswith('NOT_REPLACEABLE')
          and says(a, 'Streamline does not let' if h.new else 'does not say whether'), a)
    whole = tv({'series_id': sid, 'season': 3}, pack_title, pack('Breaking Bad', 3, 10**8, 6))
    a = alternatives(h, whole, h.fakes.release(pack_title + '2', 10**9))
    check('alternatives of a season pack: shown without ids, not replaceable, with the reason',
          a.ok and a.data['replaceable'] is False and says(a, 'NOT_REPLACEABLE') and 'id' not in a.data['releases'][0], a)
    adds = h.fakes.adds
    a = call(h, 'replace_download', {'id': whole, 'choice_id': 'x' * 26, 'confirm': True}, 'admin')
    check('replacing a season pack: NOT_REPLACEABLE, nothing changed',
          a.failed and a.text.startswith('NOT_REPLACEABLE') and h.fakes.adds == adds and whole in ids(h), a)


@scenario
def host_faults(h, _):
    """Whatever single host answer breaks, a reading tool reports an error or gives the unbroken answer."""
    mid, sid = ensure_movie(h, 157336), ensure_series(h, 81189)
    pack_title = 'Breaking Bad S02 1080p BluRay x264-F'
    rows = [h.fakes.release('Interstellar 2014 1080p BluRay x264-F', 10**9), h.fakes.release(pack_title, 10**9)]
    h.fakes.releases = rows
    tools = {'search_movie_titles': {'query': 'interstellar'}, 'search_movie_releases': {'movie_id': mid},
             'download_queue': {}, 'search_series_titles': {'query': 'breaking'}, 'get_series_details': {'tvdb_id': 81189},
             'search_series_releases': {'series_id': sid, 'season': 2}}
    faults = {'500': dict(code=500), '503 HTML': dict(code=503, body=f'<h1>{RAW}</h1>', ctype='text/html'),
              'cut JSON': dict(code=200, body='[{"title":"' + RAW), '200 HTML': dict(
                  code=200, body=f'<html>{RAW}</html>', ctype='text/html'),
              'empty body': dict(code=200, body=''), '{}': dict(code=200, body='{}'), 'null': dict(code=200, body='null'),
              'a dropped connection': dict(code=None)}

    def plain(data):
        # The name above a list of releases may be missing.
        data = {k: v for k, v in data.items() if 'releases' not in data or k not in ('title', 'year', 'poster_url')}
        return re.sub(r'"(id|refreshed_at)": "[^"]*"', '', json.dumps(data, sort_keys=True))
    for tool, args in tools.items():
        mark = len(h.proxy.log)
        clean = call(h, tool, args)
        assert clean.ok, clean
        paths = list(dict.fromkeys(e['method'] + ' ' + e['path'].split('?')[0] for e in h.proxy.since(mark)))
        bad = []
        for path in paths:
            for name, reply in faults.items():
                with h.proxy.fault('^' + re.escape(path) + r'(\?|$)', **reply):
                    a = call(h, tool, args)
                if not (a.failed and a.text or a.ok and plain(a.data) == plain(clean.data) or a.ok and says(a, 'partial')):
                    bad.append(f'{path} -> {name}: {a}')
        check(f'{tool}: each broken host answer is an error ({len(paths)} calls x {len(faults)} faults)',
              paths and not bad, f'{len(bad)} wrong; ' + ' | '.join(b[:300] for b in bad[:3]))
    texts = {}
    for code in (401, 403, 404, 409, 422, 429, 502):
        with h.proxy.fault('/search$', code=code):
            texts[code] = call(h, 'search_movie_releases', {'movie_id': mid})
    check('host statuses become short tool errors', all(a.failed and 0 < len(a.text) < 400 for a in texts.values()), texts)
    check('and tell the causes apart', len({texts[c].text for c in (401, 403, 404, 429, 502)}) == 5,
          {c: a.text for c, a in texts.items()})


@scenario
def trusted_network(_, hosts):
    h = hosts['trusted']
    code, _b = h.rest('GET', '/movies', key=None)
    check('control: this host lets a keyless loopback request in', code == 200, code)
    body = {'jsonrpc': '2.0', 'id': 1, 'method': 'tools/call',
            'params': {'name': 'add_movie_to_library', 'arguments': {'tmdb_id': 603, 'confirm': True}}}
    codes = [post(h, b, headers)[0] for headers in ({}, {'X-API-Key': ''}, {'Authorization': 'Bearer '})
             for b in (body, {'jsonrpc': '2.0', 'id': 1, 'method': 'tools/list'})]
    check('trusted_networks with loopback: a keyless MCP call is still 401', codes == [401] * 6, codes)
    check('and no request went to the host', not h.proxy.log, h.proxy.log)
    codes = [post(h, b, {'X-API-Key': 'sl_wrong'})[0] for b in ({'jsonrpc': '2.0', 'id': 1, 'method': 'tools/list'},)]
    code, text, _x = post(h, body, {'X-API-Key': 'sl_wrong'})
    check('a wrong key is not let in as the trusted role', codes == [401] and '"monitored"' not in text
          and h.rest('GET', '/movies', key=None)[1]['items'] == [], (codes, code, text))
    code, _b = h.rest('PUT', '/users/1/extensions/mcp/cards/mcp', {'values': {'allow_changes': True}}, key=None)
    check('as the guide warns: with trusted_role admin the trusted network can set the switch', code == 204, code)


@scenario
def api_setting(_, hosts):
    for name in ('api missing', 'api malformed'):
        h = hosts[name]
        if not h.ready:
            check(f'{name}: the extension does not start and the log says why', re.search(r'\bapi\b', h.log()), h.log()[-400:])
            continue
        code, text, _x = post(h, {'jsonrpc': '2.0', 'id': 1, 'method': 'initialize', 'params': {
            'protocolVersion': '2025-06-18', 'capabilities': {}, 'clientInfo': {'name': 's', 'version': '1'}}},
            {'X-API-Key': 'sl_some_key'})
        check(f'{name}: a clear error', '"result"' not in text and re.search(r'\bapi\b', text), (code, text))


# --- sign-in ------------------------------------------------------------------------------------------------------

def bearer(h, token, method='ping', params=None):
    """(HTTP status, body, WWW-Authenticate) of one call with an access token."""
    code, text, head = post(h, {'jsonrpc': '2.0', 'id': 1, 'method': method, 'params': params or {}}, {'Authorization': 'Bearer ' + token})
    return code, json.loads(text) if text else None, head.get('WWW-Authenticate') or ''


def use(h, token, tool, args=None):
    code, body, _ = bearer(h, token, 'tools/call', {'name': tool, 'arguments': args or {}})
    return Answer(code, body)


def alive(h, token):
    code, _, challenge = bearer(h, token)
    assert code == 200 or code == 401 and 'error="invalid_token"' in challenge, (code, challenge)
    return code == 200


def grants(h, t):
    """How many connections this token still belongs to."""
    with h.store_db() as db:
        return db.execute('select count(*) from oauth_tokens where hash = ?', (hashlib.sha256(t['refresh_token'].encode()).hexdigest(),)).fetchone()[0]


def pointer(h):
    return f'resource_metadata="{h.url}/extensions/mcp/.well-known/oauth-protected-resource"'


@scenario
def oauth_discovery(_, hosts):
    h = hosts['oauth']
    address = h.url + '/extensions/mcp'
    resource, server, trace = discover(address)
    check('a client that follows the specification finds both documents', resource and server, trace)
    root = [code for url, code in trace if '/extensions/mcp/.well-known/' not in url]
    check('control: unmodified Streamline redirects the root addresses to its login page, hence the proxy rule', root == [302, 302], trace)
    check('resource, issuer and every endpoint are below the address the person enters', resource['resource'] == address == server['issuer']
          and resource['authorization_servers'] == [address] and all(v.startswith(address + '/') for k, v in server.items() if k.endswith('_endpoint')), server)
    check('the metadata says what ChatGPT and Claude look for', server['client_id_metadata_document_supported'] is True
          and server['token_endpoint_auth_methods_supported'] == ['none'] and server['authorization_response_iss_parameter_supported'] is True)
    check('registration is off by default: not announced, and not there', 'registration_endpoint' not in server
          and request(h.http, 'POST', address + '/register', {'redirect_uris': [BACK]})[0] == 404)
    for method in ('POST', 'GET', 'DELETE'):
        code, _t, head = request(h.http, method, address, b'{}' if method == 'POST' else None)
        check(f'{method} without a credential: 401 with the pointer', code == 401 and pointer(h) in head.get('WWW-Authenticate', ''), (code, str(head)))
    code, body, challenge = bearer(h, 'slat_unknown', 'tools/call', {'name': 'download_queue', 'arguments': {}})
    inside = body['result'].get('_meta', {}).get('mcp/www_authenticate', [''])[0]
    check('a tool call with a dead token: 401, and the pointer also in the result, as ChatGPT wants it', code == 401 and body['result']['isError']
          and all(x in inside and x in challenge for x in (pointer(h), 'error="invalid_token"', 'error_description="')), body)
    for key in ('member', 'admin_read'):
        check(f'an API key works beside sign-in ({key})', call(h, 'download_queue', key=key).ok)
    code, _t, head = post(h, {'jsonrpc': '2.0', 'id': 1, 'method': 'ping'}, {'X-API-Key': 'sl_wrong'})
    check('a wrong API key: 401 with the pointer', code == 401 and pointer(h) in head.get('WWW-Authenticate', ''), str(head))
    tools = rpc(h, 'member', 'tools/list')[1]['result']['tools']
    check('each tool says which scope it needs, in both places', len(tools) == 16 and all(
        t['securitySchemes'] == t['_meta']['securitySchemes'] == [{'type': 'oauth2', 'scopes': [READ if t['name'] in READ_TOOLS else WRITE]}] for t in tools), tools)
    check('without sign-in no tool mentions it', not any('securitySchemes' in t for t in rpc(hosts['main'], 'member', 'tools/list')[1]['result']['tools']))
    for path in ('/.well-known/openid-configuration', '/token', '/register', '/account/'):
        code, _t, _h = request(hosts['main'].sessions['member'], 'POST' if path in ('/token', '/register') else 'GET', hosts['main'].url + '/extensions/mcp' + path)
        check(f'without sign-in there is no {path}', code == 404, code)
    p = hosts['public']
    code, _t, head = request(p.http, 'POST', p.url + '/extensions/mcp', b'{}', {'Host': 'evil.test', 'X-Forwarded-Host': 'evil.test'})
    check("a public_url with a final slash: a clean https address, whatever the request's Host says",
          'resource_metadata="https://media.example/extensions/mcp/.well-known/oauth-protected-resource"' in head.get('WWW-Authenticate', ''), str(head))
    for name, why in (('no public_url', 'public_url'), ('public_url http', 'https')):
        x = hosts[name]
        check(f'{name}: the extension does not start and the log says why', not x.ready and re.search(why, x.log()), x.log()[-500:])


@scenario
def oauth_consent(_, hosts):
    h = hosts['oauth']
    s = SignIn(h)
    code, _t, head = request(h.http, 'GET', s.url)
    check('not signed in: Streamline asks for its own sign-in and comes back', code == 302 and '/login?next=' in head['Location'], str(head))
    s.open()
    page = s.page
    check('the consent page shows the whole return address', s.code == 200 and f'<code id="address">{BACK}</code>' in page, page)
    check('a name is shown as text, without markup or marks that turn the direction', '&lt;b&gt;client' in page and '<b>client' not in page and '\u202e' not in page, page)
    check('it says what the connection may do, and offers reading only', all(x in page for x in (
        'start, pause, resume, cancel and replace downloads', 'Allow reading only', 'Read only', 'Full access', 'Account settings, API keys', 'program on this computer'))
        and 'id="off"' not in page, page)
    check('no form and no script', '<form' not in page and '<script' not in page)
    assert h.allow('member', False)[0] == 204
    check('with changes switched off it says so', 'id="off"' in SignIn(h, session=s.session).open().page)
    assert h.allow('member', True)[0] == 204
    page = SignIn(h, session=s.session, scope=READ).open().page
    check('a client that asks for reading only is offered no more', 'id="read"' in page and 'id="allow"' not in page, page)
    other = h.login('admin@example.test')
    check("another person's session cannot use the link", s.press('allow', other) == 400, s.page)
    code, text, _x = request(h.http, 'GET', s.url, None, {'X-API-Key': h.keys['member']})
    check('an API key cannot stand in for the browser session', code in (302, 403) and 'id="allow"' not in text, (code, text))
    s = SignIn(h, session=s.session).open()
    link = s.link('allow')
    check('allow leads to the key step', s.press('allow') == 302 and s.location.startswith(s.address + '/key/'), s.location)
    check('the link works once', get(link, s.session)[0] == 400)
    ticket = s.location
    check("the key step opens the browser's sign-in window", s.paste(None) == 401 and s.challenge.startswith('Basic '), s.challenge)
    check('a wrong key and the key of another account are refused', [s.paste('nope'), s.paste(h.keys['admin'])] == [401, 401])
    with h.proxy.fault('/auth/me$'):
        check('Streamline not answering is not called a wrong key', s.paste(h.keys['member']) == 503)
    check('the right key brings the person back with code, state and iss', s.paste(h.keys['member']) == 302 and s.location.startswith(BACK + '?')
          and s.answer()['state'] == s.state and s.answer()['iss'] == s.address and s.answer()['code'], s.location)
    s.location = ticket
    check('and the key step is over', s.paste(h.keys['member']) == 400)
    s = SignIn(h, session=s.session).open()
    s.press('allow')
    codes = [s.paste('nope') for _ in range(7)]
    check('five wrong keys end it', codes[:5] == [401] * 5 and codes[5:] == [400, 400], codes)
    s = SignIn(h, session=s.session).open()
    check('refuse goes back with access_denied and iss', s.press('refuse') == 302 and s.answer() == {'error': 'access_denied', 'state': s.state, 'iss': s.address}, s.location)
    for name, change in (('an address the client did not register', {'back': 'http://127.0.0.1:9/other'}),
                         ('an address it registered on a foreign host', {'back': 'https://evil.test/cb'}),
                         ('a foreign path on chatgpt.com', {'client': CHATGPT[0], 'back': 'https://chatgpt.com/any?next=https://evil.test'}),
                         ('a document that names another client', {'client': 'https://client.test/liar.json'}),
                         ('a document that is too large', {'client': 'https://client.test/big.json'}),
                         ('a document that is not there', {'client': 'https://client.test/none.json'}),
                         ('a client on a host that is not listed', {'client': 'https://unlisted.test/c.json'}),
                         ("Streamline's own address as a client", {'client': f'https://127.0.0.1:{h.proxy.port}/api/v1/auth/me'}),
                         ('an unknown client', {'client': 'client-x'})):
        s = SignIn(h, session=s.session, **change).open()
        check(f'refused without going anywhere: {name}', s.code == 400 and not s.location, (s.code, s.location))
    for name, change, error in (('no S256', {'code_challenge_method': 'plain'}, 'invalid_request'), ('a foreign resource', {'resource': 'https://other.test/mcp'}, 'invalid_target'),
                                ('no code asked', {'response_type': 'token'}, 'unsupported_response_type')):
        s = SignIn(h, session=s.session, **change).open()
        check(f'sent back with an error: {name}', s.code == 302 and s.location.startswith(BACK + '?') and s.answer()['error'] == error and s.answer()['iss'] == s.address, s.location)
    s = SignIn(h, session=s.session, client=CODE[0], back='HTTP://localhost:3118/callback').open()
    check('an address with another spelling of http is refused, so the warning about a program on this computer cannot be avoided', s.code == 400 and 'id="allow"' not in s.page, s.page)
    check('and the usual spelling has the warning', 'program on this computer' in SignIn(h, session=s.session, client=CODE[0], back='http://localhost:3118/callback').open().page)
    s = [SignIn(h, session=s.session, state='x' * n).open().code for n in (4096, 4097, 100_000)]
    check('a state over 4 KB is refused, not stored', s == [200, 400, 400], s)
    s = SignIn(h)
    for name, (client, back) in (('ChatGPT', CHATGPT), ('Claude', CLAUDE), ('Claude Code on any port', (CODE[0], 'http://localhost:3118/callback'))):
        t = SignIn(h, session=s.session, client=client, back=back).tokens()
        check(f'{name}: the published client document and callback work', alive(h, t['access_token']), t)
    x = hosts['oauth trusted']
    code, text, _x = request(x.http, 'GET', x.url + '/extensions/mcp/account/authorize?client_id=' + CLIENT)
    check('a trusted network without an account cannot connect anything', code == 403 and 'without an account' in text, (code, text))


@scenario
def oauth_tokens(_, hosts):
    h = hosts['oauth']
    s = SignIn(h).open()
    s.press('allow')
    s.paste(h.keys['member'])
    bad = [s.exchange(**c) for c in ({'code_verifier': 'x' * 43}, {'client_id': 'other'}, {'redirect_uri': BACK + '/x'}, {'code': 'x'})]
    check('a code needs its verifier, client and address', all(c == 400 and t['error'] == 'invalid_grant' for c, t in bad), bad)
    code, t = s.exchange()
    check('and is exchanged with them', code == 200 and t['token_type'] == 'Bearer' and t['expires_in'] == 900 and t['scope'] == f'{READ} {WRITE}', (code, t))
    check('the access token works on the MCP address', alive(h, t['access_token']))
    code = post(h, {'jsonrpc': '2.0', 'id': 1, 'method': 'ping'}, {'Authorization': 'Bearer ' + t['access_token'], 'X-API-Key': h.keys['admin']})[0]
    check('a token beside an API key is refused, and the connection stays', code == 401 and alive(h, t['access_token']), code)
    check('a second use of the code ends the connection', s.exchange()[0] == 400 and not alive(h, t['access_token']) and s.refresh(t['refresh_token'])[0] == 400)

    session = s.session
    s = SignIn(h, session=session)
    t = s.tokens()
    with h.store_db() as db:
        db.execute("update oauth_tokens set expires_ms = 1 where kind = 'code'")
    code, late = s.exchange()
    check('a used code after its minute is refused, and the connection goes on', code == 400 and late['error'] == 'invalid_grant' and alive(h, t['access_token']), (code, late))
    code, new = s.refresh(t['refresh_token'])
    check('refresh gives new tokens', code == 200 and new['refresh_token'] != t['refresh_token'] and new['access_token'] != t['access_token'] and alive(h, new['access_token']), new)
    check('a call under way with the token before is not cut off', alive(h, t['access_token']))
    code, again = s.refresh(t['refresh_token'])
    check('the answer was lost and the client asks again: the very same tokens, and they work', code == 200
          and (again['access_token'], again['refresh_token']) == (new['access_token'], new['refresh_token']) and alive(h, new['access_token']), again)
    check('a refresh by another client is refused and ends nothing', s.refresh(new['refresh_token'], client_id='other')[0] == 400 and alive(h, new['access_token']))
    for n in (2, 4, 8):
        gate = threading.Barrier(n)

        def go(_):
            gate.wait()
            return s.refresh(new['refresh_token'])
        with ThreadPoolExecutor(n) as pool:
            out = list(pool.map(go, range(n)))
        same = {(x[1].get('access_token'), x[1].get('refresh_token')) for x in out}
        check(f'{n} refreshes at once: one and the same pair for all, and it works', [x[0] for x in out] == [200] * n and len(same) == 1
              and alive(h, out[0][1]['access_token']), out)
        new = out[0][1]
    code, last = s.refresh(new['refresh_token'])
    check('one refresh after another within a minute works', code == 200 and alive(h, last['access_token']), code)
    code, _x = s.refresh(new['refresh_token'])
    check('a lost answer in the middle of that too', code == 200 and alive(h, last['access_token']), code)
    thief = SignIn(h, session=session)
    r0 = thief.tokens()['refresh_token']
    r2 = thief.refresh(thief.refresh(r0)[1]['refresh_token'])[1]
    check('a thief refreshes twice at once, the owner comes with the old token within the minute: the connection ends for both',
          r2.get('refresh_token') and thief.refresh(r0)[0] == 400 and not alive(h, r2['access_token']) and thief.refresh(r2['refresh_token'])[0] == 400, r2)
    with h.store_db() as db:
        db.execute('update oauth_tokens set used_ms = used_ms - 61000 where used_ms > 0')
    check('a used token a minute later is theft: refused', s.refresh(new['refresh_token'])[0] == 400)
    check('and the whole connection ends, for the thief and for the owner', not alive(h, last['access_token']) and s.refresh(last['refresh_token'])[0] == 400)

    s = SignIn(h, session=session)
    t = s.tokens()
    _c, new = s.refresh(t['refresh_token'])
    with h.store_db() as db:
        left = [r[0] - time.time() * 1000 for r in db.execute("select expires_ms from oauth_tokens where kind='access' order by expires_ms")]
        check('the access token before lasts a minute more, the new one 15', len(left) >= 2 and 0 < min(left) <= 60_000 and 800_000 < max(left) <= 900_000, left)
        db.execute("update oauth_tokens set expires_ms = 1 where kind = 'access'")
    check('an expired access token is refused with the pointer, and the refresh still works', not alive(h, new['access_token']) and s.refresh(new['refresh_token'])[0] == 200)

    for name, end in (('the refresh token', 'refresh_token'), ('the access token', 'access_token')):
        t = s.tokens()
        code = form(s.address + '/revoke', token=t[end], client_id='other')[0]
        check(f'another client cannot revoke {name}', code == 400 and alive(h, t['access_token']), code)
        code = form(s.address + '/revoke', token=t[end], client_id=CLIENT)[0]
        check(f'revoking {name} ends the connection', code == 200 and not alive(h, t['access_token']) and s.refresh(t['refresh_token'])[0] == 400, code)
    check('revoking an unknown token is fine', form(s.address + '/revoke', token='x')[0] == 200)

    keep, t = s.tokens(), s.tokens(choice='read')
    code, page, _x = get(s.address + '/account/', session)
    check('the page lists the connections with what they may do', page.count('>Disconnect<') >= 2 and 'reading only' in page and 'reading and changes' in page, page)
    links = re.findall(r'href="([^"]+/disconnect/[^"]+)"', page)
    check("another person's session cannot use the link", get(links[-1], h.login('admin@example.test'))[0] == 400 and alive(h, t['access_token']))
    code = get(links[-1], session)[0]
    check('Disconnect ends that connection at once, and only that', code == 302 and not alive(h, t['access_token']) and alive(h, keep['access_token']), code)
    page = get(s.address + '/account/', h.login('admin@example.test'))[1]
    check("nobody sees another person's connections", '>Disconnect<' not in page, page)

    origin = {'Origin': h.url}
    made = json.loads(request(session, 'POST', h.url + '/api/v1/auth/me/api-keys', {'name': 'gone soon', 'scope': 'full'}, origin)[1])
    h.keys['gone'] = made['raw_token']
    t = s.tokens('gone')
    rows = json.loads(request(session, 'GET', h.url + '/api/v1/auth/me/api-keys', None, {'Sec-Fetch-Site': 'same-origin'})[1])
    kid = next(k['id'] for k in rows if k['name'] == 'gone soon')
    with h.proxy.fault('/auth/me$'):
        code = bearer(h, t['access_token'])[0]
        code2 = s.refresh(t['refresh_token'])[0]
    check('Streamline not answering ends nothing', code == 502 and code2 == 503 and alive(h, t['access_token']), (code, code2))
    assert request(session, 'DELETE', h.url + f'/api/v1/auth/me/api-keys/{kid}', None, origin)[0] == 204
    codes = [alive(h, t['access_token']), s.refresh(t['refresh_token'])[0], s.refresh(t['refresh_token'])[0]]
    check('deleting the key in Streamline: no call works from then on, and a refresh is told to come again', codes == [False, 503, 503], codes)
    with h.store_db() as db:
        db.execute('update oauth_grants set refused_ms = refused_ms - 61000 where refused_ms > 0')
    check('refused again a minute later, the connection ends', s.refresh(t['refresh_token'])[0] == 400 and grants(h, t) == 0)
    t = s.tokens()
    with h.core_db() as db:
        db.execute('alter table api_keys rename to api_keys_away')
    try:
        code, refused = bearer(h, t['access_token'])[0], s.refresh(t['refresh_token'])[0]
        rest = h.rest('GET', '/auth/me')[0]
    finally:
        with h.core_db() as db:
            db.execute('alter table api_keys_away rename to api_keys')
    check('control: Streamline calls every key invalid while it cannot read its keys', rest == 401, rest)
    check('that ends no connection', (code, refused) == (401, 503) and alive(h, t['access_token']), (code, refused))
    with h.store_db() as db:
        db.execute('update oauth_grants set refused_ms = refused_ms - 61000 where refused_ms > 0')
    code, t = s.refresh(t['refresh_token'])
    with h.store_db() as db:
        left = db.execute('select count(*) from oauth_grants where refused_ms > 0').fetchone()[0]
    check('and an accepted key wipes the refusal away', code == 200 and left == 0, (code, left))
    with h.store_db() as db:
        db.execute('update oauth_tokens set expires_ms = 1')
    s.tokens()
    with h.store_db() as db:
        n = [db.execute(f'select count(*) from {t}').fetchone()[0] for t in ('oauth_grants', 'oauth_tokens')]
    check('what has expired is deleted', n == [1, 3], n)


@scenario
def oauth_rights(_, hosts):
    h = hosts['oauth']
    member = SignIn(h).tokens()['access_token']
    a = use(h, member, 'add_movie_to_library', {'tmdb_id': 603, 'confirm': True})
    check('a connection acts as its person: a member adds a movie', a.ok, a)
    a = use(h, member, 'control_download', {'id': begin(h, 'RIGHTS')['id'], 'action': 'pause'})
    check('and is refused what the role does not allow', a.failed and says(a, 'role'), a)
    low = SignIn(h, 'request_only').tokens('request_only')['access_token']
    a = use(h, low, 'add_movie_to_library', {'tmdb_id': 949, 'confirm': True})
    check('a request-only account stays request-only', a.failed and says(a, 'role'), a)

    def names(token, h=h):
        return sorted(t['name'] for t in bearer(h, token, 'tools/list')[1]['result']['tools'])
    t = SignIn(h, 'admin').tokens('admin', 'read')
    check('reading only: the scope says so and only the reading tools are listed', t['scope'] == READ and names(t['access_token']) == READ_TOOLS, t)
    mark = len(h.proxy.log)
    got = {tool: use(h, t['access_token'], tool, args) for tool, args in WRITE_CALLS.items()}
    sent = [e['path'] for e in h.proxy.since(mark) if e['path'] != '/api/v1/auth/me']
    check('each writing tool is refused, although the key is a full one, with no request to the host',
          not sent and all(a.failed and a.text.startswith('WRITES_OFF: ') and says(a, 'read only: disconnect it') for a in got.values()), (sent, got))
    meta = got['cancel_download'].body['result']['_meta']
    check('and the answer asks for the missing scope', meta['streamline/off'] == ['connection'] and 'error="insufficient_scope"' in meta['mcp/www_authenticate'][0]
          and pointer(h) in meta['mcp/www_authenticate'][0], meta)
    a = use(h, t['access_token'], 'download_queue')
    check('reading works', a.ok and a.body['result']['_meta'] == {'streamline/off': ['connection'], 'streamline/jellyfin': False, 'streamline/control': True}, a)
    check('a read-only connection stays one after a refresh', SignIn(h, 'admin').refresh(t['refresh_token'])[1].get('scope') == READ)
    t = SignIn(h, 'admin').tokens('admin_read')
    a = use(h, t['access_token'], 'add_movie_to_library', {'tmdb_id': 949, 'confirm': True})
    check('a read-only key can be pasted: Streamline refuses changes', a.failed and says(a, 'read-only'), a)

    everything = sorted([*TOOLS, *OWN_TOOLS])
    check('a connection for changes lists all tools', names(member) == everything)
    assert h.allow('member', False)[0] == 204
    a = use(h, member, 'add_movie_to_library', {'tmdb_id': 949, 'confirm': True})
    check("the user's switch applies to connections at once", names(member) == READ_TOOLS and a.failed and says(a, 'administrator can turn on')
          and a.body['result']['_meta']['streamline/off'] == ['account'], a)
    assert h.allow('member', True)[0] == 204
    x = hosts['public']
    s = SignIn(x)
    s.address = 'https://media.example/extensions/mcp'
    s.url = s.url.replace(U.quote(x.url + '/extensions/mcp', safe=''), U.quote(s.address, safe=''))
    s.open()
    _c, _t, head = get(s.link('allow').replace('https://media.example', x.url), s.session)
    s.location = head['Location'].replace('https://media.example', x.url)
    s.paste(x.keys['member'])
    s.address = x.url + '/extensions/mcp'
    code, t = s.exchange(resource='https://media.example/extensions/mcp')
    check('behind an https address the whole sign-in works too', code == 200 and alive(x, t['access_token']), (code, t))
    a = use(x, t['access_token'], 'add_movie_to_library', {'tmdb_id': 603, 'confirm': True})
    check("the server's switch applies to connections", a.failed and says(a, 'writes: true') and names(t['access_token'], x) == READ_TOOLS, a)


@scenario
def oauth_race(_, hosts):
    """Sign-ins and refreshes while others make the extension clean its tables all the time."""
    h, stop, noise = hosts['oauth'], threading.Event(), []
    admin, member = h.login('admin@example.test'), h.login('member@example.test')

    def busy():
        while not stop.is_set():
            noise.append(SignIn(h, session=admin).open().code)
    threads = [threading.Thread(target=busy) for _ in range(4)]
    [t.start() for t in threads]
    out, tokens = [], []
    try:
        for _ in range(60):
            try:
                s = SignIn(h, session=member)
                t = s.tokens()
                code, t = s.refresh(t['refresh_token'])
                out.append(code if code != 200 else 200 if alive(h, t['access_token']) else 401)
                tokens.append(t)
            except AssertionError as e:
                out.append(str(e)[:120])
    finally:
        stop.set()
        [t.join() for t in threads]
    check(f'60 sign-ins with {len(noise)} cleanings beside them: none fails', out == [200] * 60 and set(noise) == {200} and len(noise) > 60, ([x for x in out if x != 200], set(noise)))
    check('and all of them are still connected', all(alive(h, t['access_token']) for t in tokens))


@scenario
def oauth_registration(_, hosts):
    h = hosts['registration']
    address = h.url + '/extensions/mcp'
    server = discover(address)[1]
    check('registration switched on is announced', server.get('registration_endpoint') == address + '/register', server)

    def register(body):
        code, text, _x = request(h.http, 'POST', address + '/register', body)
        return code, json.loads(text)
    code, first = register({'client_name': 'Local tool', 'redirect_uris': [BACK]})
    check('a client registers', code == 201 and first['client_id'] and first['token_endpoint_auth_method'] == 'none', first)
    check('and signs in', alive(h, SignIn(h, client=first['client_id']).tokens()['access_token']))
    s = SignIn(h, client=first['client_id']).open()
    check('the page says that its name proves nothing', 'registered itself' in s.page, s.page)
    for back in ('https://evil.test/cb', 'https://chatgpt.com/any/path?next=https://evil.test/x', 'https://claude.ai/api/mcp/auth_callback/x', 'https://claude.com/x',
                 'http://192.168.1.5/cb', 'http://127.0.0.1.evil.test/cb', 'http://x@127.0.0.1/cb', 'https://chatgpt.com/connector/oauth/../../x', 'javascript:alert(1)'):
        check(f'not registrable: {back}', register({'redirect_uris': [back]})[0] == 400)
    for back in (GATE + '/', GATE + '?x=1', GATE.replace('https:', 'http:'), GATE.replace('gate.', 'a.gate.'), GATE.replace('.test/', '.test.evil.test/')):
        check(f'not registrable beside the address of the settings: {back}', register({'redirect_uris': [back]})[0] == 400)
    for back in (CHATGPT[1], 'https://chatgpt.com/connector/oauth/abc_123-X', CLAUDE[1], GATE):
        check(f'registrable: {back}', register({'redirect_uris': [back]})[0] == 201)
    for name, body in (('no address', {}), ('six addresses', {'redirect_uris': [BACK] * 6}), ('over 4 KB', {'redirect_uris': [BACK], 'client_name': 'x' * 5000}), ('a list', [])):
        check(f'refused: {name}', register(body)[0] == 400)
    waiting, lately, opened = (register({'client_name': n, 'redirect_uris': [BACK]})[1] for n in ('waiting', 'lately', 'opened'))
    gone = SignIn(h, client=lately['client_id']).tokens()
    before = len(h.store_bytes())
    with ThreadPoolExecutor(8) as pool:
        codes = list(pool.map(lambda i: register({'client_name': f'flood {i}', 'redirect_uris': [BACK]})[0], range(230)))
    check('230 registrations at once: a few pass, the rest are told to wait', codes.count(201) <= 20 and set(codes) == {201, 429}, {c: codes.count(c) for c in set(codes)})
    check('the store hardly grows', len(h.store_bytes()) - before < 300_000, len(h.store_bytes()) - before)
    check('a client registered before the flood still works', alive(h, SignIn(h, client=waiting['client_id']).tokens()['access_token']))
    with h.store_db() as db:
        old = int((time.time() - 3600) * 1000)
        db.execute('update oauth_clients set created_ms = ?, used_ms = ?', (old, old))
        clone_rows(db, 'oauth_clients', f"id='{waiting['client_id']}'", 200 - db.execute('select count(*) from oauth_clients').fetchone()[0], lambda i: {'id': f'filler-{i}'})
    check('a full table refuses newcomers rather than push out an hour-old client', register({'redirect_uris': [BACK]})[0] == 429)
    with h.store_db() as db:
        db.execute("update oauth_clients set created_ms = created_ms - 90000000, used_ms = used_ms - 90000000")
    mine, asked = SignIn(h, client=lately['client_id']), SignIn(h, client=opened['client_id']).open()
    form(address + '/revoke', token=gone['refresh_token'], client_id=lately['client_id'])
    code, _n = register({'redirect_uris': [BACK]})
    with h.store_db() as db:
        left = {r[0] for r in db.execute('select id from oauth_clients')}
    check('registered long ago, but disconnected or asked for a moment ago: they stay', {lately['client_id'], opened['client_id']} <= left and mine.open().code == asked.code == 200, len(left))
    check('clients unused for a day make room, connected ones stay', code == 201 and {waiting['client_id'], first['client_id']} <= left and not any('filler' in x for x in left), (code, len(left)))


@scenario
def oauth_held_key(_, hosts):
    """An administrator keeps the member's key in a file."""
    h = hosts['held']
    name = f"key-{h.uid('member')}"
    s = SignIn(h).open()
    check('the page says that nothing has to be pasted', 'nothing to paste' in s.page, s.page)
    check('a key that does not work stops the sign-in', s.press('allow') == 502 and not s.location, s.page)
    (h.dir / name).write_text(h.keys['member'] + '\n')
    h.restart()
    s = SignIn(h)
    t = s.tokens()
    check('no key is asked for, and the connection works', use(h, t['access_token'], 'add_movie_to_library', {'tmdb_id': 603, 'confirm': True}).ok)
    with h.store_db() as db:
        check('nothing of the key is copied into the database', {r[0] for r in db.execute('select sealed from oauth_tokens')} == {''})
    code, text, _x = request(h.http, 'GET', s.url, None, {'X-API-Key': h.keys['member']})
    check('an API key, which may be read-only, cannot get at the held one', code in (302, 403) and 'id="allow"' not in text, (code, text))
    (h.dir / name).write_text(h.keys['admin'])
    h.restart()
    a = use(h, t['access_token'], 'control_download', {'id': 1, 'action': 'pause'})
    check("the file now holds an administrator's key: the member's connection does not get it", a.code == 401 and not says(a, 'not found'), a)
    s = SignIn(h).open()
    check('and no new connection is made with it', s.press('allow') == 502, s.page)


@scenario
def oauth_moved(_, hosts):
    """An administrator changes public_url, and later sets it back."""
    h = hosts['moved']
    s, config = SignIn(h), h.dir / 'c.yaml'
    t, first = s.tokens(), config.read_text()
    assert f'"{h.url}"' in first, first

    def at(url):
        config.write_text(first.replace(f'"{h.url}"', f'"{url}"'))
        h.restart()
    other = h.url.replace('127.0.0.1', 'localhost')
    at(other)
    code = bearer(h, t['access_token'])[0]
    code2, page, _h = get(h.url + '/extensions/mcp/account/', h.login('member@example.test'))
    check('under another public_url a connection does not work, and the page lists none', code == 401 and code2 == 200 and 'No assistant is connected' in page, (code, page))
    at(h.url)
    check('what the page did not list stays ended when the old address is back', not alive(h, t['access_token']) and s.refresh(t['refresh_token'])[0] == 400)


@scenario
def oauth_cards(_, hosts):
    """The calls the two cards make, by a client that signed in."""
    h = hosts['oauth']
    token = SignIn(h, 'admin').tokens('admin')['access_token']
    tools = {t['name']: t for t in bearer(h, token, 'tools/list')[1]['result']['tools']}
    resources = {r['uri']: r for r in bearer(h, token, 'resources/list')[1]['result']['resources']}
    linked = {n: t['_meta']['ui']['resourceUri'] for n, t in tools.items() if 'ui' in t.get('_meta', {})}
    check('six tools link to two cards, both listed', set(linked) == {'download_queue', 'download_status', 'search_movie_titles', 'search_series_titles',
          'search_movie_releases', 'search_series_releases'} and set(linked.values()) == set(resources), linked)
    for uri in resources:
        c = bearer(h, token, 'resources/read', {'uri': uri})[1]['result']['contents'][0]
        check(f'{uri.split("/")[-1]}: a page that may load nothing but posters', c['mimeType'] == 'text/html;profile=mcp-app' and 'ui/initialize' in c['text']
              and c['_meta']['ui']['csp'] == {'connectDomains': [], 'resourceDomains': ['https://image.tmdb.org'] if 'titles' in uri else []}, str(c)[:300])
    t = 'Dune 2021 1080p WEB-DL x264-'
    h.fakes.releases = [h.fakes.release(t + n, 2 * 10**9) for n in ('ONE', 'TWO')]
    row = next(m for m in use(h, token, 'search_movie_titles', {'query': 'dune'}).data['movies'] if m['tmdb_id'] == 438631)
    check('a film outside the library has no movie_id', not row.get('movie_id'), row)
    movie_id = use(h, token, 'add_movie_to_library', {'tmdb_id': 438631, 'confirm': True}).data['movie_id']
    found = use(h, token, 'search_movie_releases', {'movie_id': movie_id}).data['releases']
    a = use(h, token, 'start_movie_download', {'choice_id': found[0]['id'], 'confirm': True})
    check('added, searched and started', a.ok and a.data['download_id'], a)
    id = a.data['download_id']
    a = use(h, token, 'start_movie_download', {'choice_id': found[0]['id'], 'confirm': True})
    check('a second press starts nothing', a.failed and says(a, 'already used'), a)
    states = []
    for action in ('pause', 'resume'):
        assert use(h, token, 'control_download', {'id': id, 'action': action}).ok
        time.sleep(2.1)
        states.append(next(q['status'] for q in use(h, token, 'download_queue').data['items'] if q['id'] == id))
    check('paused and resumed', states == ['paused', 'downloading'], states)
    other = use(h, token, 'download_alternatives', {'id': id}).data
    a = use(h, token, 'replace_download', {'id': id, 'choice_id': other['releases'][0]['id'], 'confirm': True})
    check('replaced', a.ok and a.data['status'] == 'replaced' and a.data['download_id'], a)
    new = a.data['download_id']
    a = use(h, token, 'cancel_download', {'id': new, 'confirm': True})
    check('cancelled', a.ok and (a.data['id'], a.data['status'], a.data['client_removal']) == (new, 'cancelled', 'not_confirmed'), a)
    time.sleep(2.1)  # the host serves one queue snapshot for two seconds
    a = use(h, token, 'download_status', {'download_id': new})
    check('and gone', a.failed and says(a, 'not found'), a)


@scenario
def playback(_, hosts):
    """From the search to a source that Jellyfin can play, with each step told apart from the next."""
    h = hosts['jellyfin']
    j, folder = h.jellyfin, f'{h.dir}/movies'
    ask = lambda key='member', **args: call(h, 'get_playback_status', args, key)  # noqa: E731
    steps = lambda a: tuple(a.data.get(k) for k in ('status', 'reason', 'downloaded', 'imported', 'in_jellyfin', 'playable_source'))  # noqa: E731
    found = call(h, 'search_movie_titles', {'query': 'interstellar'}).data['movies'][0]
    mid = call(h, 'add_movie_to_library', {'tmdb_id': found['tmdb_id'], 'confirm': True}).data['movie_id']
    a = ask(movie_id=mid)
    check('added only: not downloaded, and Jellyfin is not asked', steps(a) == ('not_ready', 'not_downloaded', 'no', 'no', 'not_checked', 'not_checked') and not j.log, a)
    title = 'Interstellar 2014 1080p WEB-DL x264-PLAY'
    pick = offer(h, 'search_movie_releases', {'movie_id': mid}, h.fakes.release(title, 10**9))[title]['id']
    id = call(h, 'start_movie_download', {'choice_id': pick, 'confirm': True}).data['download_id']
    fresh_queue(h)
    a = ask(movie_id=mid)
    check('downloading', steps(a)[:4] == ('not_ready', 'downloading', 'no', 'no'), a)
    for t in h.fakes.torrents.values():
        t.update(percentDone=1, leftUntilDone=0)
    fresh_queue(h)
    a = ask(movie_id=mid)
    check('downloaded is not imported', steps(a)[:4] == ('not_ready', 'importing', 'yes', 'no'), a)
    old = ('not_ready', 'download_or_import_failed', 'unknown', 'no')  # Streamline 4.2.0 does not tell the two apart
    for path, want in (('/x', ('not_ready', 'import_failed', 'yes', 'no') if h.new else old), ('', ('not_ready', 'download_failed', 'unknown', 'no') if h.new else old)):
        with h.core_db() as db:  # as Streamline leaves it when it gives up; without a path the download never ended
            db.execute("update download_records set status='failed', save_path=?, failure_reason=? where id=?", (path, f'import: {RAW}', id))
        fresh_queue(h)
        a = ask(movie_id=mid)
        check(f'a failed one is not "never downloaded": {want[1]}', steps(a)[:4] == want, a)
    with h.proxy.fault('GET /api/v1/activity/history'):
        a = ask(movie_id=mid)
    check('and with the history unreadable it is not known', steps(a)[:4] == ('unknown', 'history_unreadable', 'unknown', 'no'), a)
    file = f'{folder}/Interstellar (2014)/film.mkv'
    h.own_file('movie_media_files', mid, file)
    with h.core_db() as db:
        db.execute("update download_records set status='completed', imported_at='2026-12-25 12:00:00+00:00' where id=?", (id,))
    fresh_queue(h)
    # A library of several pages with films of the same title; the filter by ID that Jellyfin ignores would hide nothing.
    j.items = [{'Id': f'f{i}', 'Name': 'Interstellar', 'Type': 'Movie', 'ProviderIds': {'Tmdb': str(9_000_000 + i)}} for i in range(1200)]
    a = ask(movie_id=mid)
    check('imported is not known to Jellyfin, whatever has the same title', steps(a) == ('not_ready', 'not_in_jellyfin', 'yes', 'yes', 'no', 'no'), a)
    mine = {'Id': 'aa11', 'Name': 'Another name', 'Type': 'Movie', 'ProviderIds': {'Tmdb': str(found['tmdb_id'])}, 'MediaSources': []}
    j.items.append(mine)
    a = ask(movie_id=mid)
    check('known to Jellyfin is not a playable source', steps(a) == ('not_ready', 'no_source', 'yes', 'yes', 'yes', 'no'), a)
    mine['MediaSources'] = [j.source('s1', '/media/films/Interstellar (2014)/old.mkv')]
    a = ask(movie_id=mid)
    check('another file is not this one', steps(a) == ('unknown', 'other_file', 'yes', 'yes', 'yes', 'unknown'), a)
    mine['MediaSources'].append(j.source('s2', '/media/films/Interstellar (2014)/film.mkv'))
    for key in ('member', 'admin_read', 'request_only'):
        a = ask(key, movie_id=mid)
        check(f'the registered file as a source is ready, for {key}', steps(a) == ('ready', 'server_ready', 'yes', 'yes', 'yes', 'yes') and says(a, 'does not prove'), a)
    j.mode = 'down'
    a = ask(movie_id=mid)
    check('Jellyfin down is unknown, not absent', steps(a) == ('unknown', 'jellyfin_unanswered', 'yes', 'yes', 'unknown', 'unknown'), a)
    j.mode = 'ok'
    real = j.KEY
    j.KEY = 'changed'
    a = ask(movie_id=mid)
    check('a refused key is unknown', steps(a)[:2] == ('unknown', 'jellyfin_refused'), a)
    j.KEY = real

    sid = ensure_series(h, 269613)
    episode = next(e['id'] for s in h.rest('GET', f'/series/{sid}')[1]['seasons'] if s['number'] == 1 for e in s['episodes'] if e['number'] == 2)
    h.own_file('episode_media_files', episode, f'{h.dir}/series/Fargo/S01E02.mkv')
    j.items += [{'Id': 'show', 'Type': 'Series', 'ProviderIds': {'Tvdb': '269613'}},
                {'Id': 'e1', 'Type': 'Episode', 'SeriesId': 'show', 'ParentIndexNumber': 1, 'IndexNumber': 1, 'MediaSources': [j.source('s3', '/x')]}]
    a = ask(series_id=sid, season=1, episode=2)
    check('an episode that Jellyfin does not list', steps(a) == ('not_ready', 'not_in_jellyfin', 'yes', 'yes', 'no', 'no'), a)
    j.items.append({'Id': 'e2', 'Type': 'Episode', 'SeriesId': 'show', 'ParentIndexNumber': 1, 'IndexNumber': 2, 'MediaSources': [j.source('s4', f'{h.dir}/series/Fargo/S01E02.mkv')]})
    a = ask(series_id=sid, season=1, episode=2)
    check('an episode is ready', steps(a)[0] == 'ready' and a.data['episode'] == 2, a)
    a = ask(series_id=sid, season=1, episode=3)
    check('its neighbour is not', steps(a)[:2] == ('not_ready', 'not_downloaded'), a)
    a = ask(movie_id=999999)
    check('an unknown movie is an error', a.failed and says(a, 'could not read the movie'), a)

    # Somebody presses Stop, twice in a row, while Jellyfin is slow.
    def marks():
        with h.store_db() as db:
            return db.execute('select count(*) from jellyfin_checks').fetchone()[0]

    def older(seconds):
        with h.store_db() as db:
            db.execute('update jellyfin_checks set started_ms = started_ms - ?', (seconds * 1000,))
    def walk_away():
        """Asks a Jellyfin that does not answer, and hangs up."""
        asked, j.mode = len(j.log), 'silent'
        body = json.dumps({'jsonrpc': '2.0', 'id': 1, 'method': 'tools/call', 'params': {'name': 'get_playback_status', 'arguments': {'movie_id': mid}}})
        with socket.create_connection(('127.0.0.1', h.port)) as caller:
            caller.sendall(f'POST /extensions/mcp/ HTTP/1.1\r\nHost: x\r\nX-API-Key: {h.keys["member"]}\r\nContent-Type: application/json\r\nContent-Length: {len(body)}\r\n\r\n{body}'.encode())
            until = time.time() + 20
            while len(j.log) == asked and time.time() < until:
                time.sleep(.05)
        time.sleep(1)
        j.mode = 'ok'
        older(10)

    walk_away()
    left, a = marks(), ask(movie_id=mid)
    check('one call that its client left does not stop the checks', left == 1 and steps(a)[0] == 'ready' and marks() == 0, (left, a))
    walk_away()
    walk_away()
    asked = len(j.log)
    a = ask(movie_id=mid)
    check('two in a row stop those of this account', steps(a)[:2] == ('unknown', 'jellyfin_waiting') and len(j.log) == asked, a)
    a = ask('admin', movie_id=mid)
    check('but not those of another, whose answer frees all', steps(a)[0] == 'ready' and marks() == 0 and steps(ask(movie_id=mid))[0] == 'ready', a)

    j.mode = 'silent'
    began, asked = time.time(), len(j.log)
    a = call(h, 'download_status', {'download_id': id})
    check('a silent Jellyfin does not touch download_status, which names the title and leaves the check to the other tool', a.ok and time.time() - began < 5 and len(j.log) == asked
          and a.data['status'] == 'completed' and a.data['jellyfin'] == 'unknown' and a.data['movie_id'] == mid and a.data['playback']['reason'] == 'not_asked', a)
    for n in ('first', 'second'):
        began = time.time()
        a = ask(movie_id=mid)
        check(f'NOTE a silent Jellyfin costs an account two calls, which Streamline ends after 30 seconds: the {n}', a.code == 500 and 25 < time.time() - began < 40, (a, time.time() - began))
    began, asked = time.time(), len(j.log)
    a = ask(movie_id=mid)
    check('the next ones leave it alone and say so at once', steps(a)[:2] == ('unknown', 'jellyfin_waiting') and time.time() - began < 5 and len(j.log) == asked, (a, time.time() - began))
    j.mode = 'ok'
    older(300)
    a = ask(movie_id=mid)
    check('and after the pause it is asked again', steps(a)[0] == 'ready' and marks() == 0, (a, marks()))
    check('Jellyfin was only read', {m for m, _ in j.log} == {'GET'}, j.log[-5:])
    paths = [folder, '/media/films', f'{h.dir}/series', f'127.0.0.1:{j.port}']
    check('no path and no address of Jellyfin in any answer', not any(p in x for p in paths for x in answers))


@scenario
def playback_off(h, hosts):
    mid = ensure_movie(h, 157336)
    a = call(h, 'get_playback_status', {'movie_id': mid})
    check('without a Jellyfin the tool says so and how to switch it on', a.ok and a.data['status'] == 'not_configured' and says(a, 'secret_files') and a.data['in_jellyfin'] == 'not_checked', a)
    a = call(hosts['defaults'], 'get_playback_status', {'movie_id': 1}, 'admin')
    check('and works with changes switched off', a.failed and says(a, 'could not read the movie'), a)
    for name, why in (('jellyfin host', 'must also be in the entry'), ('jellyfin key', 'needs a Jellyfin API key')):
        check(f'{name}: the extension does not start, and the log says why', not hosts[name].ready and why in hosts[name].log(), hosts[name].log()[-500:])


@scenario
def readme(_, hosts):
    """The example with everything works as printed, and has all that the smaller ones have."""
    if not check('the guide has an entry with everything', WHOLE and len(GUIDE) == 4, len(GUIDE)):
        return
    h = hosts['readme']
    for i, block in enumerate(b for b in GUIDE if b != WHOLE):
        parts = {p for p in re.findall(r'"[^"]+"|[\w-]+:', block.replace('add writes: true to allow changes', ''))}
        check(f'nothing of the smaller example {i + 1} is missing in it', parts and not [p for p in parts if p not in WHOLE], [p for p in parts if p not in WHOLE])
    if not check('it starts as printed', h.ready, h.log()[-800:]):
        return
    h.make_keys()
    a = call(h, 'get_playback_status', {'movie_id': ensure_movie(h, 157336)}, 'admin')
    check('with the check in Jellyfin', a.ok and a.data['reason'] == 'not_downloaded', a)
    check('changes and signing in', a.body['result']['_meta'] == {'streamline/off': ['account'], 'streamline/jellyfin': True, 'streamline/control': True}
          and get(h.url + '/extensions/mcp/.well-known/oauth-protected-resource')[0] == 200, a)


@scenario
def leaks(h, hosts):
    """Runs last: everything every scenario above was answered, logged or stored."""
    asked = [{a.lower(): b for a, b in e['headers'].items()} for x in hosts.values() for e in x.proxy.log]
    check(f'all {len(asked)} host calls carried X-API-Key and no Authorization',
          asked and all(a.get('x-api-key', '').strip() and 'authorization' not in a for a in asked))
    places = {'an answer': '\n'.join(answers), 'the server log': '\n'.join(x.log() for x in hosts.values()),
              'the extension store': b''.join(x.store_bytes() for x in hosts.values()).decode('latin-1')}
    keys = [k for x in hosts.values() for k in getattr(x, 'keys', {}).values()]
    tokens = [t for a in answers for t in re.findall(r'sl[ar]t_[A-Za-z0-9_-]{43}', a)] + issued
    for where in ('the server log', 'the extension store') if tokens else ():
        check(f'none of {len(tokens)} codes, access and refresh tokens appears in {where}', not any(t in places[where] for t in tokens))
    secrets = {'an API key': keys, 'the indexer key': [INDEXER_SECRET], "Jellyfin's key": [Jellyfin.KEY],
               'a raw host error body': [RAW], 'a sealed download handle': ['slr1.']}
    for where, text in places.items():
        for what, needles in secrets.items():
            found = any(n in text for n in needles)
            if where == 'the extension store' and what == 'a sealed download handle':
                print(f'NOTE  a sealed handle is {"" if found else "not "}in the extension store: openspec/specs/storage-and-privacy has the choice '
                      'keep the release as the host returned it, so this is not judged')
                continue
            check(f'{what} never appears in {where}', text and not found)
    check('no server crashed or logged a panic', all(x.process.poll() is None for x in hosts.values())
          and 'panic' not in places['the server log'])


def main():
    wasm = os.environ.get('STAND_WASM')
    if not wasm:
        wasm = HERE.parent / 'mcp.wasm'
        sources = [p for p in (HERE.parent / 'guest').iterdir() if not p.name.endswith('_test.go')]
        if not wasm.is_file() or wasm.stat().st_mtime < max(p.stat().st_mtime for p in sources):
            sys.exit('stand: mcp.wasm is missing or older than guest/: run ./build.sh or set STAND_WASM')
    if not Path(wasm).is_file():
        sys.exit(f'stand: no extension module at {wasm}')
    if not Path(SERVER).is_file():
        sys.exit(f'stand: no server binary at {SERVER}\n  python3 -I {HERE}/build-server.py <streamline checkout> <binary>'
                 '\n  then set STAND_SERVER')
    chosen = [s for s in scenarios if s.__name__ in sys.argv[1:]] or scenarios
    if unknown := set(sys.argv[1:]) - {s.__name__ for s in scenarios}:
        sys.exit(f'stand: no such scenario: {", ".join(sorted(unknown))}')
    began, root, hosts = time.time(), tempfile.mkdtemp(prefix='stand-', dir=os.environ.get('STAND_TMP')), {}
    signs_in = {'more': {'writes': True, 'oauth': True, 'public_url': 'URL'}, 'https': serve(Documents),
                'hosts': ['client.test:443', 'chatgpt.com:443', 'claude.ai:443']}
    try:
        kinds = {
                'main': {}, 'trusted': {'auth': 'mode: trusted-network\n  trusted_networks: ["127.0.0.0/8"]\n  trusted_role: admin'},
                'api missing': {'api': None}, 'api malformed': {'api': 'http://not a host/'}, 'defaults': {'more': {}},
                'writes text': {'more': {'writes': 'yes'}}, 'unknown setting': {'more': {'write': True}},
                'limit': {'more': {'writes': True, 'max_release_gb': 25}}, 'limit zero': {'more': {'max_release_gb': 0}}, 'limit text': {'more': {'max_release_gb': '25'}},
                'limit fraction': {'more': {'max_release_gb': 12.5}}, 'limit above': {'more': {'max_release_gb': 1001}},
                'oauth': signs_in, 'registration': {'more': {**signs_in['more'], 'oauth_registration': True, 'oauth_callbacks': [GATE]}},
                'held': {**signs_in, 'secret_files': ['key-2']}, 'public': {**signs_in, 'more': {'oauth': True, 'public_url': 'https://media.example/'}},
                'oauth trusted': {**signs_in, 'auth': 'mode: trusted-network\n  trusted_networks: ["127.0.0.0/8"]\n  trusted_role: admin'},
                'moved': signs_in,
                'builtin': {'builtin': True}, 'magnet': {'builtin': True, 'more': {'writes': True, 'magnet_links': True}},
                'magnet elsewhere': {'more': {'writes': True, 'magnet_links': True}}, 'jellyfin': {'jellyfin': True}, 'jellyfin host': {'more': {'jellyfin': '127.0.0.1:1'}, 'secret_files': ['jellyfin']},
                **({'readme': {'jellyfin': True, 'secret_files': ['key-1'], 'entry': WHOLE}} if WHOLE else {}),
                'jellyfin key': {'more': {'jellyfin': '127.0.0.1:1'}, 'hosts': ['127.0.0.1:1']},
                'no public_url': {'more': {'oauth': True}}, 'public_url http': {'more': {'oauth': True, 'public_url': 'http://media.example'}}}
        # Not all at once: each compiles the module, and a small machine would need minutes for the first answer.
        group = max(2, os.cpu_count() or 2)
        for first in range(0, len(kinds), group):
            names = list(kinds)[first:first + group]
            for name in names:
                hosts[name] = Host(root, name.replace(' ', '-'), str(SERVER), Path(wasm).resolve(), **kinds[name])
            with ThreadPoolExecutor(group) as pool:
                for name, ready in zip(names, pool.map(Host.wait, [hosts[n] for n in names])):
                    hosts[name].ready = ready
        for name in ('main', 'trusted', 'defaults', 'oauth', 'registration', 'held', 'public', 'moved', 'oauth trusted', 'jellyfin', 'limit', 'builtin', 'magnet', 'magnet elsewhere'):
            if not hosts[name].ready:
                sys.exit(f'stand: the extension did not start in the "{name}" server:\n{hosts[name].log()[-2000:]}')
        for name in ('main', 'defaults', 'oauth', 'registration', 'held', 'public', 'moved', 'jellyfin', 'limit', 'builtin', 'magnet', 'magnet elsewhere'):
            hosts[name].make_keys()
        # Told by the server's own description, not in the way the extension finds it out.
        code, api = hosts['main'].rest('GET', '/openapi.yaml')
        assert code == 200 and '\n  /activity/queue:' in api, api[:200]
        Host.new = 'can_replace:' in api
        print('NOTE  this Streamline', 'tells can_replace, retryable and the blocked releases' if Host.new else 'is of the kind up to 4.2.0: no can_replace, no retryable, no list of blocked releases')
        for who in hosts['main'].sessions if chosen != [writes_default] else ():
            for name in ('main', 'oauth', 'registration', 'held', 'public', 'moved', 'jellyfin', 'limit', 'builtin', 'magnet', 'magnet elsewhere'):
                assert hosts[name].allow(who, True)[0] == 204
        for s in chosen:
            print(f'\n== {s.__name__}', flush=True)
            try:
                s(hosts['main'], hosts)
            except Exception as e:  # one broken scenario must not hide the others, nor pass
                line = e.__traceback__
                while line.tb_next:
                    line = line.tb_next
                check(f'{s.__name__} ran to its end', False, f'{type(e).__name__} at line {line.tb_lineno}: {e}')
    finally:
        for host in hosts.values():
            host.stop()
        if os.environ.get('STAND_KEEP'):
            print('kept:', root)
        else:
            shutil.rmtree(root, ignore_errors=True)
    failed = [n for n, ok in results if not ok]
    print(f'\n{len(results) - len(failed)} passed, {len(failed)} failed in {time.time() - began:.0f}s')
    for n in failed:
        print('  FAIL', n)
    sys.exit(bool(failed) or not results)


if __name__ == '__main__':
    main()
