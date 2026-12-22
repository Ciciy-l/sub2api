# Ciciy-l Sub2API fork: build and upgrade

This public fork retains its GitHub relationship with Wei-Shaw/sub2api. The
fork build and update plumbing is maintained on versioned branches. New product
features should be developed on separate branches after the baseline is verified.

## Release and versioning

1. Resolve the latest official stable Release tag to its exact commit. Start a
   new version branch at that commit and port only the reviewed fork changes.
   Do not merge upstream main or include commits after the selected tag. Recheck
   the updater repository, cache isolation, version comparison and tests.
2. Set `backend/cmd/server/VERSION` to `<upstream-version>-ciciy.<revision>`
   (for example `0.2.32-ciciy.1`) and commit it on the version branch. Increment
   the revision for each release based on the same upstream version.
3. For an isolated build, use Docker Buildx with the exact source commit, version,
   architecture and OCI source/revision labels; publish only a new explicit image
   tag when requested. Preserve old branches, tags, and images. Do not push a
   release tag or run the Release workflow during build-only validation: it also
   publishes a stable Release and updates `latest`. These are separate release
   actions and require an appropriate deployment decision.
4. The updater discovers stable Releases from `Ciciy-l/sub2api`. The
   `-ciciy.N` suffix is a fork revision, so these releases are deliberately
   published as stable. Plugin API range checks use the upstream base version,
   but the plugin must explicitly name the fork version to be shown as tested.

## Docker and the web updater

The upstream web updater replaces `/app/sub2api` inside the running container.
It does not replace the Docker image or edit 1Panel configuration. Restarting
the same container keeps its writable layer, but recreating the container from
an older image loses that binary update. After a successful web update, also
pull and pin the **same release version** in the deployment configuration before
any container recreation. Do not mix the official and fork update sources.

Before a production version change, check release notes and database
migrations, take and verify an application/database backup, and test the
exact image separately. Rolling back an image does not reverse database schema
migrations; assess and rehearse a compatible database restore when necessary.
Keep production configuration, credentials, data and instance-specific
deployment values out of this public repository.
