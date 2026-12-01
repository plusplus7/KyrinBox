# account-access Specification

## Purpose

Separate account management authorization from text decryption, while enabling Google, GitHub and QQ sign-in and headless CLI access.

## Requirements

### Requirement: OAuth registration and sign-in
The service SHALL create or sign in an instance-local account using a configured Google, GitHub or QQ provider. It SHALL identify external identities by provider and stable subject, and SHALL NOT merge accounts solely by matching email addresses.

#### Scenario: First provider login
- **WHEN** a valid callback for an unseen provider subject completes
- **THEN** the service creates an account and an authenticated session without receiving an SSH private key

#### Scenario: Callback forgery
- **WHEN** callback state, issuer, redirect binding or authorization proof is invalid
- **THEN** login fails without creating a session

### Requirement: Anonymous access boundaries
Anonymous clients SHALL be allowed to create and consume one-time shares, but SHALL NOT access account inboxes, pair devices or manage account resources.

#### Scenario: Anonymous pairing request
- **WHEN** an unauthenticated caller attempts to register a device
- **THEN** the service rejects the operation while anonymous sharing remains available

### Requirement: Headless key authorization
Terminals whose public keys were added by the account owner SHALL authenticate through fresh SSH-key proof without requiring an interactive OAuth login or a pairing command. Optional legacy account authorization SHALL NOT permit terminal-driven device registration.

#### Scenario: Remote terminal access
- **WHEN** a headless terminal proves possession of a registered active SSH private key
- **THEN** it obtains only device-scoped access for the selected account, with no private-key upload

### Requirement: Account authorization does not decrypt
Account credentials SHALL authorize metadata management but SHALL NOT yield plaintext or unwrapped content keys. Resource APIs SHALL enforce account ownership; logout or credential revocation SHALL invalidate the affected credential.

#### Scenario: Cross-account request
- **WHEN** a signed-in user requests another account's entry or device
- **THEN** access is denied without disclosing its content

#### Scenario: Login without device key
- **WHEN** a user signs in without providing a matching device private key
- **THEN** management is available but encrypted entry bodies cannot be read

### Requirement: QQ authorization and display profile
The configured QQ entry SHALL start real server-side authorization. The service SHALL bind QQ OpenID to its own client ID and validate bounded provider responses. Provider tokens SHALL remain transient server data. Optional nickname and allowlisted HTTPS avatar metadata SHALL belong only to that browser credential and expire with it.

#### Scenario: Configured QQ login
- **WHEN** valid QQ authorization completes with matching state and app-bound OpenID
- **THEN** a secure local session is created and a welcome page displays escaped profile data and account guidance

#### Scenario: Unconfigured QQ provider
- **WHEN** QQ credentials are absent
- **THEN** the UI does not offer a clickable pending login placeholder

#### Scenario: QQ upstream failure
- **WHEN** token, OpenID or profile lookup fails or returns invalid data
- **THEN** login creates no session, reveals no upstream secrets and offers a retry link
