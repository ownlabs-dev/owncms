# People

People sign in to the administration with their e-mail address and password. Each one is an administrator or an editor, on all sites or only on some.

| Role | May |
|---|---|
| Administrator | everything on their sites: settings, later content types and webhooks, and all content |
| Editor | write and publish content and media on their sites |

Administrators of **all sites** also add and delete sites, manage people and see the activity log, which names every site.

## Adding someone

Under **People**, add the person's e-mail address, a password you pass on to them, their role and their sites. At their first sign-in they choose their own password before they can do anything else. OwnCMS sends no mail yet, so give them the address of the administration and the password yourself.

## Changing and removing

- **Role and sites** change at once, also for the AI programs that use their access tokens.
- **New password:** their sessions end, their two-factor sign-in is turned off (they may have lost their phone too), and at the next sign-in they choose their own password again. Their access tokens keep working; remove those under Access tokens (their own) if they may be known to others.
- **Remove:** they are signed out everywhere and their access tokens stop working at once.

You cannot change your own role or remove yourself; ask another administrator. There is always at least one administrator of all sites.

People are managed only in the administration, signed in with a password, never by an AI program with an access token.

A forgotten password of the last administrator is reset on the server: `owncms admin reset-password you@example.com` (see [[Reference|Reference]]).
