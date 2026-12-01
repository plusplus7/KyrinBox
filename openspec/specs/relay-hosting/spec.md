# relay-hosting Specification

## Purpose

Operate a self-hosted ciphertext relay over ordinary outbound HTTPS connections with persistent storage, bounded anonymous use and explicit retention behavior.

## Requirements

### Requirement: Self-hosted relay connectivity
The service SHALL work without peer inbound ports, NAT traversal or simultaneous peer connectivity. Clients SHALL support a configured default HTTPS instance and receipt-embedded instance addresses. Accounts SHALL be local to an instance, with no automatic cross-instance federation.

#### Scenario: Separate private networks
- **WHEN** sender and receiver can each reach the same configured HTTPS service but cannot reach each other
- **THEN** upload and later receipt succeed through the service alone

### Requirement: Safe instance selection
Clients SHALL display the destination instance for an external receipt, require confirmation when switching from the configured instance, and SHALL NOT forward account credentials across origins or follow cross-origin claim redirects. Production SHALL require HTTPS; explicit development mode SHALL be restricted to loopback.

#### Scenario: Malicious redirect
- **WHEN** a share endpoint redirects a claim to another origin
- **THEN** the client refuses the redirect without sending its claim credential to the new origin

### Requirement: Persistent ciphertext and atomic state
Acknowledged entries, envelopes and share state SHALL survive restart. Concurrent claims, deletion and grants SHALL be transactional so consumed or deleted objects cannot reappear through races.

#### Scenario: Restart after upload
- **WHEN** the service restarts after acknowledging upload persistence
- **THEN** an unexpired share or undeleted inbox entry remains retrievable under its original rules

### Requirement: Cleanup and retention separation
The service SHALL physically purge expired or consumed share payloads within a documented cleanup interval, while retaining undeleted inbox entries without TTL. Backup retention SHALL be documented separately and SHALL NOT be represented as immediate erasure of all copies.

#### Scenario: Cleanup pass
- **WHEN** the cleanup job runs with expired shares and old permanent inbox entries present
- **THEN** only eligible share payloads are purged and inbox entries remain

### Requirement: Bounded uploads and confidential operations
Operators SHALL configure text/ciphertext size limits, account quotas, anonymous creation/claim rate limits and total storage limits. Oversized or over-quota requests SHALL fail explicitly. Logs, telemetry and error reports SHALL exclude plaintext, private keys, passphrases, complete receipts and bearer credentials.

#### Scenario: Anonymous quota exhaustion
- **WHEN** an anonymous caller exceeds its rate or storage allowance
- **THEN** further uploads are rejected without deleting unrelated permanent entries

### Requirement: Provider configuration for self-hosting
Operators SHALL configure their own Google, GitHub or QQ OAuth application credentials and public callback URL. Unconfigured providers SHALL be hidden, anonymous sharing SHALL remain usable, and enabled providers SHALL use the configured instance as their callback destination.

#### Scenario: No OAuth provider configured
- **WHEN** an instance starts without provider credentials
- **THEN** anonymous sharing is available and account features explain that login requires operator configuration

### Requirement: Credential schema compatibility boundary
Adding device-scoped credentials SHALL migrate existing schema2 data to schema3 without changing stored ciphertext/signatures. Older binaries SHALL reject schema3 rather than treating scoped credentials as account-wide credentials. Rollback instructions SHALL require a compatible binary or the documented restore procedure.

#### Scenario: Upgrade with existing ciphertext
- **WHEN** a schema2 database is opened by the new release
- **THEN** data is preserved and the compatibility version prevents an older binary from broadening device credential permissions
