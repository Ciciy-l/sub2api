# Ciciy-l Sub2API fork: build and upgrade

This public fork retains its GitHub relationship with Wei-Shaw/sub2api. The
`main` branch holds the fork build and update plumbing; new product features
should be developed on separate branches after this baseline is verified.

## Release and versioning

1. Review and merge upstream changes. Recheck the updater repository constant,
   update-cache isolation, fork version comparison and release workflow after
   every upstream merge. Never automatically deploy an upstream merge.
2. Set `backend/cmd/server/VERSION` to `<upstream-version>-ciciy.<revision>`
   (for example `0.2.30-ciciy.2`) and commit it on `main`. Increment the
   revision for each release based on the same upstream version.
3. Create and push a tag matching that exact commit and VERSION, prefixed with
   `v`. The existing Release workflow builds binaries, checksums and the
   multi-architecture `ghcr.io/ciciy-l/sub2api:<version>` image from the same
   commit. It also updates `latest`; use an explicit version or digest for
   deployment. Verify the run and its artifacts before deploying.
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
