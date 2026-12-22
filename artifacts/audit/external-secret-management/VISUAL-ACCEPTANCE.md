# Visual acceptance

Checked in Chromium against the production build served by Flow Server.

## Screens

| Screen | Result | Evidence |
| --- | --- | --- |
| Provider list | PASS | `evidence/screens/recheck3-providers-desktop-light-en.png`, `evidence/screens/recheck3-providers-mobile-dark-ru.png` |
| Create provider | PASS | `evidence/screens/02-provider-new__light-en-desktop.png`, `evidence/screens/empty-providers-create-light-en-1440.png` |
| Detail, rotation, mapping | PASS | `evidence/screens/recheck-03-provider-detail__light-en-desktop.png` |
| Network policy | PASS | `evidence/screens/recheck-02-network-policy__dark-ru-mobile.png` |
| External binding drawer | PASS | `evidence/screens/recheck-06-drawer-add-external__light-en-mobile.png`, `evidence/screens/recheck-05-drawer-edit-external__light-en-desktop.png` |
| Permission denied | PASS | reader sees the forbidden message on the list and Access denied on network policy: `evidence/screens/recheck-reader-01-providers-list__dark-ru-mobile.png`, `evidence/screens/recheck-reader-03-network-policy__light-en-desktop.png` |
| Loading | PASS | `evidence/screens/09-providers-list-loading-throttled__light-en-desktop.png` |
| Error | PASS | missing provider shows the scoped not-found message: `evidence/screens/08-provider-not-found__light-en-desktop.png` |
| Empty list | PASS | English light 1440 and Russian dark 390: `evidence/screens/empty-providers-light-en-1440.png`, `evidence/screens/empty-providers-dark-ru-390.png` |
| Dark/light, RU/EN, 1440 and 390 | PASS | browser pass covered those combinations |
| Secret list | PASS | `evidence/screens/secrets-dark-ru-desktop.png`, `evidence/screens/secrets-dark-ru-mobile.png` |

## Empty list

The Playwright database on `http://127.0.0.1:3000` had no secret providers. Signed in as the local administrator, the list showed the heading and `No secret providers in this organization.` The Russian dark mobile view showed `В этой организации нет провайдеров секретов.` Add provider opened the create form. The client secret field was empty. No provider was created during this check.

## Fixes made during this pass

- Network policy checkboxes are separate rows.
- The admin nav label is short enough to remain visible.
- Provider actions stay visible on a 390 px screen.
- Mapping form no longer pretends the saved mapping is `prod` and `/infrastructure`.
- External secrets say the value is held by the provider.
- A single mapping is selected in the create drawer.
- Organization, project settings, variables, and secrets pages keep an `h1` while loading or after an error.

A direct provider URL for a project reader returns the existing not-in-scope message. The list itself shows the permission message.

No client secret or secret value appeared on the checked screens.

CI browser on `b4306482341e52771e6ef3e89ef1fe8e85875980` passed 40 Playwright tests, including the viewport check. See `evidence/ci-b430648.txt`.
