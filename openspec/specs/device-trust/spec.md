# device-trust Specification

## Purpose

Let account owners manage receiving SSH public keys in the web console, while keeping private keys local and historical entries locked until explicitly granted.

## Requirements

### Requirement: Browser-only public-key admission
Only an authenticated browser account session with valid CSRF SHALL add a named receiving public key. Ed25519 and RSA keys of at least2048 bits SHALL be supported. First and later valid keys SHALL activate immediately without private-key import, terminal login/pairing or old-device approval. Anonymous callers and CLI credentials SHALL NOT register keys.

#### Scenario: First and later public keys
- **WHEN** a signed-in user explicitly adds a valid public key through the console
- **THEN** its fingerprint is displayed and it becomes a recipient for subsequent entries without a private key or another device

#### Scenario: Terminal cannot self-register
- **WHEN** a CLI bearer credential or an anonymous caller submits device registration or legacy approval
- **THEN** no device is added or activated

#### Scenario: Invalid public-key input
- **WHEN** unsupported, private, multiple or duplicate keys are submitted
- **THEN** registration fails without changing the receiving roster

### Requirement: Account-managed recipient roster
Clients SHALL recognize account-managed authority and validate scope, key/fingerprint consistency, states, revisions and observed conflicts. Browsers SHALL accept the account roster without a root or public confirmation code. Account/site integrity is trusted for future recipients; clients SHALL NOT advertise independent signed-device admission. Existing signed membership records SHALL remain usable for historical proof verification.

#### Scenario: Publish after adding a public key
- **WHEN** the account adds another key and the sender refreshes the roster
- **THEN** new entries include an envelope for every active account-managed key

#### Scenario: Changed observed roster
- **WHEN** a response rolls back an observed revision, mutates a same-revision state or revives an observed revoked fingerprint
- **THEN** the client rejects that conflicting observation

### Requirement: SSH possession for terminal access
Registered terminals SHALL authenticate with local SSH private keys without OAuth login or pairing. Challenges SHALL be fresh, one-time, short-lived and scoped to instance, account, purpose and fingerprint. Credentials SHALL be device-scoped and denied after revocation/reset. Private material SHALL never reach the server.

#### Scenario: Direct terminal use
- **WHEN** a user runs a data command with a private key whose public key is active in the account
- **THEN** the CLI proves key possession, selects that account and performs the operation without login or pair setup

#### Scenario: Ambiguous key
- **WHEN** the public key belongs to multiple active accounts and no account is selected
- **THEN** authentication requires explicit account selection without choosing one silently

#### Scenario: Forged or replayed proof
- **WHEN** proof is invalid, replayed, expired, for another account/instance/fingerprint or targets a revoked key
- **THEN** terminal authentication is denied

### Requirement: Device management and revocation
The console SHALL list names, fingerprints and authorization state and allow renaming and revocation. Revocation SHALL deny subsequent key-derived credentials/device access and exclude the key from new publications. Historical ciphertext already obtained SHALL remain outside revocation guarantees. Existing revoked fingerprints SHALL not be silently reactivated by adding the same key.

#### Scenario: Revocation during publication
- **WHEN** a publication uses a roster made stale by a key addition or revocation
- **THEN** the server rejects it for a refreshed encryption attempt

### Requirement: Historical keys remain required
Adding a public key SHALL NOT grant access to historical entries. An old authorized key SHALL explicitly rewrap each selected historical content key for the new public key. Account recovery or future-only reset SHALL NOT recover old content keys.

#### Scenario: Newly added key
- **WHEN** a new active key requests an entry created before that key was added
- **THEN** the entry remains locked until a valid old-key grant exists
