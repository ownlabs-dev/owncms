# Search

OwnCMS finds the entries of a site by the words in them: in the
administration, for AI programs and for your website. No extra service is
needed; SQLite and Postgres both search.

## What is found

An entry is found by its **title** (its first text field) and the text of
its **text, markdown and list fields**, also inside blocks. Numbers,
dates, choices, references and media are not searched. Formatted text is
searched as plain text: a link counts with its text, not its address.

- **Every word** of a search must be in the entry, in its title or text.
- **A word also finds longer words that start with it**: `garden` finds
  "gardening", `tomat` finds "tomatoes". It doesn't find words that merely
  contain it ("tomato" doesn't find "cherrytomato").
- **Letter case and accents don't matter**: `fruhling` finds "Frühling".
  Words are compared as written, not by their grammatical root:
  `gardens` doesn't find "garden".
- Signs such as quotes, `*`, `:`, `&`, `|`, `!` or brackets don't count;
  words such as `NEAR`, `OR` and `NOT` are just words.
- A search can have up to 200 characters and 10 words.
- Entries whose **title has every word come first**, then the others by how
  well they match.
- **Archived entries and entries in the bin are never found.**

Every language of a site is searched on its own: an entry is found in the
language it matches in, and a result says which one. A language an entry
has no text in is searched with the text of the default language, as the
read API shows it. Search in one language with `lang`.

## In the administration

Every site has a search field on its overview and a **Search** page in its
column. It searches the current drafts of the entries (what you are working
on, published or not), lists the best matches first with the part of the
text that matches, and opens the entry when you click it.

The administration API answers
`GET /api/sites/<site>/search?q=<words>` with the parameters `type` (one
content type's key), `lang`, `status` (empty or `draft` for the drafts,
`published` for what visitors read), `limit` (up to 100, default 20) and
`offset`.

## For AI programs

The tool `search` (see [[AI programs|AI-programs]]) takes `site`, `query`
and, if wanted, `type`, `language`, `status`, `limit` and `offset`. Tokens
that may only read may search too, drafts included, as their person may.

## For your website

`/content/<site>/search?q=<words>` searches what is published, like the
other addresses of the read API (see [[Reading content|Reading-Content]]):
a site that is not public needs a read key, and with a preview key the
drafts are searched instead. Parameters: `q`, `type`, `lang`, `limit` (up
to 100, default 20) and `offset`; others are refused.

```sh
curl "https://cms.example.com/content/blog/search?q=garden+tomatoes&lang=en"
```

```json
{"results": [{"id": "…", "type": "post", "slug": "gardening-in-spring",
  "title": "Gardening in spring", "language": "en",
  "snippet": "Planting tomatoes and watering.", "rank": 0.98}],
 "total": 1, "limit": 20, "offset": 0}
```

`snippet` is plain text around the first match; mark the words in it
yourself if you like. `rank` only compares the results of one search.
`total` counts at most 1,000 entries. Answers are kept by caches like
lists: 60 seconds for public content, never for a preview.

## Keeping up

The search follows every change at once: writing, publishing, taking
offline, archiving, the bin and restoring, changed fields of a content
type, new languages of a site and deleting a site. When OwnCMS starts with
entries but no search index (after updating from a version without
search), it builds the index first and logs `built the search index`.
