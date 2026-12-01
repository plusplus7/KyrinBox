## ADDED Requirements

### Requirement: Traceable embedded browser artifacts
A console release candidate SHALL identify its source commit and tree, pinned build tools and dependencies, build instructions and SHA-256 hashes of shipped web assets, including both WASM binaries and their loaders. Independent verification SHALL compare a clean source build with the embedded artifacts and run browser interoperability against the exact served bytes. Candidate provenance SHALL account for VCS build metadata and any retained binary through reproducible evidence.

#### Scenario: Verify the browser bundle from a clean checkout
- **WHEN** a reviewer rebuilds both WASM components from pinned source inputs
- **THEN** the manifest identifies the selected bytes and explains any comparison difference with reproducible evidence
- **AND** the server serves assets matching the manifest and those bytes pass the browser interoperability suite

### Requirement: Recoverable schema upgrade
An upgrade from schema 2 to schema 3 SHALL depend on a verified schema-2 snapshot created before any migrator opens the source. The upgrade procedure SHALL identify a tested compatible server and matching embedded assets for rollback, and a separate offline snapshot recovery path subject to the same authorization and anti-reuse gates as other restores.

#### Scenario: A schema-2 snapshot is accepted before migration
- **WHEN** the quiesced source is backed up and the snapshot is considered for use
- **THEN** both databases report schema 2, the snapshot includes committed WAL data, and the snapshot passes both `PRAGMA integrity_check` and `PRAGMA foreign_key_check` without errors
- **AND** the backup command reports success only after syncing the verified snapshot file and the final destination directory entry

#### Scenario: The pre-migration snapshot fails
- **WHEN** a snapshot destination is unusable, either integrity check fails, or the backup cannot confirm durable publication
- **THEN** migration does not start and the source remains usable by the supported schema-2 binary
- **AND** output from the failed attempt is ineligible as a verified backup

#### Scenario: Rollback after schema-3 activation
- **WHEN** the schema-3 candidate must be rolled back
- **THEN** the rollback uses a schema-3-compatible server and its matching assets
- **AND** any fallback to a schema-2 snapshot uses a separate destination and applies the snapshot recovery requirements before reopening affected operations

### Requirement: Preserve one-time share anti-reuse across snapshot recovery
Snapshot recovery, including rollback using a snapshot, SHALL preserve the `one-time-sharing` prohibition on reusing previously accepted share IDs. If completeness of the share ID history since the snapshot cannot be established, affected share creation SHALL remain closed until an approved recovery has been verified to preserve that guarantee.

#### Scenario: Restore with complete share ID history
- **WHEN** a synthetic recovery reconciles complete share ID history and resumes creation
- **THEN** IDs first accepted before the snapshot and IDs first accepted after it are both rejected for reuse
- **AND** the original receipts remain unavailable and a new ID can be created and claimed once

#### Scenario: Restore with incomplete share ID history
- **WHEN** a synthetic recovery cannot establish completeness of the share ID history since the snapshot
- **THEN** affected creation remains closed for both previously used and fresh IDs
- **AND** creation can resume only after approved recovery has been verified to preserve anti-reuse

### Requirement: Approved operational and performance contracts
Candidate acceptance SHALL record owner decisions and synthetic verification for restore authorization, retention and capacity, supported QQ configurations, proxy quota attribution, and repeat Receive performance. Approval of the plan SHALL leave implementation, publication and production activation subject to their corresponding authorization. Applicable canonical contracts SHALL reflect the selected guarantees before implementation of those policy changes.

#### Scenario: Evaluate an operational decision
- **WHEN** an operational or performance contract has been selected
- **THEN** the candidate record links its approval, scoped behavior and local test evidence
- **AND** unresolved decisions and any approved scope exclusions are listed explicitly at review

### Requirement: Integrated product and catalog acceptance
The release review SHALL bind the console and published standalone catalog to a clean pinned source tree and verify both in that integration. Review evidence SHALL record the product and catalog test results, the disposition of admin coverage and fresh independent design and code verdicts. Any subsequently authorized hosted check SHALL identify the exact reviewed candidate.

#### Scenario: Review a local integrated candidate
- **WHEN** the console candidate and the published standalone catalog have been combined in an authorized local integration
- **THEN** the review record identifies the pinned base, commit, tree and artifact manifest and includes product, catalog and admin-scope results
- **AND** the reviewers record outstanding external gates separately from the tests they executed
