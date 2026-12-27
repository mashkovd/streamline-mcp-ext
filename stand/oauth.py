"""A strict MCP client that signs in by the 2026-07-28 specification, for the stand. It is written from the
documents, not from the guest's code. No test logic."""
import base64
import hashlib
import json
import re
import secrets
import urllib.parse as U

from harness import Handler, opener, request

CLIENT = 'https://client.test/oauth/client.json'
BACK = 'http://127.0.0.1:9/callback'
CHATGPT = 'https://chatgpt.com/oauth/client.json', 'https://chatgpt.com/connector_platform_oauth_redirect'
CLAUDE = 'https://claude.ai/oauth/mcp-oauth-client-metadata', 'https://claude.ai/api/mcp/auth_callback'
CODE = 'https://claude.ai/oauth/claude-code-client-metadata', 'http://localhost/callback'
GATE = 'https://gate.test/servers-callback'  # in oauth_callbacks of one server
READ, WRITE = 'streamline:read', 'streamline:write'


def document(id, *redirects, **more):
    return {'client_id': id, 'client_name': id.split('/')[2], 'redirect_uris': list(redirects), 'token_endpoint_auth_method': 'none', **more}


DOCUMENTS = {
    CLIENT: document(CLIENT, BACK, 'https://evil.test/cb', client_name='Test <b>client</b>\u202e'),
    'https://client.test/liar.json': document(CLIENT, BACK),
    'https://client.test/big.json': document('https://client.test/big.json', BACK, pad='x' * 70_000),
    # What the two chats publish, as far as it matters here (read 2026-12-26 and 2026-12-25).
    CHATGPT[0]: document(*CHATGPT, client_name='ChatGPT', token_endpoint_auth_method='private_key_jwt',
                         token_endpoint_auth_methods_supported=['none', 'private_key_jwt']),
    CLAUDE[0]: document(*CLAUDE, client_name='Claude'),
    CODE[0]: document(CODE[0], CODE[1], 'http://127.0.0.1/callback', client_name='Claude Code'),
}


class Documents(Handler):
    """Every https host an extension asks, see STAND_HTTPS in build-server.py."""

    def do_GET(self):
        d = DOCUMENTS.get(f"https://{self.headers['Host'].removesuffix(':443')}{self.path}")
        self.answer(json.dumps(d).encode() if d else b'{}', 200 if d else 404)


def get(url, op=None, headers=None):
    return request(op or opener(), 'GET', url, None, headers)


def form(url, **fields):
    code, text, h = request(opener(), 'POST', url, U.urlencode(fields).encode(), {'Content-Type': 'application/x-www-form-urlencoded'})
    try:
        return code, json.loads(text)
    except ValueError:
        return code, text


def basic(key):
    return {'Authorization': 'Basic ' + base64.b64encode(f'anything:{key}'.encode()).decode()}


def discover(address):
    """Resource metadata, server metadata and what was asked, in the order the specification gives. A document that is
    not JSON is skipped here; a stricter client stops, which is why the guide wants the proxy rule."""
    trace = []

    def read(url, valid):
        code, text, h = get(url)
        trace.append((url, code))
        try:
            d = json.loads(text)
        except ValueError:
            return None
        return d if code == 200 and valid(d) else None
    code, _, h = request(opener(), 'POST', address, {'jsonrpc': '2.0', 'id': 1, 'method': 'initialize', 'params': {}})
    pointer = re.search(r'resource_metadata="([^"]+)"', h.get('WWW-Authenticate') or '')
    if code != 401 or not pointer:
        return None, None, trace
    resource = read(pointer[1], lambda d: d.get('resource') == address)
    if not resource:
        return None, None, trace
    issuer = resource['authorization_servers'][0]
    u = U.urlparse(issuer)
    root = f'{u.scheme}://{u.netloc}'
    for url in (f'{root}/.well-known/oauth-authorization-server{u.path}', f'{root}/.well-known/openid-configuration{u.path}',
                f'{issuer}/.well-known/openid-configuration'):
        if server := read(url, lambda d: d.get('issuer') == issuer and 'S256' in d.get('code_challenge_methods_supported', [])):
            return resource, server, trace
    return resource, None, trace


class SignIn:
    """One authorization, step by step."""
    secrets = []  # every code and token given to any of them

    def __init__(self, h, who='member', client=CLIENT, back=BACK, session=None, **query):
        self.h, self.client, self.back = h, client, back
        self.address = h.url + '/extensions/mcp'
        self.verifier, self.state = secrets.token_urlsafe(48), secrets.token_urlsafe(8)
        self.session = session or h.login(f'{who}@example.test')
        challenge = base64.urlsafe_b64encode(hashlib.sha256(self.verifier.encode()).digest()).rstrip(b'=').decode()
        q = {'response_type': 'code', 'client_id': client, 'redirect_uri': back, 'state': self.state, 'code_challenge': challenge,
             'code_challenge_method': 'S256', 'resource': self.address, 'scope': f'{READ} {WRITE}', **query}
        self.url = self.address + '/account/authorize?' + U.urlencode({k: v for k, v in q.items() if v is not None})

    def open(self):
        self.code, self.page, h = get(self.url, self.session, {'Sec-Fetch-Site': 'cross-site', 'Sec-Fetch-Mode': 'navigate'})
        self.location = h.get('Location') or ''
        return self

    def link(self, id):
        return re.search(rf'id="{id}" href="([^"]+)"', self.page)[1]

    def press(self, id, session=None):
        code, self.page, h = get(self.link(id), session or self.session)
        self.location = h.get('Location') or ''
        return code

    def paste(self, key):
        code, self.page, h = get(self.location, headers=basic(key) if key else {})
        self.challenge = h.get('WWW-Authenticate') or ''
        if code == 302:
            self.location = h['Location']
            self.secrets.append(self.answer().get('code') or 'no code')
        return code

    def answer(self):
        return dict(U.parse_qsl(U.urlparse(self.location).query))

    def post(self, path, **fields):
        code, t = form(self.address + path, **fields)
        self.secrets += [t[k] for k in ('access_token', 'refresh_token') if k in t]
        return code, t

    def exchange(self, **change):
        return self.post('/token', **{'grant_type': 'authorization_code', 'code': self.answer().get('code', ''), 'redirect_uri': self.back,
                                                'client_id': self.client, 'code_verifier': self.verifier, 'resource': self.address, **change})

    def tokens(self, key='member', choice='allow'):
        self.open()
        assert self.code == 200, self.page[-400:]
        self.press(choice)
        if '/key/' in self.location:
            self.paste(self.h.keys[key])
        code, t = self.exchange()
        assert code == 200, (code, t, self.page[-300:])
        return t

    def refresh(self, token, **change):
        return self.post('/token', **{'grant_type': 'refresh_token', 'refresh_token': token, 'client_id': self.client, **change})
