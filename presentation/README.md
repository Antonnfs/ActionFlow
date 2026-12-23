# ActionFlow presentation

A live, clickable walkthrough of ActionFlow for technical and non-technical
people. Every button calls the real API; the animation follows the real status
code. Local demos only: it uses the insecure `X-Workspace-ID` header.

```sh
./scripts/present.sh         # from the repository root; http://localhost:8082
./scripts/present.sh down    # stops everything, keeps the data
```

| Key | Action |
|---|---|
| `→` / `Space`, `←` | Next, previous slide |
| `T` | Plain or technical view |
| `F` | Full screen |

Select the slide name at the bottom to open the list of slides.

**New run** switches to a new empty workspace. All names and IDs are synthetic.

## See the calls in the terminal

```sh
./scripts/present-watch.sh    # then open http://localhost:8083 instead of 8082
```

Prints every request and response in colour, with full bodies, so use made-up data
only. `FULL=1` keeps long IDs. Stop it before `./scripts/present.sh down`.

## Development

Needs Node 22.12+ (the image uses 24) and a running API (`make up`).

```sh
npm ci
npm run dev     # http://127.0.0.1:5173; forwards /demo to a running presentation
npm run lint && npm run build
```

## Click-through test

```sh
npm ci && npx playwright install chromium    # once, in presentation/
./scripts/present-e2e.sh                     # from the repository root
```

It clicks through every slide in Chromium against a separate Compose project
(`actionflow-present-e2e`, own ports and volume, always removed afterwards), so it
can run while a normal presentation is open. Animations
run at normal speed, so expect a minute or two.

## Structure

Company web layers: `core → app → widgets → features → entities → shared`,
enforced by ESLint.

- `entities/journey`: what the map is playing. A leg is one hop of a packet.
- `widgets/systemMap`: the map, its texts and the packet animation.
- `features/*`: one live scenario each: `createAction`, `safeRetry`,
  `concurrentEdit`, `statusRules`, `companyAccess`, `changeHistory`, `freeExplore`.
  The rest are story slides without requests: `coverIntro`, `meetingStory`,
  `productionGaps`, `nextSteps`, `decisions`.
- `entities/task/lib/utils`: `findFailedStop` and `getTaskSql` turn a real status
  code into a path and its SQL. They mirror the Go code and are not a trace, so
  update them when the service changes.

## Demo-only parts

- `demo-events` (`cmd/demo-events`, `internal/demoevents`): returns the outbox
  events of one task. It connects as `demo_reader`, a role that can only read
  `outbox_events` (`db/demo-reader.sql`), and has no host port. The service image
  does not contain it.
- `/demo/metrics`: the proxy forwards the service's Prometheus page. Both routes
  are unauthenticated, so never expose this proxy.

Staged: the lost answer on the Retry slide (the request itself is real).

To add a slide: `entities/deck` (id and name), `app/presentationPage` (content),
and a feature with a `ScenarioPanel` if it calls the API.

## Differences from the company template

- No token interceptor, 401 redirect or shared `errorHandler`: error responses
  are part of the demo, so `shared/api/request.ts` returns them as data.
- No router (one page, `#slide-id` in the URL), Husky or commitlint.
- System fonts instead of web fonts: the common web-font licence (OFL-1.1) is not
  on the company's allowed list.
