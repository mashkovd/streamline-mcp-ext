// The official TypeScript SDK against the stand: node stand/client.mjs plain|404|route
// It needs @modelcontextprotocol/sdk in a node_modules folder that node finds from here (or NODE_MODULES).
import {spawn} from 'node:child_process';
import {createInterface} from 'node:readline';
import {createRequire} from 'node:module';
import {pathToFileURL} from 'node:url';
const find = createRequire((process.env.NODE_MODULES || import.meta.dirname) + '/x.js');
const load = name => import(pathToFileURL(find.resolve(name)));
const {Client} = await load('@modelcontextprotocol/sdk/client/index.js');
const {StreamableHTTPClientTransport} = await load('@modelcontextprotocol/sdk/client/streamableHttp.js');
const {UnauthorizedError} = await load('@modelcontextprotocol/sdk/client/auth.js');

const stand = spawn('python3', ['-I', import.meta.dirname + '/serve.py', process.argv[2]], {stdio: ['pipe', 'pipe', 'inherit']});
const s = await new Promise(r => createInterface(stand.stdout).once('line', l => r(JSON.parse(l))));
const CLIENT = 'https://client.test/oauth/client.json', BACK = 'http://127.0.0.1:9/callback', kept = {};
const authProvider = {
  redirectUrl: BACK, clientMetadataUrl: CLIENT,
  clientMetadata: {client_name: 'ts', redirect_uris: [BACK], token_endpoint_auth_method: 'none', grant_types: ['authorization_code', 'refresh_token'], response_types: ['code']},
  state: () => 'state', clientInformation: () => kept.client, saveClientInformation: v => { kept.client = v; }, tokens: () => kept.tokens, saveTokens: v => { kept.tokens = v; },
  saveCodeVerifier: v => { kept.verifier = v; }, codeVerifier: () => kept.verifier, redirectToAuthorization: v => { kept.url = v; }
};
const transport = () => new StreamableHTTPClientTransport(new URL(s.mcp), {authProvider});
let failed = 1;
try {
  const login = await fetch(s.url + '/auth/login', {method: 'POST', headers: {'content-type': 'application/json', origin: s.url}, body: JSON.stringify({email: 'member@example.test', password: s.password})});
  const cookie = login.headers.getSetCookie().map(c => c.split(';')[0]).join('; ');
  const first = transport();
  await new Client({name: 't', version: '1'}).connect(first).then(() => { throw new Error('connected without signing in'); }, e => { if (!(e instanceof UnauthorizedError)) throw e; });
  const get = (url, headers = {}) => fetch(url, {redirect: 'manual', headers});
  const page = await (await get(kept.url, {cookie})).text();
  const key = (await get(/id="allow" href="([^"]+)"/.exec(page)[1], {cookie})).headers.get('location');
  const back = new URL((await get(key, {authorization: 'Basic ' + Buffer.from('x:' + s.keys.member).toString('base64')})).headers.get('location'));
  await first.finishAuth(back.searchParams.get('code'), back.searchParams.get('iss') ?? undefined);
  const client = new Client({name: 't', version: '1'});
  await client.connect(transport());
  const {tools} = await client.listTools(), uri = tools.find(t => t.name === 'download_queue')._meta.ui.resourceUri;
  const card = await client.readResource({uri}), queue = await client.callTool({name: 'download_queue', arguments: {}});
  // The SDK refreshes by itself after a 401.
  const old = kept.tokens;
  kept.tokens = {...old, access_token: 'slat_expired'};
  const again = await client.callTool({name: 'search_movie_titles', arguments: {query: 'dune'}});
  if (kept.client.client_id !== CLIENT || tools.length !== 16 || !card.contents[0].text.includes('ui/initialize') || !queue.structuredContent || again.isError || kept.tokens.refresh_token === old.refresh_token) throw new Error('wrong answers');
  console.log('PASS  TypeScript SDK, ' + process.argv[2] + ': signed in, 16 tools, a card, a call, a refresh');
  failed = 0;
} catch (e) { console.log('FAIL  TypeScript SDK, ' + process.argv[2] + ':', e.name, String(e.message).slice(0, 200)); }
stand.stdin.end();
await new Promise(r => stand.on('exit', r));
process.exit(failed);
