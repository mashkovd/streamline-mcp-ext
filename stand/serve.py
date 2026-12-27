#!/usr/bin/env python3
"""Keeps one stand with sign-in up for clients that are not Python: prints a JSON line, stops when stdin closes.

    python3 -I stand/serve.py plain|404|route     (STAND_SERVER, STAND_WASM and STAND_TMP as in test.py)

plain is Streamline alone, 404 and route are it behind a front with one of the two proxy rules of the guide."""
import http.client
import json
import os
import re
import sys
import tempfile
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
sys.dont_write_bytecode = True
from harness import Handler, Host, serve  # noqa: E402
from oauth import DOCUMENTS, BACK, CLIENT, Documents, document  # noqa: E402

target, rule = [0], sys.argv[1]


class Front(Handler):
    def pass_on(self):
        path = self.path
        if rule == 'route':
            path = re.sub(r'^/\.well-known/([a-z-]+)(/extensions/mcp)$', r'\2/.well-known/\1', path)
        if rule != 'plain' and path.startswith('/.well-known/'):
            return self.answer(b'not found', 404, 'text/plain')
        c = http.client.HTTPConnection('127.0.0.1', target[0], timeout=60)
        c.request(self.command, path, self.body(), {k: v for k, v in self.headers.items() if k.lower() not in ('connection', 'content-length')})
        r = c.getresponse()
        data = r.read()
        self.send_response(r.status)
        for k, v in r.getheaders():
            if k.lower() not in ('transfer-encoding', 'connection', 'content-length'):
                self.send_header(k, v)
        if r.status != 204:
            self.send_header('Content-Length', str(len(data)))
        self.end_headers()
        self.wfile.write(data)
        c.close()
    do_GET = do_POST = do_DELETE = do_PUT = do_PATCH = do_HEAD = pass_on


url = f'http://127.0.0.1:{serve(Front)}'
DOCUMENTS[CLIENT] = document(CLIENT, BACK, 'http://127.0.0.1/callback', client_name='Test client')
with tempfile.TemporaryDirectory(prefix='stand-', dir=os.environ.get('STAND_TMP')) as tmp:
    h = Host(tmp, 'served', os.environ['STAND_SERVER'], os.environ['STAND_WASM'], hosts=['client.test:443'], https=serve(Documents), jellyfin=True,
             more={'writes': True, 'oauth': True, 'public_url': url})
    target[0] = h.port
    try:
        assert h.wait(), h.log()[-2000:]
        h.make_keys()
        for who in h.sessions:
            assert h.allow(who, True)[0] == 204
        h.fakes.releases = [h.fakes.release(f'Dune (2021) {n}', size, seeders=s) for n, size, s in (
            ('WEB-DL 1080p', 4 * 10**9, 7), ('BDRip 720p', 2 * 10**9, 90), ('BDRip 1080p x264', 8 * 10**9, 3), ('HDTV 1080p', 10**9, None))]
        print(json.dumps({'url': url, 'mcp': url + '/extensions/mcp', 'keys': h.keys, 'password': h.password, 'pid': h.process.pid}), flush=True)
        for line in sys.stdin:  # "allow <who> <0|1>": an administrator's switch; "import <movie id> <TMDB ID>": its file is there, also in Jellyfin; "release <year> <seeds> <GB>": one more of Dune; "title <name (year)>": releases of this title from now on; "torrent <n> <percent> <MB/s> <running|paused|failed>": what the client says of the n-th one
            what, one, two, *size = line.split() + ['']
            if what == 'title':
                h.fakes.releases = [h.fakes.release(line.split(None, 1)[1].strip() + ' ' + n, gb * 10**9) for n, gb in (('WEB-DL 1080p', 4), ('BDRip 720p', 2))]
            if what == 'torrent':
                t = list(h.fakes.torrents.values())[int(one) - 1]
                left, speed = int(t['totalSize'] * (100 - int(two)) / 100), int(float(size[0]) * 10**6)
                t.update(percentDone=int(two) / 100, leftUntilDone=left, rateDownload=speed, eta=left // speed if speed else -1,
                         status=4 if size[1] == 'running' else 0, error=3 if size[1] == 'failed' else 0, errorString='No data found' if size[1] == 'failed' else '')
            if what == 'release':
                h.fakes.releases.append(h.fakes.release(f'Dune ({one}) BDRip 1080p', int(size[0]) * 10**9, seeders=int(two)))
            if what == 'import':
                h.own_file('movie_media_files', int(one), f'{h.dir}/movies/{two}.mkv')
                h.jellyfin.items.append({'Id': 'aa', 'Type': 'Movie', 'ProviderIds': {'Tmdb': two}, 'MediaSources': [h.jellyfin.source('s', f'/media/films/{two}.mkv')]})
            print(json.dumps(h.allow(one, two == '1')[0] if what == 'allow' else 0), flush=True)
    finally:
        h.stop()
