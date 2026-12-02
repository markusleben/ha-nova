# Release Runbook

Manual proofs (desktop lanes, Windows/Linux onboarding, private RC helpers)
live in `docs/release-validation.md`.

## 1. Bump and Release-Prep PR

```bash
npm run verify:drift-log
npm run bump -- <version>
npm run verify:next-release-version -- v<version>
```

- every release cycle and every monthly Home Assistant release still needs
  its own upstream drift check (AGENTS.md → Releases). `verify:drift-log`
  only catches a forgotten one: it fails when the newest screen in
  `docs/work/upstream-drift-log.md` is older than 35 days. Run the check,
  append it to the log (it may ride in the release-prep PR), then rerun
- never reuse a published stable version; never tag an RC/final whose base
  version is <= the latest published stable
- tag version, `version.json`, `package.json`, `package-lock.json`,
  `.claude-plugin/plugin.json`, `.claude-plugin/marketplace.json`, and
  `server.json` (MCP Registry entry) must match; the marketplace entry keeps `source: "./"`
- `README.md` is stable-release truth: unreleased claims collect in the
  version-free `docs/work/next-release-body.md`; the release-prep PR carries
  the bump, every release-bound `README.md` edit, and the `.goreleaser.yml`
  notes, then moves the consumed draft to `docs/archive/work/`
- docs parity sweep before the release-prep PR: skill count and list in
  `README.md` match `skills/` (`skills/ha-nova/SKILL.md` dispatch table is
  authoritative); shipped capabilities are never described as missing
- site sync: https://hanova.app (`markusleben/ha-nova-site`) mirrors the
  README; every release-bound README claim gets its site copy in a prepared
  site PR (desktop + mobile screenshots, maintainer go), merged right after
  the FINAL stable tag publishes (never for an RC) — a release is not done
  until the site matches. The hosted demo's landing page (`demo/` there)
  stays unlinked and `noindex` until the release that ships the demo, so it
  may merge before a tag; that release's site PR links it and drops
  `noindex`. A brand change to
  `assets/icon.svg` also updates `scripts/demo/hosted/site/icon.svg` (the
  demo's restarting page; a test keeps them equal)
- the release-prep PR is the train's last PR; merging the train landing PR
  into `main` starts the tag sequence immediately. The release-prep PR never
  bumps the App: a train that changes the App gets its bump in the App
  promote PR (App Images), which carries the final tag
- train size: one or two topics. The train goes to release-prep as soon as
  they are in; a topic that isn't ready waits for the next train. When an App
  topic would hold CLI or skills topics that are ready, it gets its own train,
  so those ship in their lower class (section 3) first
- preflight: audit open PRs (Dependabot, workflows, installer/update,
  release metadata) as `blocker now` vs `separate later`; never pull a red or
  unreviewed workflow/release PR in right before publish
- release worthiness: release when shipped behavior, the live release path,
  published artifacts, the installer/update flow, or a user-facing bug
  changed; batch docs/tests/process work otherwise

## 2. Verify

```bash
npm run verify:node
```

The host-safe gate: release metadata sync, production `npm audit` on both
lockfiles (`bash scripts/release/verify-npm-audit.sh`), blocked files,
TypeScript, the docs fact-check, build, and every Vitest test in one sweep.
CI's `verify` job runs it on every PR head, the landing PR's included, so run
it locally only for a state CI didn't check.
`npm run verify` adds the Go CLI tests; `release.yml` and
`release-candidate.yml` run it on Linux. On macOS, run the Go suite only in a
Linux container or a separate macOS user (`docs/reference/testing.md`).

## 3. Release Candidate Gate

The **tag-first dress rehearsal** runs the exact stable pipeline against a
`vX.Y.Z-rcN` prerelease, so pipeline breakage surfaces on the RC tag.

**RC required** when the release changes delivery machinery since the last
green `release.yml` run: `install.sh` / `install.ps1` / `scripts/release/`,
`.goreleaser.yml` beyond notes text, release workflows or the
`release-tags-protection` ruleset, Go code, or the onboarding/update flow the
installed artifacts execute, or a train that changes the App (App Images →
App promote PR: the RC lanes are where its preview is tested). **RC
skippable** for skills/docs-only releases. When in doubt, run the RC.

**Release classes.** What a train changes decides its gates; a mixed train
takes the highest class, and when in doubt, the higher one.

- **Skills & docs**: only `skills/`, docs, and tests or lanes (`tests/`,
  `scripts/e2e/`).
- **CLI**: Go code or the onboarding/update flow, but nothing of the full
  class.
- **Full**: a train that changes the App (App Images: an App source, or a
  skills or CLI change chat-app users need from the App's bridge), the guided
  App update (its proof needs a newer App), `install.sh`, `install.ps1`,
  `scripts/release/`, `.goreleaser.yml` beyond notes text, release
  workflows, or the `release-tags-protection` ruleset. A skills or CLI train
  that keeps the stable App says in the release PR why chat apps can wait for
  the next App train.

| Gate | Skills & docs | CLI | Full |
| --- | --- | --- | --- |
| Dispatched `e2e-disposable-ha.yml` and `testbed-ha-stable.yml` on the tagged commit (section 4 step 2) | yes | yes | yes |
| `-rcN` rehearsal: `release.yml`, `rc-lane`, `rc-macos-lane.yml` | no | yes | yes |
| `vm-lane` | no | when a path its rows prove changed: pairing, confirmations (the window, the NOVA page approval), credential stores or setup, the Supervisor/Ingress or Link transport, install/update/uninstall; a window change needs the Win11 VM, not `--container` | yes (`--app-branch` when the App changes) |
| App promote PR, App proof, chat-app lanes | no | no | when the App changes (App Images) |
| Cloud checklist (section 6) | `provenance` | `provenance` plus the rows whose path changed | the same, plus the App rows when the App changes |
| Final `release.yml` and post-publish checks (section 7) | yes | yes | yes |

A skipped gate is safe only because what it tests did not change: the RC
rehearsal tests delivery machinery and the tag's binary; `vm-lane` adds the
real Supervisor App, pairing with a six-digit code, the update from the last
stable, confirmations through the window and the NOVA page, the guided App
update, and uninstall with purge; the App gates test
the App. A skills & docs train changes none of them, and its skills are proven
on the test bed at PR time and by the dispatched bed run. A CLI train without
those paths keeps the stable App and installers, and the rc lane's client
matrix (install of the last stable, update to the RC, uninstall), its bed
with the tag's binary, and `release.yml`'s installer smokes on three OSes
cover the binary. The release PR names every skipped lane with its class as
the no-delta record (AGENTS.md → Releases).

An RC passes the gate only when every row of `npm run rc-lane` (section 4)
is PASS on it (the one SKIP section 4 allows, named in the release PR) and,
where the class requires it, `npm run vm-lane` has no FAIL. A failing row is
fixed or its check is, never waived for the final.

**A late find gets a lane check.** A defect found after an RC tag (the
real-home preview, the phone test, a tester) gets a check that fails on the
RC that shipped it and passes on the fix, in the rc lane, the vm lane, or a
test CI runs, before the final tag. Where no lane can reach its path (a real
Home Assistant Link account, a real phone), it gets a row in the maintainer's
checklist (section 6 or the phone test) and the release PR says so.

Workflows: `ci.yml` = PR/main gate; `release-candidate.yml` = manual
build + 3-runner bundle smoke, never publishes; `release.yml` = tagged
publish for both `-rcN` and final tags. The `release-tags-protection` ruleset
blocks the Actions token from creating `v*` tags, so a maintainer pushes every
tag. `GORELEASER_CURRENT_TAG` pins GoReleaser to the pushed tag, so an RC and
the final tag may share a commit.

## 4. Rehearsal and Tag Steps

Keep one immutable `<reviewed-merge-sha>`; no local-only delta enters a
deploy or tag.

1. Merge the reviewed PR state (for a train: the landing PR into `main`;
   never tag a `release/*` commit) and record its remote merge commit. A
   landing never changes the App version. For a train that changes the App,
   open the App promote PR right after this merge (App Images): its
   published images are the preview the throwaway VM tests, and stable
   users keep the current App until step 5.
2. Every release needs one green `e2e-disposable-ha.yml` run (dispatched, not the weekly cron) on the commit being tagged.
   Dispatch it and select the run whose `headSha` equals `<reviewed-merge-sha>`:
   ```bash
   gh workflow run e2e-disposable-ha.yml --ref main
   gh run list --workflow e2e-disposable-ha.yml --event workflow_dispatch --commit <reviewed-merge-sha>
   gh run watch <exact-e2e-run-id> --exit-status
   ```
   A local `bash scripts/e2e/disposable-ha/run.sh` pass is useful but does not replace the dispatched run.
   It proves the safety check's refusals only. The approval itself (a typed
   write, delete, and unlock that run only after a tap on the linked phone)
   is proven on the test bed's gate lane, so every release also needs one green `testbed-ha-stable.yml` run (dispatched, not the weekly cron) on the commit being tagged,
   with no WARN row in its gate lane and its scenario eval at 100 % in every area
   with no wrong-tier row (the job summary's table; the release-prep PR body
   states those pass rates from a dispatch on the train):
   ```bash
   gh workflow run testbed-ha-stable.yml --ref main
   gh run list --workflow testbed-ha-stable.yml --event workflow_dispatch --commit <reviewed-merge-sha>
   gh run watch <exact-testbed-run-id> --exit-status
   ```
3. Push the RC tag
   (`git tag vX.Y.Z-rcN <reviewed-merge-sha> && git push origin vX.Y.Z-rcN`).
4. Wait for `release.yml` to finish green. The standard RC check then runs
   on GitHub Actions by itself: `rc-lane.yml` starts when `release.yml`
   succeeds on an `-rcN` tag, checks out the tag (its test bed builds the
   tag's Relay), and runs `npm run rc-lane -- vX.Y.Z-rcN` on `ubuntu-latest`
   with the tag's Linux binary; row c SKIPs there (no Claude login). To run
   it again, or when it did not start, dispatch it (`gh workflow run` prints
   the new run's URL; the automatic one is `--event workflow_run`):
   ```bash
   gh workflow run rc-lane.yml --ref main -f tag=vX.Y.Z-rcN
   gh run list --workflow rc-lane.yml --event workflow_dispatch --limit 5
   gh run watch <exact-rc-lane-run-id> --exit-status
   ```
   The run passes only when its `rc-lane` job succeeded; its job summary
   holds the table as Markdown, headed by the tag and commit it tested. As
   locally, a green run still needs the table read for the gate (section
   3): no WARN row and no SKIP but row c. Fallback when Actions
   can't run it: from a checkout at the tag, `npm run rc-lane -- vX.Y.Z-rcN`
   on a Linux host, or `bash scripts/e2e/rc-lane-container.sh vX.Y.Z-rcN` on
   a Mac: from 0.32 every HA NOVA command on macOS looks up its key in the
   login Keychain, so rc-lane and the client matrix's macOS lane refuse to
   run in a person's session. The container runs every row with the tag's
   Linux binary; row c SKIPs there too. The macOS binary's signing identity is
   checked by `rc-macos-lane.yml` on a hosted runner
   (`gh workflow run rc-macos-lane.yml -f tag=vX.Y.Z-rcN`).
   One command, throwaway only, about 10–15 minutes: with the tag's binary,
   the test bed's assertions (`testbed/verify.sh`) and chat-app files under
   `/config` at Ask only, Use the home, and Manage everything (read, write,
   delete; a refusal names its real cause, never the sign-in or a setting);
   then the chat bridge on a standalone Relay with headless Claude, while the
   Claude test account's usage limit is fresh (no phone linked: an unlock is
   refused and nothing is sent; with a phone linked, its tap applies and the
   reply says it's done; the one row that may SKIP, without `claude` and
   `~/.claude-ha-nova-test`); then the client matrix from the last stable and from v0.24.0 (published stable
   install, then update to the RC),
   the phone lane (push payloads per platform through fake phones), a late
   tap (an unlock tapped 30 s after its question, past the App's 25 s wait poll,
   still applies; #1183), calm
   edits in a bed with real-home listeners (two edits of one automation run
   without an ask and undo puts back the latest; an unlock or garage member
   and a reload you call still ask), and the slow-check regression (a
   census cut at the read budget still applies on the first tap; a typed
   unlock skips the census; `scripts/e2e/testbed/README.md`, "Real-home
   checks"). It prints one
   table and exits non-zero on any FAIL; a WARN row means the bed's Relay is
   not the tag's. Post the table (the job summary, or the fallback's
   output) as a comment on the release-prep PR. It starts its own test bed
   (with file access), so on a local host no other bed may run.
   Known limit: no lane reaches the App over Home Assistant Link (the
   Cloud checklist's `app_update_over_link` row does).
   Then, where the release class requires it (section 3), the Windows
   onboarding proof, automated on the maintainer's
   throwaway UTM VMs ("HA NOVA Win11 Test" and "HA NOVA HAOS Test" running;
   "HA NOVA Ubuntu Test" optional):
   ```bash
   npm run vm-lane -- vX.Y.Z-rcN
   ```
   Host memory: the lane runs while the host has at least 30 % memory free
   (`memory_pressure`) and stops below that; swap doesn't count. It refuses
   to start below 30 %; during the run, stop it (Ctrl-C runs its cleanup)
   when free memory drops below 30 %. A rerun needs no new go when only the
   VMs' readiness (boot, Supervisor, Ingress) failed and no HA NOVA row was
   red. A red row, or an Ingress 502 for longer than 3 minutes, is a finding:
   report it to the maintainer before any further run.
   When the host can't hold the Win11 VM next to HAOS, add `--container`
   (the vm-lane spec's HAOS-only pass): the App rows run in a throwaway Linux
   container and the Windows rows are SKIP. Say in the release PR that
   release.yml's Windows bundle and post-publish smokes plus the client
   matrix cover them.
   For a train that changes the App, add
   `--app-branch chore/app-<app-version>`: the lane switches the HAOS VM's
   store to the App promote PR, updates the App in place, runs every lane on
   that preview, then restores the stable App and returns the store to
   `main` (App Images → App proof). Without it the lane only checks the
   tag's `min_relay_version`, which is still the stable App.
   The published public one-liners, pairing with a six-digit code, update
   from the last stable, doctor, a read and an ordinary call, a typed unlock
   approved on the NOVA page 30 s after it asked (#1183), client wiring,
   rerun, stale uninstall marker, uninstall and purge, as fresh standard
   users in PowerShell 7 and 5.1 (`docs/release-validation.md` "Windows
   Public Onboarding Lane"); and one chat-app file delete in `custom_components` through
   Home Assistant's chat-app endpoint into the App's own bridge, which must
   end refused with `FILE_PATH_DENIED` (set up once on the HAOS VM: chat
   apps on, the setup token's user at Manage everything, the App's file
   access read or readwrite). It never starts or stops a VM, checks the HAOS
   VM is the throwaway one before any write, and revokes its devices at the
   end. Post its table on the release-prep PR too.
   This replaces only the Windows 11 proof; other platform-specific gates in
   `docs/release-validation.md` still apply, with an explicit no-delta record
   for an OS lane that need not repeat.
   Still manual, for the maintainer: the Cloud checklist's accounts lane
   (section 6: real Home Assistant Link, claude.ai, and ChatGPT accounts) and
   the confirmations on a real iPhone and Android phone.
5. Final. A train without an App change tags the same commit as the RC. A
   train that changes the App first compares the preview's images with the
   digests the `vm-lane` table recorded on the App promote PR, right before
   its merge (a changed digest voids the proof and needs the next patch
   version):
   ```bash
   bash scripts/release/verify-app-image.sh <app-version>
   ```
   Then it merges the App promote PR under the
   merge steps (AGENTS.md) and records its remote merge commit as
   `<promote-merge-sha>`. Wait for the `relay-image.yml` push run on it:
   ```bash
   bash scripts/release/verify-relay-image.sh <promote-merge-sha> <relay-version>
   ```
   and for the `app-image.yml` push run on it (`app-image-verify` green; App
   Images below). Then dispatch `e2e-disposable-ha.yml` and
   `testbed-ha-stable.yml` on it as in step 2.
   `<final-sha>` is `<promote-merge-sha>` for a train that changes the App,
   else `<reviewed-merge-sha>`. A pushed tag can't be reused, so check it
   first, then cut the final tag on it:
   ```bash
   bash scripts/release/verify-app-promoted.sh vX.Y.Z <final-sha>
   git tag vX.Y.Z <final-sha> && git push origin vX.Y.Z
   ```
   `release.yml` runs the same check and refuses a final tag whose App sources
   changed without an App bump. Then run the post-publish verification
   (section 7). A skipped RC still needs steps 1–2 of the rehearsal
   completed.

## 5. What `release.yml` Does

1. `verify-release-metadata`: tag matches every version file; a final tag
   also passes `verify-app-promoted.sh` (App sources unchanged since the App
   version reached history).
2. `build-signed-darwin-release-assets` (macOS, `production` environment):
   refuses tags not on `main`, builds and signs Darwin binaries with the
   Developer ID identity, verifies Team ID and hardened runtime.
3. `release` (`production` environment): tag-on-main check, `npm run verify`,
   next-version check, GoReleaser (Linux/Windows, draft, `prerelease: auto`),
   uploads signed Darwin binaries plus checksums, then builds the install
   bundles with `scripts/release/build-install-bundle.sh`, which signs each
   bundle's Cloud provenance via `sign-cloud-release-evidence.mjs` using
   `HA_NOVA_CLOUD_RELEASE_SIGNING_KEY_PEM`.
4. `smoke-release-bundles` (Linux, macOS, Windows): downloads the exact draft
   bundles; listed platforms must pass `internal-cloud-release-check`,
   unlisted ones must fail it; macOS re-verifies the signature and compares
   the bundled binary byte-for-byte with the raw asset.
5. `publish-release`: verifies the complete asset set, publishes the draft,
   re-asserts Latest for stable.
6. `smoke-installers`: public install/update/uninstall on all three OSes.
7. `publish-mcp-registry` (final tags only): publishes `server.json` to the
   MCP Registry (registry.modelcontextprotocol.io) with GitHub OIDC and a
   pinned, checksum-verified `mcp-publisher`; skips a version the registry
   already lists. A failure leaves the GitHub release untouched; re-run the job.

## App Images

Supervisor stores track `main`: once `nova/config.yaml` carries
`image: "ghcr.io/markusleben/{arch}-ha-nova-relay"`, every App version on main
MUST already have public images for every `nova/build.yaml` arch, or every
install/update fails. Spec: `docs/work/2026-10-15-app-prebuilt-images-spec.md`.

- Cadence: one App version per release train, bumped in the App promote PR,
  never per fix or RC; at most one App update reaches main per day (a second
  one needs the maintainer's OK; AGENTS.md → Releases). Preview versions
  reach only the throwaway VMs and don't count.
- App promote PR (spec: `docs/work/2026-11-09-app-preview-channel-spec.md`):
  a train changes the App when it changes an App source
  (`app_source_paths` in `scripts/release/app-image-lib.sh`, `nova/config.yaml`
  beyond its version, or `nova/version.json` beyond `skill_version`) or needs a newer chat-app bridge inside the App
  (`cli/`, `skills/`; the final-tag check doesn't cover those). Such a train
  lands without the App bump. Right after the landing, open one PR into
  `main` from `chore/app-<app-version>` that changes only the version lines
  and the changelog: `npm run bump -- --relay <app-version>` (it also sets the
  App version the stable notes in `.goreleaser.yml` name), `min_relay_version`
  set to the same version in `version.json` and `nova/version.json`, and the
  `## [Relay <app-version>]` section in `nova/CHANGELOG.md`. Stable stores keep reading `main`, so only a switched
  store sees it. It merges at the final (section 4 step 5). While it is open,
  nothing else merges into `main` except RC landings: every push to it, an
  update-branch included, rebuilds its images. An App or bridge fix during
  the RC lands in the train, and the train lands again for the next RC
  (section 4 steps 1–4, e2e included). The promote PR then takes the new
  `main` and the next patch version (all three version lines and a new
  changelog section), because Supervisor never offers a re-pushed image
  under an installed version; the App proof and `vm-lane` run again on it.
- Before the App promote PR merges, prove the App on its published image
  (throwaway HAOS VM only) with the RC's
  `npm run vm-lane -- vX.Y.Z-rcN --app-branch chore/app-<app-version>`
  (section 4 step 4). It updates from the current stable App and checks that
  the preview is newer than `main`'s App, runs the image pulled at the
  per-arch digest `verify-app-image.sh` printed (a local build has no
  registry digest), keeps its pairing, and shows Home Assistant connected with the
  new version; the lanes' reads and calls then run against it. Post its
  table, digests included, on the promote PR; plus the chat-app lanes when
  they are required. A failure is fixed in the train before the final, so
  users get one App update per train.
- `app-image.yml` publishes from the PR that brings the version into main
  (the App promote PR; same-repo, `image:` set) while the version never reached main; versions on main are
  frozen. Recover a failed publish by re-running the PR's workflow run.
- `app-image-verify` gates the merge: anonymous existence check, plus a
  build-input fingerprint match on the change that introduces the version or
  `image:`. For a PR that changes the App version: if it is behind, `gh pr
  update-branch`, wait for green on the new head, only then merge — also
  before `--admin`. On the App promote PR that rebuilds its images, so the
  App proof runs again on the new head.
  A red main-push run on the merge SHA means: ship the next patch version.
- New GHCR packages start private: flip them to Public once (first release).
- Manual check: `bash scripts/release/verify-app-image.sh <app-version>`.
- Regression matrix (App image path changed or first `image:` release):
  `bash scripts/e2e/supervisor-app/run.sh`, then
  `E2E_IMAGE_SOURCE=ghcr bash scripts/e2e/supervisor-app/run.sh` once public.
- Rollback: the next version without `image:` builds locally again; never
  retag or delete a published version.
- The chat-app bridge inside the image (`ha-nova serve` + skills) is staged
  from the same tree (`scripts/release/stage-app-bridge.sh`, version =
  `skill_version`), so an App bump comes with or after the final
  `skill_version`, and a later bridge fix needs an App patch version. An
  App patch alone does not ship a `nova/integration/` fix: only turning chat
  apps on copies the integration, and HA loads a new copy only after a
  restart. Build that update path before the first integration fix.

### Chat-app lanes

Throwaway HAOS VM only (never a real home), results in the PR that brings
the App bump into `main` (with a train: the App promote PR).
Supervisor reads `main`, so an App version is live for every user the moment
its PR merges: run these BEFORE the merge, on the PR's published image. On
the VM, switch the official repository's checkout inside the Supervisor to the
PR branch:
`docker exec hassio_supervisor sh -c 'cd /data/apps/git/2368fcfa && git fetch --depth 1 origin +refs/heads/<branch>:refs/remotes/origin/<branch> && git checkout -B <branch> origin/<branch>'`,
then restart the Supervisor (`ha supervisor restart`): a store reload never
re-reads a switched checkout, only a Supervisor start does. Check the
offered version before the lanes. To return the store to `main`, run
`ha store repair 2368fcfa` and restart the Supervisor again. `vm-lane
--app-branch` does its own switch and undoes it at exit, so run these lanes
before or after it with your own backup of the NOVA App, never during. Don't add a `…#<branch>` repository: that is a second App
with the same ports, invisible to the CLI's slug checks. A failure found after
the merge needs the next patch version. Required for the
first chat-app release and after a change to the bridge, `nova/integration/`,
`nova/src/runtime/chat-apps.ts`, or the discovery path:

- [ ] `on`: NOVA page "Turn on chat apps" → consent → one restart → the
      `ha_nova` entry is loaded; the connector answers `401` unauthenticated
      and MCP `initialize` for the owner, also over Link
- [ ] `off`: "Turn off chat apps" → discovery message deleted, the entry goes
      (matched by uuid), `custom_components/ha_nova` removed, the bridge's
      device record revoked; off and on again → one entry, new secret
- [ ] `upgrade_off`: update from the previous App version without turning
      chat apps on → no `custom_components/ha_nova`, no discovery message, no
      `ha_nova` entry, no restart; paired computers keep working
- [ ] `app_update`: update from the previous chat-app App version while on →
      same entry, connector still works without turning on again (n/a for
      the first chat-app release: the previous App has no chat apps)
- [ ] `rollback`: an App build with the chat code but no staged bridge (the
      local-build rollback path) while on offers only [Turn off], and that
      finishes the cleanup
- [ ] `registry_reset`: NOVA page registry reset while on → chat apps work
      again, at the latest after an App restart (the bridge re-mints its
      credential before it starts)
- [ ] `clients` (maintainer, Cloud checklist): claude.ai web + phone app and
      ChatGPT web connect over Link, an unlock asks the linked phone (or a
      chat code), and turning off breaks both connectors

## 6. Home Assistant Link (formerly Home Assistant Cloud)

`version.json` is the release switch: `cloud_remote_enabled` plus a
non-empty, duplicate-free subset of `darwin`, `linux`, `windows` in
`cloud_remote_platforms` (empty while disabled). Shrinking the list is a
user-facing feature removal and a maintainer decision.

Runtime guard: official builds use the `cloudremote_official` build tag and
enable Cloud only when `bundle.json` carries an Ed25519 signature over the
exact binary SHA-256, version, OS, architecture, binary name, platform list,
and release source-tree SHA. Ordinary `go build` output is compile-time
disabled. The public key is compiled in; the private key exists only as the
`production` environment secret `HA_NOVA_CLOUD_RELEASE_SIGNING_KEY_PEM`. Key
rotation is a reviewed source change: generate offline, commit only the public
half, install the private PEM, verify an RC on every platform, retire the old
key. While Cloud is enabled, `min_relay_version` equals the App version in
`nova/config.yaml`. Every such rise also outdates the hosted demo's relay (built from
the provisioned ref): re-provision it with the release's final-tag commit
(for a train that changes the App: the App promote merge, never an RC landing)
(`docs/reference/hosted-demo.md`).

macOS signing secrets (`HA_NOVA_MACOS_CERTIFICATE_P12_BASE64`,
`HA_NOVA_MACOS_CERTIFICATE_PASSWORD`) live only in `production` and are
provisioned without touching the login Keychain:

```bash
bash scripts/release/provision-macos-signing-secrets.sh /absolute/path/developer-id.p12
```

**Per-release Cloud checklist** (every release with Cloud enabled; record
results in the release PR, no private Cloud URLs). Real-device rows repeat for
first support or after a change touching their path:

- [ ] `provenance`: `release.yml` bundle smokes green on every enabled OS
- [ ] `installed_relay_app` (a train that changes the App: after the promote
      merge, before the final tag): the real App runs the prebuilt image for the
      `nova/config.yaml` version (Supervisor log: download, no build) — or,
      while `image:` is absent, Supervisor's local build of the release commit
      — and reports that version
- [ ] `health` (same timing): reference smoke below returns `ha_ws_connected: true` and the expected App version
- [ ] `parity`: `/health`, `/ws`, `/core`, `/files`, `/backups` through real Cloud (transport changes)
- [ ] `stress_10000`: `internal-cloud-stress` on one reference OS (transport or stress-harness changes)
- [ ] `keyrings`: real happy path and fail-closed no-UI on each enabled OS (adapter changes: affected OS)
- [ ] `domains_mfa`: one real canonical Home Assistant Link OAuth flow
- [ ] `roles`: one real standard non-administrator binding
- [ ] `owner_no_code`: one real owner OAuth `cloud add` pairs with no code (Link owner pairing changes)
- [ ] `lifecycle`: `cloud add` → App restart/reinstall → CLI uninstall/reinstall → purge revokes the device
- [ ] `app_update_over_link` (a release that bumps the App, before updating
      it in the real home any other way): reached only over Home Assistant
      Link, `ha-nova check-update` names the App update with `ha-nova update`;
      `ha-nova update` in a terminal asks "Update the NOVA App now?", and yes
      installs it, waits through the App's restart, and ends with "The NOVA App
      is updated and works: v<new>" while Home Assistant shows that version.
      Any other end says so and names Settings → Apps → NOVA Relay → Update.
      Note how long the wait took
- [ ] `routing`: one real automatic fallback; `redirects_non_disclosure`: no credential in config, argv, logs, diagnostics, or AI-visible output
- [ ] `signing_and_update_matrix`: real install/update after installer, updater, signing, or native-authorization changes

Reference smoke (macOS/Linux; Unix provenance needs the installed layout under
`$HOME/.local/share/ha-nova`). Never copy the production `~/.config/ha-nova`
into the smoke HOME and never use the server name `default`: both would rotate
or revoke the production authorization.

```bash
SMOKE_HOME="$(mktemp -d)/home"; mkdir -p "${SMOKE_HOME}/.local/share"
tar -xzf ha-nova-installer-bundle-<os>-<arch>.tar.gz -C "${SMOKE_HOME}/.local/share"
BIN="${SMOKE_HOME}/.local/share/ha-nova/ha-nova"
SERVER_NAME="smoke-$(openssl rand -hex 4)"
HOME="${SMOKE_HOME}" "${BIN}" internal-cloud-release-check
HOME="${SMOKE_HOME}" "${BIN}" cloud add --server "${SERVER_NAME}" --url "https://<cloud-host>"
HOME="${SMOKE_HOME}" "${BIN}" relay health --server "${SERVER_NAME}" --via cloud
HOME="${SMOKE_HOME}" "${BIN}" cloud remove --server "${SERVER_NAME}" --yes
```

On Windows the install root resolves from the executable directory. The
dedicated Windows test machine keeps one standing, pre-authorized `smoke`
profile (#584) that is exempt from `cloud remove`; every other profile is
throwaway. From 0.26.0 (not rc1-rc3) every profile except `default` pairs
under its own device identity, so a throwaway `smoke-…` profile no longer
disconnects `default` or `smoke` on the same Relay. Still unsafe until `smoke`
is paired again by a fixed binary: pairing `default`, or any profile with an
older binary, drops `smoke`. Pairing `smoke` again means `cloud remove --server
smoke` plus `cloud add` (a maintainer step). A throwaway run that fails before
`cloud remove` leaves its device listed; revoke it on the NOVA page.

## 7. Release Channels and Post-Publish Verification

- `stable` = `vX.Y.Z`, the only normal public channel; `rc` = `vX.Y.Z-rcN`,
  tester-only, selected by exact version pinning
- normal install, `ha-nova check-update`, and `ha-nova update` target stable

Supported RC selection:

```bash
curl -fsSL https://raw.githubusercontent.com/markusleben/ha-nova/<rc-tag>/install.sh | HA_NOVA_VERSION=vX.Y.Z-rcN bash
ha-nova update --version vX.Y.Z-rcN   # installed runtime; plain `ha-nova update` returns to stable
```

Supported stable selection:

```bash
curl -fsSL https://raw.githubusercontent.com/markusleben/ha-nova/<stable-tag>/install.sh | HA_NOVA_VERSION=vX.Y.Z bash
```

```powershell
$env:HA_NOVA_VERSION = 'vX.Y.Z'
irm https://raw.githubusercontent.com/markusleben/ha-nova/<stable-tag>/install.ps1 | iex
```

After a final stable publish, merge the prepared site PR (see section 1; RCs
skip it), then run the commands above for the new tag and smoke
`ha-nova version`, `ha-nova check-update`, same-version `ha-nova update`, and
`ha-nova uninstall --yes`. For a final tag, check that
`https://registry.modelcontextprotocol.io/v0.1/servers/io.github.markusleben%2Fha-nova/versions/latest`
shows the new version.

## 8. Release Notes Style

Fixed headings: `New Features`, `What To Watch`, `Bug Fixes`.

- `What To Watch` is optional: only real behavior changes, breaking changes,
  or action-needed items
- short, concrete, user-visible outcomes; do not list every small fix
- bullet order is importance: the update notice shows one highlight, the
  first sentence of the FIRST `New Features` bullet (else `Bug Fixes`, else
  `What To Watch` / `Breaking Changes` / `Upgrade Notes`), so lead each
  bullet with a short bold sentence that works alone
- call out Windows installer/update/uninstall changes that affect real users
- stable release notes must publish tag-pinned install commands, never `main` bootstrap URLs
- legacy pre-Go installs run the dedicated legacy cleanup script, then reinstall
