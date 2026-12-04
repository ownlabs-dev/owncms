# OwnCMS web

The administration of OwnCMS in the browser: React 19, TypeScript, Vite and ui-sdk. One app at `/admin/`
(`admin/index.html`, `src/main.tsx`, `src/app/`, `src/modules/`), talking to `/api/`.

## Run

```sh
npm ci
npm run dev      # http://localhost:5173/admin/, forwards /api to http://127.0.0.1:8080
```

Start `owncms serve -listen 127.0.0.1:8080 -data ./data` first (see [CONTRIBUTING.md](../CONTRIBUTING.md)).

## Build and check

```sh
npm run build    # type check, then bundle into ../internal/webui/dist
npm run lint
npm test -- --run
```

`make build` in the repository root runs the build and then builds `bin/owncms` with the app embedded.

## Pages

`internal/webui` serves `admin/index.html` for every address below `/admin` that is not a file, and sends `/` to
`/admin/`. The paths other parts of OwnCMS answer (`/api`, `/content`, `/.well-known`, `/mcp`, `/oauth`) never get
the app.

| Address | Page |
|---------|------|
| `#/` | the start page: a welcome, how AI assistants connect, what comes next |
| `#/tokens` | the signed-in person's access tokens for AI assistants and scripts |
| `#/activity` | what people and their AI assistants changed (administrators only) |

Before anyone is signed in, the app shows the first-run setup (while nobody can sign in yet; it asks for the setup
code from the server's log) or the sign-in. Every request that changes something carries the `X-Owncms-Request`
header (see `src/shared/api/client.ts`). Changing the password and signing out are in the account menu at the
bottom of the sidebar.
