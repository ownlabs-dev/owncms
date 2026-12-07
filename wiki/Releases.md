# Versions and releases

OwnCMS has numbered releases (`0.1.0`, `0.2.0`, …) and a rolling
development build.

## Which image to run

The image is `ghcr.io/ownlabs-dev/owncms`, for `linux/amd64` and
`linux/arm64`:

| Tag | What it is |
|-----|------------|
| `X.Y.Z` (e.g. `0.2.1`) | exactly that release; never changes |
| `X.Y` (e.g. `0.2`) | the newest release with that number, i.e. fixes only |
| `X` (e.g. `0`) | the newest release with that first number |
| `latest` | the newest release |
| `edge` | the newest state of `main`, built after every change; for testing |

For a site you rely on, run a release: pin `X.Y.Z` and move it on purpose,
or follow `X` or `latest`. `edge` is a development build and may break.

Every release is on the
[releases page](https://github.com/ownlabs-dev/owncms/releases) with what
changed and the image's exact digest.

## Which version runs

```sh
docker compose exec owncms owncms version   # or: owncms version
```

prints `owncms 0.2.1` for a release, `owncms edge-<commit>` for the `edge`
image and `owncms dev` for a binary built from source without a version.
The web interface sends it with `GET /api/session` (`"version"`).

## How the version number is chosen

Every commit on `main` follows
[Conventional Commits](https://www.conventionalcommits.org/). A release
counts the commits since the previous release:

- a breaking change (`feat!:`, `fix!:`, or a `BREAKING CHANGE:` line)
  raises the first number: `0.4.2` → `1.0.0`,
- a new feature (`feat:`) the second: `0.4.2` → `0.5.0`,
- a fix (`fix:`, `perf:`) the third: `0.4.2` → `0.4.3`.

Other commits (`docs:`, `chore:`, `ci:`, …) release nothing on their own.
The first release is `0.1.0`.

## Making a release (maintainers)

Releases are made by hand from `main`, when the maintainer decides:
Actions → **release** → Run workflow.

- `dry-run` (the default) shows the next version and its notes in the
  run's summary and publishes nothing. Locally the same comes from
  `scripts/next-version.sh notes.md` (tested by
  `scripts/next-version_test.sh`).
- `release` builds and pushes the image (`X.Y.Z`, `X.Y`, `X`, `latest`,
  workflow **image**), then pushes the tag `vX.Y.Z` and publishes the
  GitHub release with the notes and the image digest
  (`Image: ghcr.io/ownlabs-dev/owncms@sha256:…`). The release is published
  last, so a server never sees a release whose image is missing.

A failed run can simply be re-run: the tag is made together with the
release, and an existing release is kept.

Pull requests that touch the image build it for one platform and check it
end to end with `scripts/image-test.sh` (set up with the setup code, an
upload with WebP and AVIF variants, a restart on the same volume). Locally:

```sh
docker build -t owncms:test .
scripts/image-test.sh owncms:test
```
