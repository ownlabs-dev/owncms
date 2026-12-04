# Update Log

## 2026-12-04
* **Update**: OwnCMS's own mark (a page with two blocks of content in OwnMail's outer shape) in the web interface, the favicons and the README — [Web interface](/subsystems/web-ui.md).
* **Creation**: the bundle, with the scaffold of OwnCMS — one process (`owncms serve`) with `internal/control` (actor, roles admin and editor, sign-in with sesam, setup code, access tokens `ocm_`, activity log), `internal/api`, the MCP endpoint `/api/mcp` (`whoami`, `list_activity`), the store on ablage with SQLite or Postgres (`-database`), and the web interface under `/admin/`; the decisions of the planning of version 1 — [OwnCMS at a glance](/overview.md), [Roadmap of version 1](/roadmap.md), [Decisions](/decisions/index.md).
