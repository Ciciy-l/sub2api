# Ciciy-l Sub2API fork: build and upgrade

This public fork retains its GitHub relationship with Wei-Shaw/sub2api. The
fork build and update plumbing is maintained on versioned branches. New product
features should be developed on separate branches after the baseline is verified.

## Release and versioning

1. Resolve the latest official stable Release tag to its exact commit. Start a
   new version branch at that commit and port only the reviewed fork changes.
   Do not merge upstream main or include commits after the selected tag. Recheck
   the updater repository, cache isolation, version comparison and tests.
2. Set `backend/cmd/server/VERSION` to `<upstream-version>-leyia.<revision>`
   (for example `0.2.33-leyia.1`) and commit it on the version branch. Increment
   the revision for each release based on the same upstream version. Preserve all
   historic `-ciciy.N` tags and images; they are still accepted for comparison.
3. For an isolated build, use Docker Buildx with the exact source commit, version,
   architecture and OCI source/revision labels; publish only a new explicit image
   tag when requested. Preserve old branches, tags, and images. Do not push a
   release tag or run the Release workflow during build-only validation: it also
   publishes a stable Release and updates `latest`. These are separate release
   actions and require an appropriate deployment decision.
4. The updater discovers stable Releases from `Ciciy-l/sub2api`. The
   `-leyia.N` suffix is a fork revision, so these releases are deliberately
   published as stable. Plugin API range checks use the upstream base version,
   but the plugin must explicitly name the fork version to be shown as tested.

## First transition from the Ciciy suffix

The already-deployed `0.2.32-ciciy.1` updater only recognizes `-ciciy.N`.
It treats `0.2.32-leyia.1` and other same-base Leyia releases as older and will
not offer them as updates. Renaming or publishing a same-base tag alone cannot
upgrade that binary. A first Leyia release based on a later **official stable**
upstream version, for example `0.2.33-leyia.1` only if official `v0.2.33` exists,
compares newer in the deployed updater. An alternative same-base transition
would require an explicitly approved bridge installation. Do not invent a
future upstream version or publish a bridge automatically.

The new comparison treats `-leyia.N` as succeeding all `-ciciy.N` revisions
on the same upstream version, then compares Leyia revisions numerically. A
higher upstream version always wins. The plugin compatibility range uses the
upstream base, while its tested list still requires the exact fork version.

## Planned Actions publication gates

The current release workflow is **not yet safe for automatic publication**:
it pushes version, architecture, `latest`, minor and major image aliases and
publishes a stable GitHub Release. Its simple mode omits the multi-architecture
and upgrade-archive requirements. Do not run it for the plan below until the
gates and no-overwrite checks are implemented and independently reviewed.

1. Resolve the newly published official stable tag to its exact commit and port
   only reviewed fork changes. Commit `VERSION`, create one immutable version
   tag on that commit, and require the complete CI checks for that exact SHA.
2. From the same verified commit and version, build the front end, Linux amd64
   and arm64 binaries, their named upgrade archives and `checksums.txt`. Build
   both image architectures from those same binaries, preserving source and
   version labels; retain the immutable image index digest and per-platform
   digests in build records. Verify archives and image binaries independently.
3. Before any publication, fail closed if the target Git tag, GitHub Release,
   version image tag or architecture tags already exist; do not overwrite or
   force-update them. Test both successful and error/timeout paths. Publish a
   stable Release only after the artifacts and both images are present and
   verified, because that Release immediately changes what existing updaters
   can discover. The policy for changing `latest` and other moving aliases must
   be explicit; absent an affirmative decision, leave them untouched.
4. Validate release discovery, download URL, archive selection, checksum,
   upgrade and rollback in an isolated environment, including the deployed
   Ciciy updater's first-transition behavior. Recheck the exact production
   version, backup, replication and schema compatibility before deployment.
5. After a successful web binary upgrade, align 1Panel's image to the **same**
   version and verified image digest before any container recreation. Retain
   independently verified backups of the previous image, binary and panel
   configuration. Binary/image rollback does not undo SQL migrations; database
   restore or failover requires a separate decision and tested procedure.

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
