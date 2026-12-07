# AI programs

OwnCMS has an endpoint for AI programs at `/api/mcp` (Model Context
Protocol). A program acts with the rights of the person whose access token
it uses: an administrator's token can do what the administrator can, an
editor's what the editor can. A token with access "read" can only look.
Every change is recorded as "<person> via token <name>".

## Make an access token

In the administration, open **Access tokens** and add one. Name it after
the program that uses it, choose whether it may change things, and when it
should stop working. The token is shown once; copy it into the program.
Tokens can only be made and removed by a person signed in with their
password, never by a program with a token.

## Connect

| Program | How |
|---------|-----|
| Claude Code | `claude mcp add --transport http owncms https://cms.example.com/api/mcp --header "Authorization: Bearer ocm_…"` |
| Others | an MCP server over HTTP at `https://cms.example.com/api/mcp` with the header `Authorization: Bearer ocm_…` |

## Tools

| Tool | Does |
|------|------|
| `whoami` | shows who the program acts as, their role and whether the token only reads |
| `list_activity` | shows what was changed, by whom and when (administrators of all sites) |
| `list_sites`, `describe_site` | the sites the person works on, with their languages |
| `create_site`, `update_site`, `delete_site` | add, change and delete sites, as the person may (deleting repeats the site's name) |
| `list_content_types`, `describe_content_type` | the content types of a site; `describe_content_type` also gives the JSON Schema of an entry's values |
| `create_content_type`, `update_content_type`, `delete_content_type` | define content types and their fields (administrators; see [[Fields and types|Content-Types]]) |
| `list_entries`, `get_entry` | the entries of a content type, and one with its draft and published values |
| `search` | find entries of a site by words in their title and text, drafts or what is published (see [[Search|Search]]) |
| `create_entry`, `update_entry` | write a draft (values as in `describe_content_type`'s entry schema); a change names only the fields it changes |
| `publish_entry`, `unpublish_entry`, `archive_entry` | what visitors read; only when the person asked |
| `delete_entry`, `restore_entry` | the bin, for 30 days |
| `list_revisions`, `diff_revisions`, `revert_entry` | an entry's history: every change with who, when and why; what changed between two revisions; going back to one (as a new revision) |
| `list_media`, `get_medium` | a site's images and files |
| `upload_medium` | add an image or file, fetched from a public address (`url`) or sent along (`data`, base64, up to 2 MB); give images an alternative text |
| `update_medium`, `delete_medium` | change the name or alternative texts; delete one no entry uses (see [[Images and files|Media]]) |
| `list_content_keys`, `create_content_key`, `delete_content_key` | keys websites read a site's content with (administrators; see [[Reading content|Reading-Content]]) |
| `list_webhooks`, `create_webhook`, `update_webhook`, `delete_webhook` | addresses called when entries change (administrators; the secret is shown once, when it is added; see [[Webhooks|Webhooks]]) |
| `list_webhook_deliveries`, `redeliver_webhook`, `test_webhook` | what was sent to a webhook and how it went; send one again; send a test event |

`describe_site` lists a site's content types too. Entries are named by their id or as `<type>/<slug>` (such as `post/composting`); a slug alone is not enough. Every change of an entry needs a **reason** in one sentence, which the activity log shows.

## Tools per content type

Every content type of a site the person may write to also has two tools of its own:

| Tool | Does |
|---|---|
| `create_<site>_<type>` | write a new entry of the type, e.g. `create_firmenblog_post` |
| `update_<site>_<type>` | change an entry of the type, named by its short name or id |

Their input is exactly the content type's fields, with one value per language for translatable fields, the allowed choices and limits, so an AI program sees what it may write without looking it up first. They follow the content types as they are: a field added now is in the tools at the program's next request. Tokens that may only read get none of them. A tool name may have at most 64 characters; a content type whose tool names would be longer is written with `create_entry` and `update_entry` instead.

## Reading what is published

An AI program that only needs what visitors see reads it like a website,
without an access token: `/content/<site>/llms.txt` lists everything
published with links to each entry as Markdown. See
[[Reading content|Reading-Content]].

## Scripts and the API

Your own scripts use the same access tokens with the administration API
below `/api/`. Send the token in the `Authorization` header of every
request; nothing else is needed (no cookie, no other header). The token
acts with the rights of the person who made it, and only reads if its
access is "read".

```sh
TOKEN=ocm_…
# the sites, and the entries of the content type "post" of the site "blog"
curl -H "Authorization: Bearer $TOKEN" https://cms.example.com/api/sites
curl -H "Authorization: Bearer $TOKEN" https://cms.example.com/api/sites/blog/types/post/entries
# write a draft
curl -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"slug": "composting", "values": {"title": {"en": "Composting"}}, "reason": "First draft"}' \
  https://cms.example.com/api/sites/blog/types/post/entries
# publish it: the entry by its id or as <type>/<slug> (the "/" written as %2F),
# with the version it has now
curl -H "Authorization: Bearer $TOKEN" -H "Content-Type: application/json" \
  -d '{"version": 1, "reason": "Ready"}' \
  https://cms.example.com/api/sites/blog/entries/post%2Fcomposting/publish
```

| Path | What |
|------|------|
| `GET /api/sites`, `GET /api/sites/<site>` | the sites the person works on |
| `GET /api/sites/<site>/types`, `…/types/<type>/entry-schema` | the content types, and the JSON Schema of an entry's values |
| `GET`, `POST /api/sites/<site>/types/<type>/entries` | list entries (`status`, `limit`, `offset`), write a new one |
| `GET`, `PATCH`, `DELETE /api/sites/<site>/entries/<entry>` | one entry; change its draft (`version`, `values`, `reason`); move it to the bin |
| `POST …/entries/<entry>/publish`, `/unpublish`, `/archive`, `/restore` | with `{"version": …, "reason": "…"}` |
| `GET …/entries/<entry>/revisions`, `POST …/revert` | the history, going back |
| `GET`, `POST /api/sites/<site>/media` | images and files (upload as a form with the field `file`) |
| `GET /api/sites/<site>/search?q=…` | search (see [[Search|Search]]) |
| `GET /api/activity` | the activity log (administrators of all sites) |

Answers are JSON. A failure has a status code and
`{"error": "…"}`, a sentence that says what is wrong and what to do
instead. Access tokens, people, passwords and places for backups are
managed only by people signed in with their password, never with a token.

Websites that only read what is published use the read API with a site's
read key instead (see [[Reading content|Reading-Content]]).
