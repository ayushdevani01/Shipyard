# GitHub setup

The product uses three GitHub Apps. Repository permissions are never attached to basic sign-in.

Registered on `ayushdevani01` for local testing on 2026-10-25:

- [Identity: shipyard-identity-local-dd882d](https://github.com/settings/apps/shipyard-identity-local-dd882d), App ID `5468724`.
- [Import: shipyard-import-local-27c897](https://github.com/settings/apps/shipyard-import-local-27c897), App ID `5468729`.
- [Publish: shipyard-publish-local-c6ef2e](https://github.com/settings/apps/shipyard-publish-local-c6ef2e), App ID `5468736`.

GitHub's App metadata confirms the permissions below and zero subscribed events. Repository installations are separate and have not been granted by this setup.

| App | Permissions | When used |
| --- | --- | --- |
| Identity | Public profile only; no requested scopes or repository permissions | Sign-in |
| Import | Contents read, Metadata read | User chooses Import from GitHub |
| Publish | Contents write, Metadata read, Repository creation write | User chooses Publish to GitHub |

GitHub added the narrower `repository_creation:write` permission on [2026-10-13](https://github.blog/changelog/2026-10-13-github-app-improvements-for-least-privilege-and-management/). Administration, Workflows, Actions, and installation-management access are not requested.

## Register local Apps

1. Run `node scripts/setup-github.mjs` from the repository root.
2. Open `http://127.0.0.1:4311` directly in a browser signed in to the GitHub account that will own the Apps.
3. Register Identity, Import, and Publish separately. Review the permissions on GitHub before creating each App. No installation, repository access, or publishing happens during registration.
4. The loopback helper exchanges each manifest code and writes keys and client secrets directly to ignored `.shipyard/github.env` and `.shipyard/github-apps/`. It does not display credentials in the browser or logs. It generates separate random session and envelope-encryption keys for this local profile. Keep these files private and backed up; do not rotate the envelope key without migrating stored ciphertext.
5. Stop the existing local stack using its printed PIDs. Run `./scripts/dev-local.ps1 -GitHubAuth`. The default command without that switch continues to use the no-login playground.
6. Stop the setup server with Ctrl+C when registration is finished. It is not a production service.

Registrations are public so other GitHub users can install them; this does not make any repository public. The local helper is intentionally bound to loopback, verifies Host, a random form token and an HttpOnly cookie, and rejects conflicting Origin headers. Embedded browsers that do not preserve normal form navigation may require Chrome or Edge.

## Use repository access

Sign in to Shipyard through Identity. On the dashboard choose **Import from GitHub**, or inside a project choose **GitHub** for publishing. Each dialog links to installation and OAuth authorization for its own App. GitHub supports **Only select repositories** and **All repositories**. Shipyard lists repositories that both the installation and your connected account can access. Each import or publish operation receives an installation token scoped to the repository you choose.

After installing or changing selected repositories, return to Shipyard and reopen the dialog to refresh the list. Connection must use the same numeric GitHub account as the Shipyard session. Organization approval and SSO requirements still apply. Import supports selected repositories in user or organization installations; creating a new repository initially supports only the signed-in personal account.

Disconnect removes the encrypted connection from Shipyard. GitHub grants can also be revoked or uninstalled through GitHub settings. API calls revalidate live access, and a revoked grant fails closed. Import authorization never enables publishing. No developer `gh`, connector token, PAT, or broad classic OAuth `repo` fallback is used by product requests.

## Import contract

Import copies the default branch's source into a new project. It does not clone Git history. Initially the root must contain a Next.js `package.json` with a `dev` script. Monorepos, Git LFS, symlinks and submodules are not supported. Limits are 2,000 files, 2 MB per file, and 25 MB total; truncated GitHub trees are rejected.

Credential files, agent state, dependency/build output and GitHub workflows are excluded. The imported project gets a local `.env` from Shipyard's project setup; that file is excluded from publication. Import does not overlay the starter template or overwrite another workspace. Imported source does not automatically gain the starter template's source-aware element-picker instrumentation yet.

Starting an imported project runs its scripts. The current local profile is for trusted repositories on the developer's machine; production isolation remains required before accepting arbitrary users' code.

## Publish contract

Publishing explicitly sends saved, filtered workspace files to the chosen repository's default branch. It updates matching paths and preserves remote files that are absent from the workspace; it is not a destructive Git mirror. Secrets, agent state, build output and GitHub workflows are excluded. Imported executable-mode bits are not preserved by the source-copy/export flow.

The dialog loads the target head before confirmation. The server compares it again and uses a non-force ref update, so intervening remote work causes a conflict. Empty repository initialization uses GitHub's Contents API. New repositories default to private and are initialized by GitHub. If a new repository is created but is not accessible through the selected-repository installation, the response reports that partial result and asks the user to select it in GitHub before retrying; it never widens installation permissions itself.

## Operations

OAuth uses state, PKCE and short-lived expiring user tokens with rotating refresh tokens. Token bundles are envelope encrypted in a separate owner-and-purpose store. Installation tokens are minted for exactly one repository and the required Contents level, then remain in API memory. Repository credentials never enter the agent workspace, prompt, preview process or browser storage.

The current token-refresh and OAuth-flow coordination is in-process. Before running multiple API replicas, add a shared OAuth-flow store and distributed refresh synchronization or transactional compare-and-swap. The file store is single-process development storage.

Production requires public HTTPS callbacks and separate dashboard/preview hostnames. Ports alone are different browser origins but do not isolate cookies by hostname. Keep GitHub keys out of sandbox hosts, configure real KMS, and move control-plane persistence to durable infrastructure before public launch. LaunchPad integration and CI/CD are outside this change.

## Verification scope

Automated tests cover real HTTP handlers with a mock GitHub server: identity-only scope, state/PKCE, account binding, encrypted persistence, rotating refresh tokens, independent import/publish grants, repository selection, revocation, ownership checks, filtering, private creation and stale-head publication. File-store reconnection, workspace import/export and child-process environment isolation have additional tests.

Live on 2026-10-25: all three Apps were registered, GitHub metadata confirmed their exact permissions and zero events, and Identity OAuth reached the signed-in dashboard. The Import dialog showed separate installation and account-connection actions. No repository installation or external publication was performed. Real import/publish remains to be exercised using a repository the user explicitly selects; mocked tests do not establish that live flow.

Reference: [GitHub App manifest registration](https://docs.github.com/en/apps/sharing-github-apps/registering-a-github-app-from-a-manifest), [user access tokens](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app).


## Enable the production Publish App without replacing other settings

The Import and Publish Apps require separate private keys. Verify a new key
against its own App ID before installing it; an Import key cannot authenticate
the Publish App. Keep both keys in ignored `.shipyard/github-apps/`.

Run the narrow updater with the Publish key and existing local App metadata:

```powershell
./scripts/configure-github-publish.ps1 -PublishKeyFile .shipyard/github-apps/<publish-app-key>.pem
```

The script checks the AWS account, stores the key as an encrypted SSM parameter,
and merges only `GITHUB_PUBLISH_*` into the existing API env. Session, database,
Import App, encryption, and LaunchPad settings remain intact. The API host must
then run its current `render-env.sh` and restart `shipyard-api`, or install the
next backend release. Never commit the PEM, `.env`, or rendered configuration.

The production callback is
`https://ship-yard.page/api/v1/github/publish/callback`; it must be registered on
the Publish App. The frontend is hosted by Vercel and rewrites `/api` to the
public AWS API origin. AWS releases install backend code, starter sources, and
built starter demos; Vercel deploys the dashboard independently.
