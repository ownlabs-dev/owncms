# Sites

A site is one website whose content OwnCMS keeps. Content types, entries,
images and files will always belong to one site, and go with it when the
site is deleted.

## A site's settings

| Setting | Meaning |
|---------|---------|
| Name | how the site is shown in the administration |
| Short name in addresses | lowercase letters, digits and hyphens; names the site in the addresses its content is read from. Made from the name when left empty. Changing it changes those addresses |
| Languages | the languages content is written in, as language codes (`de`, `en`, `de-CH`) |
| Default language | the language content is written in first |
| Public | whether published content can be read by anyone; otherwise only with a read key (see [[Reading content|Reading-Content]]) |
| Revisions kept | how many earlier versions of each entry are kept (2 to 10 000), or all (see [[Entries|Entries]]) |

Two people changing the same site at once cannot overwrite each other: the
second change is refused and asks to load the site again.

## Who may do what

| | Add and delete sites | Change a site's settings | See a site |
|---|---|---|---|
| Administrator of all sites | yes | all sites | all sites |
| Administrator of some sites | no | their sites | their sites |
| Editor | no | no | all sites, or their sites |

Who is an administrator or editor, and of which sites, is set under People: see [[People|People]].

Sites someone does not work on do not exist for them: they are not listed
and asking for one answers "not found". The activity log names every site,
so only administrators of all sites see it. AI programs work with the same
rights as the person whose access token they use.

Deleting a site cannot be undone; it asks to repeat the site's name.

## Keys for websites

Administrators make keys a website reads the site's content with: a read
key for what is published (needed when the site is not public) and a
preview key that also reads drafts. They are listed in the site's settings
and can be revoked there. See [[Reading content|Reading-Content]].

## Webhooks

Administrators add addresses that OwnCMS calls when entries of the site
are published, unpublished, archived, deleted or restored, for example to
rebuild a static website. They are listed in the site's settings with
their last deliveries. See [[Webhooks|Webhooks]].
