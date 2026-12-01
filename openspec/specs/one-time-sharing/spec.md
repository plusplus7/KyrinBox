# one-time-sharing Specification

## Purpose

Allow anonymous or registered senders to leave encrypted text for later one-time retrieval using portable, high-entropy receipt information without remaining online.

## Requirements

### Requirement: Asynchronous encrypted sharing
Any client SHALL be able to encrypt and upload a one-time text share and exit after confirmed persistence. The server SHALL NOT receive the decryption secret or store a usable plaintext content key.

#### Scenario: Sender offline
- **WHEN** a recipient presents valid receipt information after the sender has exited
- **THEN** the recipient can retrieve the available ciphertext and decrypt locally

### Requirement: Receipt entropy and representations
Clients SHALL generate receipts with at least 128 bits of cryptographic randomness. Text, link and QR representations SHALL encode the same versioned server location, share identifier and secret. The secret SHALL NOT be transmitted in URL paths, queries or server requests.

#### Scenario: Headless receipt
- **WHEN** a recipient enters a complete word receipt in a terminal with a different default server
- **THEN** the client identifies the embedded HTTPS server and locally derives the decryption key

#### Scenario: Weak user-selected code
- **WHEN** a caller asks to use a short numeric or user-chosen phrase as the sole secret
- **THEN** the supported client rejects it rather than presenting it as equivalent security

### Requirement: Atomic one-time consumption
The server SHALL atomically consume a share before releasing its ciphertext to at most one authorized claim. It SHALL NOT consume on preview, invalid authorization, GET or HEAD requests. Interrupted delivery after consumption SHALL be reported as potentially unrecoverable.

#### Scenario: Concurrent recipients
- **WHEN** two valid claims race for the same available share
- **THEN** at most one receives ciphertext and subsequent claims fail

#### Scenario: Link preview
- **WHEN** a messaging application fetches a receipt page without an explicit claim
- **THEN** the share remains available

#### Scenario: Replayed upload after consumption
- **WHEN** a previously accepted share upload is replayed after claim, cancellation or expiry cleanup
- **THEN** its identifier is rejected and the original receipt cannot become available again

### Requirement: Default expiration
Shares SHALL expire 72 hours after creation by default. The service SHALL reject expired claims immediately, independently of physical cleanup, and SHALL NOT apply this expiry to shared-inbox entries.

#### Scenario: Expiry boundary
- **WHEN** a claim is processed at or after the stored expiration instant
- **THEN** no ciphertext is released even if the cleanup worker has not run

### Requirement: Separate claim and management authority
Receipt possession SHALL authorize only the corresponding one-time claim. Creation SHALL return a separate deletion credential for anonymous senders; registered creators SHALL also be able to delete their shares through their account. Management SHALL NOT consume a share or reveal its decryption secret.

#### Scenario: Anonymous cancellation
- **WHEN** the creator presents the deletion credential before consumption
- **THEN** the share is deleted and its receipt no longer succeeds
