# web

OwnCMS's web interface: React 19 + TypeScript + Vite, built with ui-sdk. Same stack, versions and
conventions throughout, and the same as OwnMail's web interface, which it started from.

## ui-sdk

Before using ui-sdk, read `node_modules/@ui-sdk/react/docs/llms.txt`. To build a new component, also
search `node_modules/@ui-sdk/react/docs/core.md` by heading, and read `rendering.md` next to it.

## One app

`admin/index.html` → `src/main.tsx`: the administration at `/admin/`, talking to `/api/`, served by
`internal/webui`. Its routes stay in the hash (`/admin/#/tokens`). Asset paths are absolute (`/assets/…`).
`/` redirects to `/admin/`. When OwnCMS renders sites itself, they are not part of this app.

## Structure

- `src/app/` is the shell: sidebar, routing, the setup and sign-in screens, the start page (`start/`), global
  styles.
- `src/shared/` holds code every module may use: `api/` (API client), `query/` (data loading, see
  below), `session/` (the signed-in person, `useSession()`, password rules), `format/` (dates and
  times, see below), `routing/` (`guideHref()` for links to the documentation in `docs/`), `areas/` (the names of
  the areas), `hooks/`, `ui/` (small UI pieces and the inline icons; there is no icon library).
- `src/modules/<name>/` is one area. A module exports a `PanelModule` from its `index.ts`, listed in
  `src/modules/registry.ts`. Modules never import from each other. `tokens` and `activity` one area each;
  `adminOnly` hides an area from editors (in the sidebar and by address).
- Pages load on demand: `PanelModule.page` is a loader,
  `() => import('./TokensPage.tsx').then((page) => page.TokensPage)`, rendered through `ModulePage`
  (`src/app/ModulePage.tsx`), which shows the loading state and, if the download fails (for example
  after an update), an error with a reload action. Keep `index.ts` light and never import a page
  there statically.

## Navigation

The sidebar (`src/app/sidebar/`) is a dark column: OwnCMS's mark (a link to the start page), the start page
and the areas the person may open (`navRows` in `src/app/modules.ts`), and at the bottom the account menu
(change password, sign out). When OwnCMS manages several sites, a rail of sites goes in front of the column,
and the column shows the rows of the selected site. On a phone the sidebar is a drawer behind a menu button
and the top bar shows the brand and the page's title (the drawer has no brand of its own). Sub-pages keep
their place in the address as a segment (`/admin/#/sites/blog/types`).

## Dates and times

Dates and times follow the browser's locale (a German browser gets `02.12.2028` and `18:00`, an
American one `Dec 2, 2028` and `6:00 PM`), everywhere: format them only with the helpers in
`src/shared/format/` (`formatDate`, `formatDateTime`, `formatTime`, `formatWeekday`,
`formatWeekdayTime`), never with `Intl.DateTimeFormat` or `toLocale…String` and a fixed locale. The
words around them stay English. Tests pass `{ locale, timeZone }` to the helpers.

## Data

Pages load server data with `useQuery` from `src/shared/query` (never import
`@tanstack/react-query` directly). Keys are arrays starting with the area (`['tokens']`);
one key always means the same loader, so put shared keys next to the loader. Poll with
`refetchInterval`, not timers. Failures are not retried: show `ErrorState` with
`onRetry={() => query.refetch()}`.

Changes go through `useMutation` in the component, one mutation per action, awaited with
`mutation.mutateAsync(variables)` so buttons and dialogs show the busy state. **Every change
refreshes by itself**, also a failed one: don't refetch after a change. `meta: { slow: true }` marks
queries looked up outside OwnCMS: changes don't wait for them.
`meta: { changesNoData: true }` on a mutation that alters nothing on the pages (signing out).

A change started from a button or a confirmation shows its failure as a toast:
`meta: { errorToast: true }`, awaited with `wentThrough(mutation.mutateAsync(v))`. A 502 the server
marks `not_applied` ("saved, but not taken over everywhere yet") is a warning. Changes made
in a form show the failure next to the fields. Mutations don't keep their variables or answers
(`gcTime: 0`), since they can hold passwords; show a secret a change returns from component state.

## Names, actions and headings

- Area names come from `AREA` in `src/shared/areas`, add buttons from `ADD` ("Add …").
- **Delete** destroys (an entry, an access token); **Remove** only takes away access (a person). The
  confirm button names the thing ("Delete access token").
- The page title is the only `h1` (`PageHeader`). Lists live in a `Section` (`h2`) with row titles
  as `h3`.

## Dialog or page

A dialog is for something done in passing: a confirmation, something shown once (a new access token), or one
quick change with at most about 3 fields and no sections. Anything bigger gets its own page with an address:
setting something up or creating something with more fields, forms that change depending on a choice, several
sections, instructions people come back to, or anything they would want to link to or go back from. Add it as
a segment under the area, opened by a link rather than local state, with Cancel going back. Editing a single
value already shown on the page happens inline where possible.

## Rules

- Text shown to people describes what happens for them. No library, protocol or implementation
  names in labels, titles, hints or messages.
- Light and dark (follows the system), desktop and 375 px wide.
- Passwords and access tokens are never written to storage or logs.
- The build output goes to `../internal/webui/dist` (`admin/index.html`, `assets/`), which the Go binary
  embeds with `-tags webui`.
