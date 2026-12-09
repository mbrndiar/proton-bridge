# Why this fork exists

This is a personal fork of [ProtonMail/proton-bridge](https://github.com/ProtonMail/proton-bridge).
It carries one behaviour change and a container build. Everything else is upstream.

## The change: reply drafts stay in their conversation

Upstream Bridge saves a draft appended over IMAP (`APPEND` to Drafts) without telling
Proton which message it answers. The draft loses `In-Reply-To`, so Proton shows it as
a new conversation instead of a reply in the thread. Sending over SMTP threads
correctly; only drafts saved over IMAP do not. The IMAP draft path has never set
`ParentID` or `Action` (since GODT-2170, 2022); it is a missing feature, not a removal.

The fix resolves the parent message from the draft's `In-Reply-To` and `References`
the same way the SMTP service already does, and passes `ParentID` and `Action` to
`CreateDraft`:

- `internal/services/imapservice/connector.go`: `createDraftWithParser`, `getParentID`
- taken from upstream pull request
  [#538](https://github.com/ProtonMail/proton-bridge/pull/538) (reviewed before use)
- added here: if the API refuses the draft with a parent, the draft is saved once more
  without it, so a wrong parent can never lose a draft

Upstream does not merge GitHub pull requests (the repository is a mirror), and the
related #526 has had no response for months, hence the fork.

## Branches and tags

- `master` mirrors upstream and is never changed here.
- `mib` is the latest upstream release tag plus the commits above.
- Releases are tagged `v<upstream version>-mib.<n>`, for example `v3.27.2-mib.1`.

Moving to a new upstream release: rebase `mib` onto the new tag, build, test, tag.

## Build

Only the windowless core (`bridge`) is built, in a container, with no Qt and no launcher:

    security bridge-fork-context --repo . --target <commit> --output ctx.tar
    docker buildx build -f mib/Dockerfile \
        --build-arg VERSION=3.27.2+mib1 --build-arg REVISION=<commit> \
        --output type=local,dest=out - < ctx.tar

The build never sees this checkout. `update-proton` first passes the candidate through
the gate `review-bridge-fork` of the dotfiles updater security suite, where two
independent tool-free model reviewers (different model families) must both approve:
once the complete source the build gets, and then every change since the last reviewed
commit. Reviewed commits are recorded in a local ledger outside this repository, so a
moved tag or rewritten history, here or upstream, stops the build. The build context is
then exported from the reviewed commit and holds only the reviewed files: Go sources of
`cmd/`, `internal/` and `pkg/` without the Qt GUI, `go.mod`, `go.sum`, `mib/` and
`utils/credits.sh`. Go module sources are not reviewed; `go.sum` pins them. The build
runs `gofmt`, `go vet` and the unit tests of the changed package before it
compiles. The binary needs the same libraries as the official package (libfido2,
libsecret, libcbor) and uses the same data directory, vault and keychain entry, so the
official Bridge must not run at the same time. Run it as `bridge --noninteractive`
(service) or `bridge --cli` (add an account, show the Bridge password).

What this build does not have: Proton's signed launcher, automatic updates, crash
reporting to Proton (no Sentry DSN is compiled in) and official support.

## Licence

GPLv3, as upstream. See `LICENSE`.
