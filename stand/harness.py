"""Fakes and a temporary Streamline for the stand. Loopback only, no test logic."""
import base64
import contextlib
import hashlib
import http.client
import http.cookiejar
import json
import os
import re
import secrets
import signal
import socket
import sqlite3
import subprocess
import threading
import time
import urllib.error
import urllib.parse
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

INDEXER_SECRET = 'INDEXERSECRETKEY'
RAW = 'RAWBODY-LEAK'  # marker in every injected host body; must never reach a caller or a log


taken = set()


def free_port():
    """Below the ports that systems give to outgoing connections: one of those could take it before the server does."""
    while True:
        port = 20000 + secrets.randbelow(10000)
        with socket.socket() as s, contextlib.suppress(OSError):
            s.bind(('127.0.0.1', port))
            if port not in taken:
                taken.add(port)
                return port


def serve(handler):
    # The host reads each torrent with a connection of its own, all at once.
    server = type('Server', (ThreadingHTTPServer,), {'request_queue_size': 128})
    srv = server(('127.0.0.1', 0), handler)
    srv.daemon_threads = True
    threading.Thread(target=srv.serve_forever, daemon=True).start()
    return srv.server_address[1]


def bencode(x):
    if isinstance(x, int):
        return b'i%de' % x
    if isinstance(x, str):
        x = x.encode()
    if isinstance(x, bytes):
        return b'%d:%s' % (len(x), x)
    if isinstance(x, dict):
        return b'd' + b''.join(bencode(k) + bencode(x[k]) for k in sorted(x)) + b'e'
    return b'l' + b''.join(map(bencode, x)) + b'e'


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def body(self):
        return self.rfile.read(int(self.headers.get('Content-Length') or 0))

    def answer(self, body, code=200, ctype='application/json'):
        with contextlib.suppress(OSError):
            self.send_response(code)
            self.send_header('Content-Type', ctype)
            self.send_header('Content-Length', str(len(body)))
            self.end_headers()
            self.wfile.write(body)


class Fakes:
    """A Prowlarr whose answer is `releases`, and a Transmission that records what it is given."""

    def __init__(self):
        self.releases, self.down = [], False
        # Transmission: client_down fails all its calls, blind only the reading of torrents, hidden that of single ones.
        self.client_down, self.blind = False, False
        self.hidden = set()  # info hashes
        self.removed = []    # (info hash, with its files)
        self.files = {}      # torrent id -> .torrent bytes
        self.known = {}      # info hash -> (name, [(path, size)])
        self.torrents = {}   # info hash -> Transmission's row
        self.adds = 0
        fakes = self

        class Prowlarr(Handler):
            def do_GET(self):
                if self.path.startswith('/api/v1/search'):
                    if fakes.down:
                        return self.answer(b'{}', 503)
                    return self.answer(json.dumps(fakes.releases).encode())
                if m := re.match(r'/dl\?id=(\d+)', self.path):
                    return self.answer(fakes.files[int(m[1])], ctype='application/x-bittorrent')
                self.answer(b'[]')

        class Transmission(Handler):
            def do_POST(self):
                q = json.loads(self.body())
                if fakes.client_down or q['method'] == 'torrent-get' and (fakes.blind or fakes.hidden & set((q.get('arguments') or {}).get('ids') or ())):
                    return self.answer(b'{}', 503)
                out = fakes.rpc(q['method'], q.get('arguments') or {})
                self.answer(json.dumps({'result': 'success', 'arguments': out}).encode())

        self.prowlarr, self.transmission = serve(Prowlarr), serve(Transmission)

    def rpc(self, method, a):
        ids = a.get('ids')
        rows = [t for h, t in list(self.torrents.items()) if not ids or h in (ids if isinstance(ids, list) else [ids])]
        if method == 'torrent-add':
            raw = base64.b64decode(a.get('metainfo') or '')
            h = hashlib.sha1(raw[raw.find(b'4:info') + 6:-1]).hexdigest()
            name, files = self.known[h]
            total = sum(s for _, s in files)
            self.adds += 1
            self.torrents[h] = {
                'hashString': h, 'id': self.adds, 'name': name, 'percentDone': .1, 'totalSize': total,
                'downloadDir': a.get('download-dir', ''), 'rateDownload': 1000, 'eta': 100, 'status': 4, 'error': 0,
                'labels': a.get('labels', []), 'sizeWhenDone': total, 'leftUntilDone': total * 9 // 10,
                'files': [{'name': p, 'length': s, 'bytesCompleted': 0} for p, s in files],
                'fileStats': [{'wanted': True, 'priority': 0, 'bytesCompleted': 0} for _ in files]}
            return {'torrent-added': {'hashString': h, 'id': self.adds, 'name': name}}
        if method == 'torrent-get':
            return {'torrents': rows}
        if method == 'torrent-remove':
            for t in rows:
                self.removed.append((t['hashString'], a.get('delete-local-data')))
                del self.torrents[t['hashString']]
        if method == 'torrent-stop':
            [t.update(status=0, rateDownload=0, eta=-1) for t in rows]
        if method.startswith('torrent-start'):
            [t.update(status=4, rateDownload=1000, eta=100) for t in rows]
        if method == 'session-get':
            return {'rpc-version': 17, 'version': '4.0.0', 'download-dir': '/'}
        if method == 'free-space':
            return {'path': '/', 'size-bytes': 10**13}
        return {}

    def release(self, title, size, files=None, seeders=9, magnet=False, content=None):
        """One search row. `size` is what the indexer advertises, `files` what the torrent holds. `content`: the bytes of its
        only file, with their real checksums, for the built-in client."""
        n = len(self.files) + 1
        files = files or [(title.replace(' ', '.') + '.mkv', max(size, 1))]
        name = files[0][0] if len(files) == 1 else title.replace(' ', '.')
        piece, total = 1 << 26, sum(s for _, s in files)
        info = {'name': name, 'piece length': piece, 'pieces': n.to_bytes(20, 'big') * -(-total // piece)}
        if content:
            piece = 1 << 16
            info = {'name': name, 'length': len(content), 'piece length': piece, 'pieces': b''.join(
                hashlib.sha1(content[i:i + piece]).digest() for i in range(0, len(content), piece))}
        elif len(files) == 1:
            info['length'] = total
        else:
            info['files'] = [{'path': [p], 'length': s} for p, s in files]
        self.files[n] = bencode({'info': info})
        self.known[hashlib.sha1(bencode(info)).hexdigest()] = (
            name, [(p if len(files) == 1 else f'{name}/{p}', s) for p, s in files])
        row = {'title': title, 'size': size, 'seeders': seeders, 'leechers': 1, 'indexer': 'fake',
               'protocol': 'torrent', 'infoUrl': f'http://tracker.invalid/{n}'}
        if seeders is None:  # this indexer gives no count
            del row['seeders']
        if magnet:
            row['magnetUrl'] = f'magnet:?xt=urn:btih:{n:040x}&dn=x'
        else:
            row['downloadUrl'] = f'http://127.0.0.1:{self.prowlarr}/dl?id={n}&apikey={INDEXER_SECRET}'
        return row


class Jellyfin:
    """Jellyfin's GET /Items as its ItemsController has it: a filter it does not know, such as one by provider ID, is
    ignored. `mode` is ok, down (503) or silent (takes the request and never answers)."""

    KEY = 'JELLYFINKEY0123456789'

    def __init__(self):
        self.items, self.log, self.mode = [], [], 'ok'
        jelly = self

        class H(Handler):
            def do_GET(self):
                url = urllib.parse.urlsplit(self.path)
                q = {k: v[0] for k, v in urllib.parse.parse_qs(url.query).items()}
                jelly.log.append((self.command, self.path))
                if jelly.mode == 'silent':
                    while jelly.mode == 'silent':
                        time.sleep(.1)
                    return
                if jelly.mode == 'down':
                    return self.answer(b'{}', 503)
                if self.headers.get('Authorization') != f'MediaBrowser Token="{jelly.KEY}"':
                    return self.answer(b'', 401)
                if url.path != '/Items':
                    return self.answer(b'', 404)
                rows = [i for i in jelly.items if ('Ids' not in q or i['Id'] in q['Ids'].split(','))
                        and ('IncludeItemTypes' not in q or i['Type'] == q['IncludeItemTypes'])
                        and ('ParentId' not in q or i.get('SeriesId') == q['ParentId'])
                        and ('ParentIndexNumber' not in q or i.get('ParentIndexNumber') == int(q['ParentIndexNumber']))]
                start, fields = int(q.get('StartIndex', 0)), q.get('Fields', '').split(',')
                page = [{k: v for k, v in i.items() if k not in ('ProviderIds', 'MediaSources') or k in fields}
                        for i in rows[start:start + int(q.get('Limit', 10**6))]]
                self.answer(json.dumps({'Items': page, 'TotalRecordCount': len(rows), 'StartIndex': start}).encode())

        self.port = serve(H)

    @staticmethod
    def source(id, path):
        return {'Id': id, 'Path': path, 'Protocol': 'File', 'Type': 'Default', 'SupportsDirectPlay': True, 'SupportsDirectStream': True, 'SupportsTranscoding': True}


class FaultProxy:
    """Stands between the extension and the host's REST API: records every request, breaks chosen ones."""

    def __init__(self, target):
        self.log, self.rules = [], []
        proxy = self

        class H(Handler):
            def handle_any(self):
                body = self.body()
                entry = {'method': self.command, 'path': self.path, 'headers': dict(self.headers.items())}
                proxy.log.append(entry)
                rule = next((r for r in list(proxy.rules)
                             if re.search(r['match'], f'{self.command} {self.path}')), None)
                if rule is None or rule['forward']:
                    c = http.client.HTTPConnection('127.0.0.1', target, timeout=60)
                    try:
                        c.request(self.command, self.path, body, {k: v for k, v in self.headers.items()
                                                                  if k.lower() not in ('connection', 'content-length')})
                        r = c.getresponse()
                        data = r.read()
                    finally:
                        c.close()
                    entry['status'] = r.status
                    if rule and rule['then']:
                        proxy.rules.remove(rule)
                        rule['then']()
                    if rule is None or rule['then']:
                        with contextlib.suppress(OSError):
                            self.send_response(r.status)
                            for k, v in r.getheaders():
                                if k.lower() not in ('transfer-encoding', 'connection', 'content-length'):
                                    self.send_header(k, v)
                            if r.status != 204:
                                self.send_header('Content-Length', str(len(data)))
                            self.end_headers()
                            self.wfile.write(data)
                        return
                entry['fault'] = True
                if rule['code'] is None:
                    self.connection.shutdown(socket.SHUT_RDWR)
                    self.close_connection = True
                else:
                    self.answer(rule['body'], rule['code'], rule['ctype'])
            do_GET = do_POST = do_PATCH = do_PUT = do_DELETE = handle_any

        self.port = serve(H)

    @contextlib.contextmanager
    def fault(self, match, code=500, body=f'{{"message":"{RAW}","code":"{RAW}"}}', ctype='application/json', forward=False, then=None):
        """Answer requests matching `METHOD /path?query` this way; code None drops the connection.
        forward=True lets the host do the work first, so only the answer is lost.
        then is called once between the work and the host's own answer, which is passed on late and unchanged."""
        rule = {'match': match, 'code': code, 'body': body.encode(), 'ctype': ctype, 'forward': forward or then, 'then': then}
        self.rules.append(rule)
        try:
            yield
        finally:
            if rule in self.rules:
                self.rules.remove(rule)

    def since(self, mark, match=''):
        return [e for e in self.log[mark:] if re.search(match, f"{e['method']} {e['path']}")]


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def opener(*extra):
    return urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect, *extra)


def request(op, method, url, body=None, headers=None):
    data = body if isinstance(body, (bytes, type(None))) else json.dumps(body).encode()
    r = urllib.request.Request(url, method=method, data=data,
                               headers={'Content-Type': 'application/json', **(headers or {})})
    try:
        with op.open(r, timeout=60) as x:
            return x.status, x.read().decode(errors='replace'), x.headers
    except urllib.error.HTTPError as e:
        return e.code, e.read().decode(errors='replace'), e.headers


class Host:
    """A temporary Streamline with the extension in it. `api`: 'proxy', None (setting absent) or a literal.
    `more`: further settings of the extension, URL in one being this server's address. `hosts`: further ones it may call.
    `builtin`: with Streamline's own download client, that talks to nobody, in place of the fake Transmission.
    `jellyfin`: with a fake Jellyfin, which sees the films under /media/films.
    `entry`: the whole text of `extensions:` instead, with the guide's example addresses and paths.
    `secret_files`: their names, each read from a file of that name. `https`: where its calls to https hosts end."""

    def __init__(self, root, name, binary, wasm, auth='mode: full', api='proxy', more=None, hosts=(), secret_files=(), https=0, jellyfin=False, builtin=False, entry=None):
        self.dir = Path(root) / name
        for d in ('downloads', 'movies', 'series'):
            (self.dir / d).mkdir(parents=True)
        self.fakes, self.port = Fakes(), free_port()
        self.proxy = FaultProxy(self.port)
        self.url = f'http://127.0.0.1:{self.port}'
        self.password = secrets.token_hex(18) + '9Qx!'
        self.http = opener()
        self.logfile = self.dir / 'server.log'
        settings = {} if api is None else {'api': f'127.0.0.1:{self.proxy.port}' if api == 'proxy' else api}
        settings.update({'writes': True} if more is None else {k: self.url if v == 'URL' else v for k, v in more.items()})
        self.binary, self.https = binary, https
        self.jellyfin = Jellyfin() if jellyfin else None
        if jellyfin:
            settings.update(jellyfin=f'127.0.0.1:{self.jellyfin.port}', jellyfin_paths=[{'from': f'{self.dir}/movies', 'to': '/media/films'}])
            hosts, secret_files = [*hosts, settings['jellyfin']], [*secret_files, 'jellyfin']
        client = f'{{name: local, client_type: transmission, host: 127.0.0.1, port: {self.fakes.transmission}, auth_method: password, username: u, password: p, enabled: true}}'
        if builtin:
            client = f'{{name: own, client_type: builtin, download_dir: "{self.dir}/downloads", listen_port: {free_port()}, disable_dht: true, bind_interface: 127.0.0.1, enabled: true}}'
        for s in secret_files:
            (self.dir / s).write_text(Jellyfin.KEY + '\n' if s == 'jellyfin' else 'not-a-key-yet')
        (self.dir / 'c.yaml').write_text(f'''data_dir: "{self.dir}"
server: {{host: 127.0.0.1, port: {self.port}}}
auth:
  {auth}
  session_secret: "{secrets.token_hex(48)}"
  seed_admin: {{email: admin@example.test, password: "{self.password}"}}
library: {{download_path: "{self.dir}/downloads", movie_path: "{self.dir}/movies", series_path: "{self.dir}/series"}}
download: {{space_check: false}}
quality_profiles: [{{name: Sandbox, preferred_resolution: 1080p, min_resolution: 720p}}]
movie_quality_default_profile: Sandbox
series_quality_default_profile: Sandbox
indexers: [{{name: fake, protocol: prowlarr, host: 127.0.0.1, port: {self.fakes.prowlarr}, api_key: {INDEXER_SECRET}, enabled: true}}]
download_clients: [{client}]
extensions:
  - name: mcp
    source: "{wasm}"
    enabled: true
    hosts: {json.dumps([f'127.0.0.1:{self.proxy.port}', *hosts])}
    secret_files: {json.dumps({s: str(self.dir / s) for s in secret_files})}
    settings: {json.dumps(settings)}
    grants: {{mounts: ["/", "/account"], views: [], services: [http]}}
''')
        if entry:
            for example, real in (('127.0.0.1:8080', f'127.0.0.1:{self.proxy.port}'), ('127.0.0.1:8096', f'127.0.0.1:{self.jellyfin.port}'), ('/data/movies', f'{self.dir}/movies'),
                                  ('/path/to/mcp.wasm', str(wasm)), ('/path/to/owner.key', str(self.dir / 'key-1')), ('/path/to/jellyfin.key', str(self.dir / 'jellyfin'))):
                assert example in entry, example
                entry = entry.replace(example, real)
            config = (self.dir / 'c.yaml').read_text()
            (self.dir / 'c.yaml').write_text(config[:config.index('extensions:\n')] + entry)
        self.start()

    def start(self):
        env = {k: v for k, v in os.environ.items() if not k.startswith(('STREAMLINE_', 'OTEL_'))}
        env['STAND_HTTPS'] = f'127.0.0.1:{self.https}'
        with open(self.logfile, 'a') as log:
            self.process = subprocess.Popen([self.binary, '--config', str(self.dir / 'c.yaml')],
                                            cwd=self.dir, env=env, stdout=log, stderr=log)

    def restart(self):
        self.stop()
        self.start()
        assert self.wait(), self.log()[-2000:]

    def wait(self):
        """True once the extension answers; False if it did not within two minutes (the server itself must be up)."""
        up, deadline = False, time.time() + 120
        while time.time() < deadline:
            if self.process.poll() is not None:
                raise RuntimeError('the server stopped:\n' + self.log()[-3000:])
            with contextlib.suppress(OSError):
                up = up or request(self.http, 'GET', self.url + '/health')[0] == 200
                if up and request(self.http, 'POST', self.url + '/extensions/mcp/', b'{}')[0] not in (302, 303, 404):
                    return True
                if up and re.search(r'extension.*(fail|refus|invalid|error)', self.log(), re.I):
                    return False
            time.sleep(.1)
        if not up:
            raise RuntimeError('the server never answered:\n' + self.log()[-3000:])
        return False

    def log(self):
        return self.logfile.read_text(errors='replace')

    def stop(self):
        if self.process.poll() is None:
            self.process.send_signal(signal.SIGTERM)
            try:
                self.process.wait(15)
            except subprocess.TimeoutExpired:
                self.process.kill()
                self.process.wait()

    def login(self, email):
        op = opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
        r = request(op, 'POST', self.url + '/auth/login', {'email': email, 'password': self.password},
                    {'Origin': self.url})
        assert r[0] == 204, f'login {email}: {r[:2]}'
        return op

    def make_keys(self):
        """admin, admin_read, member, member2 (the same member's other key), request_only."""
        origin = {'Origin': self.url}
        sessions = {'admin': self.login('admin@example.test')}
        for role in ('member', 'request_only'):
            r = request(sessions['admin'], 'POST', self.url + '/api/v1/users',
                        {'email': f'{role}@example.test', 'password': self.password, 'role': role}, origin)
            assert r[0] == 201, r[:2]
            sessions[role] = self.login(f'{role}@example.test')
        self.sessions, self.keys = sessions, {}
        for name, who, scope in (('admin', 'admin', 'full'), ('admin_read', 'admin', 'read'),
                                 ('member', 'member', 'full'), ('member2', 'member', 'full'),
                                 ('request_only', 'request_only', 'full')):
            r = request(sessions[who], 'POST', self.url + '/api/v1/auth/me/api-keys',
                        {'name': name, 'scope': scope}, origin)
            assert r[0] == 201, r[:2]
            self.keys[name] = json.loads(r[1])['raw_token']

    def uid(self, who):
        code, me, _ = request(self.sessions[who], 'GET', self.url + '/api/v1/auth/me', None, {'Origin': self.url})
        assert code == 200, me
        return json.loads(me)['id']

    def allow(self, who, on, key=None):
        """Flips a user's switch as the web UI does, or tries to with an API key."""
        op, auth = (self.http, {'X-API-Key': self.keys[key]}) if key else (self.sessions['admin'], {})
        return request(op, 'PUT', f'{self.url}/api/v1/users/{self.uid(who)}/extensions/mcp/cards/mcp',
                       {'values': {'allow_changes': on}}, {'Origin': self.url, **auth})[:2]

    def rest(self, method, path, body=None, key='admin'):
        """The host's own API, not through the extension or the proxy."""
        code, text, _ = request(self.http, method, self.url + '/api/v1' + path, body,
                                {'X-API-Key': self.keys[key]} if key else {})
        with contextlib.suppress(ValueError):
            return code, json.loads(text)
        return code, text

    @contextlib.contextmanager
    def core_db(self):
        db = sqlite3.connect(self.dir / 'streamline.db', timeout=20)
        try:
            with db:
                yield db
        finally:
            db.close()

    def own_file(self, column, owner, path):
        """Registers a file of a movie (movie_media_files) or an episode (episode_media_files), as an import does."""
        now = '2026-12-25 12:00:00+00:00'
        with self.core_db() as db:
            db.execute(f"insert into media_files (path, size, source, tag_failures, create_time, update_time, {column}) values (?, 1, 'auto', 0, ?, ?, ?)",
                       (path, now, now, owner))

    @contextlib.contextmanager
    def store_db(self):
        db = sqlite3.connect(self.dir / 'extensions/mcp/data.db', timeout=20)
        try:
            with db:
                yield db
        finally:
            db.close()

    def store_bytes(self):
        return b''.join(p.read_bytes() for p in sorted((self.dir / 'extensions').rglob('*')) if p.is_file())


def clone_rows(db, table, where, count, change):
    """Copies of one row, each altered by change(i) -> {column: value}."""
    columns = [r[1] for r in db.execute(f'pragma table_info({table})')]
    row = dict(zip(columns, db.execute(f'select * from {table} where {where}').fetchone()))
    for i in range(count):
        new = {**row, **change(i)}
        if 'id' in new and 'id' not in change(i):
            del new['id']
        db.execute(f"insert into {table} ({','.join(new)}) values ({','.join('?' * len(new))})", list(new.values()))
