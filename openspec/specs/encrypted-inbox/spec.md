# encrypted-inbox Specification

## Purpose

Provide a persistent account-wide text inbox whose entries are encrypted for explicitly authorized SSH-key devices and cannot be decrypted by account login alone.

## Requirements

### Requirement: Permanent shared entries
Registered users SHALL publish encrypted text into one account inbox with no automatic expiry. Reads SHALL NOT consume an entry. Clients SHALL preserve text bytes and encrypt sensitive titles and source filenames with the body.

#### Scenario: Repeated access after three days
- **WHEN** two authorized devices read an undeleted inbox entry more than 72 hours after creation
- **THEN** both can retrieve and decrypt it independently

### Requirement: Encryption for current devices
A publication SHALL contain one authenticated body ciphertext and a separately protected content key for every active device in the accepted roster. The corresponding SSH private key SHALL be sufficient as the sole decryption secret, alongside ciphertext and its envelope; encrypted private keys still require their existing passphrase.

#### Scenario: Matching private key
- **WHEN** an authorized device retrieves an entry and its key envelope
- **THEN** it decrypts locally using its SSH private key without an additional application private key or another online device

#### Scenario: Corrupted ciphertext
- **WHEN** body authentication or envelope-to-entry binding fails
- **THEN** the client reports failure and emits no unauthenticated plaintext

### Requirement: Explicit historical grants
Newly paired devices SHALL receive future entries but SHALL NOT automatically decrypt historical entries. An active device already authorized for an entry SHALL be able to grant that entry to the new key by locally rewrapping its content key without reuploading the body.

#### Scenario: Historical grant
- **WHEN** an old authorized device explicitly grants selected historical entries to an approved new device
- **THEN** the new device can decrypt those entries while other historical entries remain locked and body ciphertext is unchanged

### Requirement: Global deletion
An authorized account user or active device SHALL be able to delete an entry globally. Subsequent list, ciphertext, envelope and grant operations SHALL treat it as deleted. Deletion SHALL NOT claim to remove previously downloaded copies.

#### Scenario: Delete races with a grant
- **WHEN** an entry is deleted before a historical grant is committed
- **THEN** the grant is rejected and cannot restore the entry

### Requirement: Management metadata without plaintext
The service SHALL expose only operational metadata necessary for entry management, including opaque identifier, ciphertext size, creation time and grant status. Plaintext previews and filenames SHALL NOT be required for listing or deletion.

#### Scenario: Account-only console session
- **WHEN** a user opens the console without importing a private key
- **THEN** they can list and delete their entries but see no decrypted title or body
