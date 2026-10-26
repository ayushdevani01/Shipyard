# GitHub integration: strict permission split

Approved by the user on 2026-10-25. No CI/CD or automatic publishing.

## Product flows

- **Identity:** GitHub sign-in reads public identity only; no private email or repository scopes. Shipyard uses its existing API-owned HttpOnly session cookie with state and PKCE. Repository authorization is separate from login.
- **Import:** a dedicated GitHub App requests Metadata read and Contents read. Users install it for selected repositories. Shipyard rejects all-repository installations and narrows each installation token to the single selected repository with Contents read.
- **Publish:** a separate, explicitly authorized GitHub App requests Metadata read, Contents write, and Repository creation write. No Administration, Actions, Workflows, Issues, organization management or installation-management permissions. New repositories default to private. Publishing existing repositories is an explicit action, not an automatic effect of chat or import.

GitHub App permissions are static, so a single read/write app was rejected: it would ask import-only users for write permission. Identity uses a zero-permission GitHub App's OAuth flow so all registrations can use GitHub's manifest setup without broad classic OAuth scopes.

## Security boundaries

GitHub numeric identity must match the signed-in Shipyard user. A browser-supplied installation or repository ID is not authorization. Revalidate user-accessible installations, app identity, selected-repository mode and repository membership on the server. No developer CLI/connector credentials are reused for product users.

App private keys/client secrets stay on the API host. User access/refresh tokens are encrypted in the control-plane store; they never enter project files, preview processes, agent prompts, browser storage or responses. Installation tokens are short-lived and one-repository scoped. Revoked/expired access fails closed; no fallback to personal tokens, developer credentials or broader permissions.

Initial callbacks use `http://127.0.0.1:3100`; production URLs/HTTPS will be configured before public launch. App registration and installation require explicit user approval. The local no-login playground is not proof of production OAuth or repository authorization.

## Scope

Keep the Go control plane and shadcn UI. Implement bounded repository import and explicit publication, with no force pushes or silent overwrite of remote work. Existing legacy manual installation-ID routes must not bypass the new authorization boundary. LaunchPad remains deferred. Imported apps initially must satisfy the existing Next.js preview contract.

## References checked 2026-10-25

- [GitHub App user authorization and PKCE](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app)
- [Repository creation permission, introduced 2026-10-13](https://github.blog/changelog/2026-10-13-github-app-improvements-for-least-privilege-and-management/)
- [Selected-repository installations](https://docs.github.com/en/apps/using-github-apps/installing-your-own-github-app)
