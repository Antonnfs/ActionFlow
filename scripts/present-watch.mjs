// Prints the API calls of the live presentation in colour: a local reverse
// proxy in front of it. Started by scripts/present-watch.sh. Demo only: it
// shows full request and response bodies, which the service itself never logs.
import http from 'node:http';

const target = new URL(process.env.TARGET ?? 'http://presentation:8080');
const port = Number(process.env.PORT ?? 8080);
const publicUrl = process.env.PUBLIC_URL ?? `http://localhost:${port}`;
const isFull = process.env.FULL === '1';

const paint = (code) => (text) => `\x1b[${code}m${text}\x1b[0m`;
const [bold, dim, cyan, green, yellow, red] = [1, 2, 36, 32, 33, 31].map(paint);
const badge = { ok: paint('1;30;42'), warn: paint('1;30;43'), fail: paint('1;37;41') };

const shownRequestHeaders = ['x-workspace-id', 'idempotency-key', 'if-match'];
const shownResponseHeaders = ['location', 'etag', 'idempotent-replayed'];

// Long IDs hide the interesting part; FULL=1 keeps them.
const shorten = (text) => (isFull ? text : text.replace(/([0-9a-f]{8})-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/gi, '$1…'));

// Request data is untrusted: control characters must not reach the terminal.
const clean = (text) => text.replace(/[\x00-\x08\x0b-\x1f\x7f-\x9f]/g, '?');

const explain = (method, status, headers) => {
  if (headers['idempotent-replayed']) return ['ok', 'SAME ANSWER, NO DUPLICATE'];
  const texts = {
    200: ['ok', method === 'GET' ? 'FOUND' : 'CHANGED'],
    201: ['ok', 'SAVED'],
    204: ['ok', 'DELETED'],
    400: ['fail', 'NOT READABLE'],
    401: ['fail', 'NO COMPANY GIVEN'],
    404: ['fail', 'NOT FOUND'],
    409: ['fail', method === 'POST' ? 'KEY USED FOR ANOTHER ACTION' : 'STATUS MOVE NOT ALLOWED'],
    412: ['warn', 'SOMEONE ELSE WAS FIRST'],
    422: ['fail', 'BREAKS A RULE'],
    428: ['fail', 'VERSION MISSING'],
  };
  return texts[status] ?? (status < 400 ? ['ok', 'OK'] : ['fail', 'FAILED']);
};

const formatBody = (buffer, colour) => {
  const text = buffer.toString('utf8');
  if (!text) return '';
  let shown = text;
  try {
    shown = JSON.stringify(JSON.parse(text), null, 2);
  } catch { /* shown exactly as sent, e.g. broken JSON on the last slide */ }
  return shorten(clean(shown)).split('\n')
    .map((line) => `    ${line.replace(/^(\s*)("[^"]+")(:)/, (_, space, key, colon) => `${space}${colour(key)}${colon}`)}\n`)
    .join('');
};

const formatHeaders = (headers, names) => names
  .filter((name) => headers[name] !== undefined)
  .map((name) => `    ${dim(`${name}:`)} ${shorten(clean(String(headers[name])))}\n`)
  .join('');

const print = ({ method, url, headers }, requestBody, answer, responseBody, ms) => {
  const status = answer.statusCode;
  const path = shorten(clean(url));
  const time = new Date().toLocaleTimeString('en-GB');

  // The page re-reads lists after each change; one quiet line is enough.
  if (method === 'GET' && status === 200 && /^\/(v1\/tasks|demo\/events)\?/.test(url)) {
    let count = '?';
    try {
      count = JSON.parse(responseBody).items.length;
    } catch { /* keep the question mark */ }
    console.log(dim(`${time}  GET ${path}  200, ${count === 1 ? '1 item' : `${count} items`}`));
    return;
  }

  const [tone, meaning] = explain(method, status, answer.headers);
  const colour = { ok: green, warn: yellow, fail: red }[tone];
  // One write per call, so parallel calls never mix their lines.
  process.stdout.write([
    `\n${dim('─'.repeat(72))}\n`,
    `${dim(time)}  ${bold(cyan(`▶ ${method}`))} ${bold(path)}\n`,
    formatHeaders(headers, shownRequestHeaders),
    formatBody(requestBody, cyan),
    `\n          ${bold(colour(`◀ ${status}`))}  ${badge[tone](` ${meaning} `)}  ${dim(`${ms} ms`)}\n`,
    formatHeaders(answer.headers, shownResponseHeaders),
    formatBody(responseBody, colour),
  ].join(''));
};

const readAll = async (stream) => Buffer.concat(await Array.fromAsync(stream));

const server = http.createServer(async (request, response) => {
  try {
    const requestBody = await readAll(request);
    const startedAt = performance.now();
    const answer = await new Promise((resolve, reject) => {
      http.request({
        host: target.hostname,
        port: target.port || 80,
        method: request.method,
        path: request.url,
        // Uncompressed, so that bodies can be shown.
        headers: { ...request.headers, host: target.host, 'accept-encoding': 'identity' },
      }, resolve).on('error', reject).end(requestBody);
    });
    const responseBody = await readAll(answer);
    const ms = Math.max(1, Math.round(performance.now() - startedAt));
    response.writeHead(answer.statusCode, answer.headers).end(responseBody);

    if (/^\/(v1\/|demo\/events)/.test(request.url)) print(request, requestBody, answer, responseBody, ms);
  } catch (error) {
    console.error(red(`${request.method} ${clean(request.url)}: ${error.code ?? error.message}`));
    if (!response.headersSent) response.writeHead(502, { 'Content-Type': 'text/plain' });
    response.end('The presentation did not answer.');
  }
});

server.listen(port, () => {
  console.log(`${bold('Watching the presentation.')} Open ${bold(cyan(publicUrl))} and use the slides there.`);
  console.log(dim('Ctrl+C stops watching. The presentation itself keeps running.'));
});
