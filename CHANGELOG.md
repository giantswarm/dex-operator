# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Metric `dex_operator_idp_provider_failing`, 1 while a provider's last reconcile failed and 0 once it succeeds, so a provider that keeps failing can be alerted on.

### Fixed

- A provider that fails no longer discards what the other providers did in the same reconcile. Their connectors are written to the dex config secret, no stored connector is removed while a provider is failing, and the reconcile still returns the error and is retried. Before, a rotated Entra ID client secret was lost when a later provider, such as GitHub, was unreachable, so dex kept a deleted secret and the operator rotated it again on every reconcile.
- A provider with an unknown owner is rejected before any provider changes its app.

## [0.23.1] - 2026-12-14

### Fixed

- Entra ID: on a rerun, setup asks for missing admin consent and waits instead of failing.
- Entra ID: consent messages link the portal by app ID, so they work when the tenant ID is masked.

## [0.23.0] - 2026-11-26

### Fixed

- Entra ID: the `dex-operator-<installation>` app is created with a reply URL, and the admin consent URL passes it, so the URL no longer fails with `AADSTS500113`.
- Entra ID: creating the `dex-operator-<installation>` app waits up to 15 minutes for admin consent, and fails with the portal steps instead of returning credentials that cannot work. An existing app without any of its application permissions consented fails the same way.
- Entra ID: credential rotation in the operator pod only adds a secret to the existing `dex-operator-<installation>` app. It no longer creates the app or waits for consent when the app is missing, and fails instead.

## [0.22.0] - 2026-11-19

### Changed

- This release aggregates all changes from release candidate 0.22.0-rc.1.
- Write `oidc.giantswarm.connectors` and `oidc.customer.connectors` as a map keyed by connector id when the target runs dex-app 3.5.0 or later (a HelmRelease's last release, both the requested and the deployed version of an App), and as a list otherwise. A managed Secret in the other shape is rewritten without rotating credentials. Rolling back to 0.21.0 rewrites maps as lists; earlier versions cannot read a map.
- On a target that gets a map, user connectors under the same owner no longer stop reconciliation when they are map entries, or `connectors.<id>` target paths, of ids dex-operator does not manage. A list, `null`, a value replacing the whole `connectors` key, or an entry with a managed id still does.

## [0.22.0-rc.1] - 2026-11-19

### Changed

- Write `oidc.giantswarm.connectors` and `oidc.customer.connectors` as a map keyed by connector id when the target runs dex-app 3.5.0 or later (a HelmRelease's last release, both the requested and the deployed version of an App), and as a list otherwise. A managed Secret in the other shape is rewritten without rotating credentials. Rolling back to 0.21.0 rewrites maps as lists; earlier versions cannot read a map.
- On a target that gets a map, user connectors under the same owner no longer stop reconciliation when they are map entries, or `connectors.<id>` target paths, of ids dex-operator does not manage. A list, `null`, a value replacing the whole `connectors` key, or an entry with a managed id still does.

## [0.21.0] - 2026-11-17

### Added

- Add `architecture`, `nodeSelector` and `tolerations` values so dex-operator can run on arm64 node pools.

### Changed

- This release aggregates all changes from release candidate 0.21.0-rc.1.
- Read managed `oidc.giantswarm.connectors` and `oidc.customer.connectors` as a list or as a map keyed by connector id, and write them as a list. A managed Secret holding a map is rewritten as a list without rotating credentials.
- Update Kubernetes modules to v0.37, controller-runtime to v0.25 and the Flux helm-controller API to v1.7.
- Depend on the `sigs.k8s.io/cluster-api/api` module v1.14 instead of `sigs.k8s.io/cluster-api` v1.11, for the same `core/v1beta2` types.

## [0.21.0-rc.1] - 2026-11-16

### Changed

- Read managed `oidc.giantswarm.connectors` and `oidc.customer.connectors` as a list or as a map keyed by connector id, and write them as a list. A managed Secret holding a map is rewritten as a list without rotating credentials.
- Update Kubernetes modules to v0.37, controller-runtime to v0.25 and the Flux helm-controller API to v1.7.
- Depend on the `sigs.k8s.io/cluster-api/api` module v1.14 instead of `sigs.k8s.io/cluster-api` v1.11, for the same `core/v1beta2` types.

### Added

- Add `architecture`, `nodeSelector` and `tolerations` values so dex-operator can run on arm64 node pools.

## [0.20.0] - 2026-11-10

### Changed

- Add and remove the HelmRelease finalizer with a patch. dex-operator no longer has `update` permission on HelmReleases.

### Fixed

- Fix ARM64 images.
- Only grant workload cluster admin to groups bound to the `cluster-admin` ClusterRole in the cluster namespace.
- Stop managing a dex instance only when user config sets connectors for an owner that dex-operator also manages. Before, any `connectors` key made dex-operator delete its own connectors.
- Never change `spec.valuesFrom` on a HelmRelease. Its manifest has to reference `<name>-default-dex-config`.
- On a HelmRelease, keep the dex config secret when user connectors clash, so the release doesn't fail on a missing `valuesFrom` source.
- Delete the dex config secret and identity provider apps when a HelmRelease that doesn't reference the secret is deleted.

## [0.19.0] - 2026-10-08

### Changed

- Build the Azure Graph client from `msgraph-sdk-go-core` and the `applications` package only.

## [0.18.6] - 2026-09-30

### Fixed

- Refuse a provider configuration in which two providers share a Dex connector ID, set with `dexConnectorId` or derived from owner and type; Dex would otherwise serve only one of them.

## [0.18.5] - 2026-09-30

### Fixed

- Publish the fix of 0.18.3 and 0.18.4, whose charts were never published: their tag pipelines timed out pushing the image to the Aliyun mirror. The image is now mirrored to Aliyun by a separate `sync-china-registry` job, so the chart no longer waits for it.

## [0.18.4] - 2026-09-30

### Fixed

- Publish the fix of 0.18.3, whose image and chart were never fully published: the tag pipeline's multi-arch image push timed out, so the chart never reached the catalog.

## [0.18.3] - 2026-09-30

### Fixed

- A rotation of the operator's own Azure credentials no longer drops a simple provider's `dexConnectorId` from the `dex-operator-credentials` secret. The renewal now reads and writes the secret with the operator's credential type, so every field it knows survives the rewrite, and an empty description is no longer written back.

## [0.18.2] - 2026-09-29

### Fixed

- Publish the fixes of 0.18.1, whose image and chart were never built: the dependency scan matched a grpc v1.84.0 vulnerability that v1.84.0 already fixes, and the match is now ignored until 2026-12-31.

## [0.18.1] - 2026-09-29

### Fixed

- Deleting a dex `HelmRelease` while an `App` CR with the same name exists, or the other way round, no longer deletes the identity provider apps and the dex config secret the remaining one uses. The deleted one only removes its finalizer and hands the secret's controller reference to the remaining one, so its connectors keep their client IDs. Before, the remaining one re-created the apps with new client IDs, and a running dex kept the deleted ones until restarted. An `App` CR deleted while its `HelmRelease` exists no longer keeps its finalizer forever.
- A configured `dexConnectorId` must start with the prefix of its owner (`customer-` or `giantswarm-`). The ID is the prefix of the connector's groups, so a provider could otherwise take the ID of another owner's connector. A provider whose `dexConnectorId` lacks the prefix is refused on upgrade, so check any ID set since 0.18.0.

## [0.18.0] - 2026-09-27

### Added

- Add optional `dexConnectorId` to the simple provider, set per provider next to `name` (`oidc.<owner>.providers[].dexConnectorId`, outside `credentials`): the Dex connector ID for that provider. Without it the ID stays `<owner>-simple-<connectorType>`, which two simple providers of one owner and connector type (e.g. two OIDC federation connectors) share: Dex then serves only one of them at `/auth/<id>`, and a change to the other is never written. The ID must match `^[a-zA-Z][a-zA-Z0-9_-]*$`. It is a new field, so no existing connector changes its ID (and the prefix of its groups) until its provider sets it; a `connectorId` or `dexConnectorId` inside `credentials` stays ignored.

### Fixed

- The `helm.sh/chart` label is valid for any chart version. The label is `<name>-<version>` cut to 63 characters, and the cut of a long version (a branch build's `X.Y.Z-dev.<branch>.<date>.<time>.h<sha7>`, or the `<tag>+<digest>` helm-controller installs) could end in `.`, `_` or `--.`, which the API server refuses for every labelled object; the whole run of `-`, `.` and `_` at the ends of the cut is now trimmed. `hack/verify-chart.sh` renders the label for such versions, and the new `chart` workflow runs it with `helm lint` on every change.

## [0.17.0] - 2026-09-02

### Added

- Add optional `preferred-email-domain` credential key to the GitHub provider. When set, the rendered connector config carries `preferredEmailDomain`, making dex (>= v2.36.0) release the user's verified email on that domain instead of the GitHub primary email. Unset means unchanged behavior.
- Add optional `teams` credential key to the GitHub provider: a comma-separated list of team slugs rendered as the connector's team filter. Dex then admits a user who is a member of ANY listed team, and the groups claim carries the user's memberships among the listed teams. When set, `teams` takes precedence over the single `team` key; older operator versions ignore the new key, so credentials carrying both deploy safely in any order. When both keys are set, the `team` value must be included in `teams` — otherwise the credential is rejected as invalid, since operator versions without `teams` support would render a filter missing that team. The single `team` key on its own keeps its exact behavior.

### Fixed

- Fix broken build on `main` by migrating both `go-github` client constructions to the v88 API, which returns `(*Client, error)` and takes option functions instead of an `*http.Client`.
- Send a distinctive `User-Agent` (`giantswarm-dex-operator go-github/<version>`) on GitHub API requests instead of go-github's generic default, as the GitHub API asks integrations to do.
- Set a 30s request timeout on both GitHub HTTP clients. Neither had one: `http.DefaultTransport` bounds dial and TLS handshake but not the overall request, and go-github builds a bare `http.Client` when given no options, so a stalled response could block the reconciler indefinitely. Two of the `Apps.Get` calls pass `context.Background()`, so the client timeout is their only deadline.

## [0.16.2] - 2026-03-26
### Added

- Add support for Flux HelmRelease as a dex-app target, in addition to the existing App CR target.
- Add warning log when a Flux-managed HelmRelease does not reference the dex config secret in `spec.valuesFrom`.

### Changed

- For Flux-managed HelmReleases (identified by `kustomize.toolkit.fluxcd.io` labels), dex-operator no longer modifies `spec.valuesFrom`.

## [0.16.1] - 2026-02-03

### Fixed

- Add missing RBAC for `apps/finalizers` and `helmreleases/finalizers` subresources to allow setting `blockOwnerDeletion` on owned secrets.
- Fix wrong API group `application.giantswarm.io.giantswarm` in kubebuilder RBAC manifests.

## [0.16.0] - 2026-02-26

### Changed

- Bump CAPI dependency and use v1beta2 core APIs

## [0.15.0] - 2026-02-23

### Added

- Add extra RBAC for `helmreleases`.

## [0.14.2] - 2026-02-20

### Added

- Add `io.giantswarm.application.audience` and `io.giantswarm.application.managed` chart annotations for Backstage visibility.

### Changed

- Migrate chart metadata annotations to OCI-compatible format.

## [0.14.1] - 2026-01-30

### Changed

- Build with up-to-date pipelines.

## [0.14.0] - 2025-07-31

### Added

- Add "selfrenewal" functionality for `azure` credentials

## [0.13.0] - 2025-06-23

### Changed

- Update to Go 1.24 and latest libaries
- Change connector display names from "Azure AD" to "Entry ID"
- Resolve updated code linter findings.

## [0.12.4] - 2025-03-05

### Fixed

- fix issue with image registry parsing

## [0.12.3] - 2025-03-05

### Added

- Add support for hostAliases on Chart level

### Changed

- Change ownership to Team Shield

### Fixed

- Disable zap logger development mode to avoid panicking

## [0.12.2] - 2024-07-25

### Fixed

- Fixes critical CVEs in dex library in https://github.com/giantswarm/dex-operator/pull/110

## [0.12.1] - 2023-12-06

### Changed

- Configure `gsoci.azurecr.io` as the default container image registry.

## [0.12.0] - 2023-12-05

### Added

- Add customer write-all groups to auth-configmap

### Removed

- Remove secret migration code

## [0.11.0] - 2023-11-28

### Added

- Add `simple` provider for default access.

## [0.10.1] - 2023-10-24

### Fixed

- Look for Cluster in organization namespace in vintage MCs

### Added

- Add option to `setup` to use credentials as base64 encoded variables.

## [0.10.0] - 2023-10-02

### Changed

- Propagate `global.podSecurityStandards.enforced` value set to `false` for PSS migration

## [0.9.0] - 2023-09-14

### Changed

- Changed GitHub connector config to include `teamNameField: slug` by default.

## [0.8.0] - 2023-08-02

### Added

- Add api server port to auth configmap

## [0.7.0] - 2023-07-12

## [0.6.0] - 2023-07-11

### Added

- Create auth configmap containing MC name and admin group info

## [0.5.2] - 2023-07-04

### Changed

- Update deployment to be PSS compliant.

### Added

- Add icon to Chart.yaml.

## [0.5.1] - 2023-06-02

### Added

- Add team label.

## [0.5.0] - 2023-05-31

### Added

- Add functionality to delete all app registrations for an installation to providers.

## [0.4.0] - 2023-05-23

### Added

- Use dex app name specific naming pattern for dex config secret and add migration code for old naming pattern.

## [0.3.6] - 2023-05-17

### Added

- Add predicate to app controller that recognizes MC dex app even before the `app.kubernetes.io/name` label was set.

## [0.3.5] - 2023-05-10

### Changed

- Allow user configmaps for dex app as long as no connectors are defined.

### Removed

- Stop pushing to `openstack-app-collection`.

## [0.3.4] - 2023-04-04

### Fixed

- Fix bug in azure provider when update of redirect URI array fails.

## [0.3.3] - 2023-03-29

### Fixed

- Fix bug where credential creation fails when parent directory is missing.
- Omit empty fields in credential creation.

### Changed

- Replace credential creation script with `opsctl create dexconfig`.

## [0.3.2] - 2023-03-23

### Changed

- Push to vsphere and cloud-director app collection.
- Don't push to openstack app collection.
- Move issuer address computation into its own function.

## [0.3.1] - 2023-03-22

### Changed

- Make dex operator modules exportable

## [0.3.0] - 2023-03-20

### Added

- Add credential creation, update and cleanup functionality to github provider
- Add `setup` package with functionality to create dex-operator credentials
- Add credential creation, update and cleanup functionality to azure provider
- Add github provider

## [0.2.0] - 2023-02-27

### Added

- Add use of runtime/default seccomp profile.

### Changed

- Rotate azure credentials 10 days before expiry
- Added a new config parameter for issuer address
- Adjusted creation of callback URL to prefer issuer address over base domain if possible
- Allowed more volumes in the PSP to sync with restricted.

## [0.1.4] - 2022-12-21

### Added

- Add prometheus metrics about dex-app registrations on identity providers

### Changed

- Do not reconcile dex apps that have a user configmap specified and remove configuration in that case. This is to prevent a bug where connectors can be overwritten.
- Omit empty lists of connectors from marshalled OIDC owner data

## [0.1.3] - 2022-12-07

### Changed

- Push to CAPI provider app collections
- Allow empty list of providers
- Raise memory usage limit to 500Mi

## [0.1.2] - 2022-12-06

### Changed

- Push to kvm app collection.
- Push to aliyun

## [0.1.1] - 2022-12-06

### Changed

- Improve `README.md`
- Push to aws and azure app collections.

## [0.1.0] - 2021-12-15

### Added

- Added the script that was used to create dex-operator credentials.
- Added update logic and key rotation for identity providers.
- Added finalizer management for default dex config secret.
- Added `README.md`.
- Added azure active directory provider.
- Added initial implementation of the dex operator.

[Unreleased]: https://github.com/giantswarm/dex-operator/compare/v0.23.1...HEAD
[0.23.1]: https://github.com/giantswarm/dex-operator/compare/v0.23.0...v0.23.1
[0.23.0]: https://github.com/giantswarm/dex-operator/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/giantswarm/dex-operator/compare/v0.22.0-rc.1...v0.22.0
[0.22.0-rc.1]: https://github.com/giantswarm/dex-operator/compare/v0.21.0...v0.22.0-rc.1
[0.21.0]: https://github.com/giantswarm/dex-operator/compare/v0.21.0-rc.1...v0.21.0
[0.21.0-rc.1]: https://github.com/giantswarm/dex-operator/compare/v0.20.0...v0.21.0-rc.1
[0.20.0]: https://github.com/giantswarm/dex-operator/compare/v0.19.0...v0.20.0
[0.19.0]: https://github.com/giantswarm/dex-operator/compare/v0.18.6...v0.19.0
[0.18.6]: https://github.com/giantswarm/dex-operator/compare/v0.18.5...v0.18.6
[0.18.5]: https://github.com/giantswarm/dex-operator/compare/v0.18.4...v0.18.5
[0.18.4]: https://github.com/giantswarm/dex-operator/compare/v0.18.3...v0.18.4
[0.18.3]: https://github.com/giantswarm/dex-operator/compare/v0.18.2...v0.18.3
[0.18.2]: https://github.com/giantswarm/dex-operator/compare/v0.18.1...v0.18.2
[0.18.1]: https://github.com/giantswarm/dex-operator/compare/v0.18.0...v0.18.1
[0.18.0]: https://github.com/giantswarm/dex-operator/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/giantswarm/dex-operator/compare/v0.16.2...v0.17.0
[0.16.2]: https://github.com/giantswarm/dex-operator/compare/v0.16.1...v0.16.2
[0.16.1]: https://github.com/giantswarm/dex-operator/compare/v0.16.0...v0.16.1
[0.16.0]: https://github.com/giantswarm/dex-operator/compare/v0.15.0...v0.16.0
[0.15.0]: https://github.com/giantswarm/dex-operator/compare/v0.14.2...v0.15.0
[0.14.2]: https://github.com/giantswarm/dex-operator/compare/v0.14.1...v0.14.2
[0.14.1]: https://github.com/giantswarm/dex-operator/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/giantswarm/dex-operator/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/giantswarm/dex-operator/compare/v0.12.4...v0.13.0
[0.12.4]: https://github.com/giantswarm/dex-operator/compare/v0.12.3...v0.12.4
[0.12.3]: https://github.com/giantswarm/dex-operator/compare/v0.12.2...v0.12.3
[0.12.2]: https://github.com/giantswarm/dex-operator/compare/v0.12.1...v0.12.2
[0.12.1]: https://github.com/giantswarm/dex-operator/compare/v0.12.0...v0.12.1
[0.12.0]: https://github.com/giantswarm/dex-operator/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/giantswarm/dex-operator/compare/v0.10.1...v0.11.0
[0.10.1]: https://github.com/giantswarm/dex-operator/compare/v0.10.0...v0.10.1
[0.10.0]: https://github.com/giantswarm/dex-operator/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/giantswarm/dex-operator/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/giantswarm/dex-operator/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/giantswarm/dex-operator/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/giantswarm/dex-operator/compare/v0.5.2...v0.6.0
[0.5.2]: https://github.com/giantswarm/dex-operator/compare/v0.5.1...v0.5.2
[0.5.1]: https://github.com/giantswarm/dex-operator/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/giantswarm/dex-operator/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/giantswarm/dex-operator/compare/v0.3.6...v0.4.0
[0.3.6]: https://github.com/giantswarm/dex-operator/compare/v0.3.5...v0.3.6
[0.3.5]: https://github.com/giantswarm/dex-operator/compare/v0.3.4...v0.3.5
[0.3.4]: https://github.com/giantswarm/dex-operator/compare/v0.3.3...v0.3.4
[0.3.3]: https://github.com/giantswarm/dex-operator/compare/v0.3.2...v0.3.3
[0.3.2]: https://github.com/giantswarm/dex-operator/compare/v0.3.1...v0.3.2
[0.3.1]: https://github.com/giantswarm/dex-operator/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/giantswarm/dex-operator/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/giantswarm/dex-operator/compare/v0.1.4...v0.2.0
[0.1.4]: https://github.com/giantswarm/dex-operator/compare/v0.1.3...v0.1.4
[0.1.3]: https://github.com/giantswarm/dex-operator/compare/v0.1.2...v0.1.3
[0.1.2]: https://github.com/giantswarm/dex-operator/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/giantswarm/dex-operator/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/giantswarm/dex-operator/releases/tag/v0.1.0
