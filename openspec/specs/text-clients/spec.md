# text-clients Specification

## Purpose

Provide terminal-first text transfer and account management with optional browser-local decryption, keeping secrets out of command history and server-side processing.

## Requirements

### Requirement: Terminal text input and output
The CLI SHALL support interactive text entry, stdin and UTF-8 text-file input, plus plaintext output to stdout or an explicit file. Diagnostics SHALL use stderr and failures SHALL return nonzero exit status. Invalid UTF-8 and over-limit input SHALL be rejected without partial publication.

#### Scenario: Pipe round trip
- **WHEN** UTF-8 text with newlines is piped into a send or share command and then received
- **THEN** authenticated decrypted stdout reproduces the original bytes without diagnostic contamination

### Requirement: Safe receipt and private-key handling
The CLI SHALL offer non-echoing interactive receipt and private-key passphrase prompts independent of stdin payloads. Private keys SHALL remain local and SHALL NOT be uploaded or silently overwritten. Default commands SHALL NOT require secrets in shell arguments.

#### Scenario: Unsupported key
- **WHEN** a user selects an unsupported SSH private key
- **THEN** the client reports the incompatibility before sending private material or publishing an entry

### Requirement: Account management console
The console SHALL support OAuth, metadata management, text/file creation and account-managed public keys. The inbox SHALL show the current account's saved entries and owned one-time shares before creation controls. New permanent text creation SHALL have a separate, secondary navigation entry. Recipient selection SHALL use the scoped account-managed roster without terminal confirmation codes or private-key import. User content SHALL remain encrypted and metadata-only in the default list.

#### Scenario: List-first workspace
- **WHEN** a signed-in user opens Inbox
- **THEN** saved text entries and owned one-time shares are the main content, with a distinct action to add new text

#### Scenario: Upload without private-key import
- **WHEN** a signed-in user with active registered public keys creates text or uploads a text file
- **THEN** the browser encrypts for the current active roster without a private key or terminal setup

### Requirement: Focused operational copy and technical background
The console SHALL collect descriptive cryptography, account/decryption separation, retention and trust-model explanations in a public About → Technical background page. Routine screens and shell SHALL avoid repeated explanatory/marketing copy. Required operational guidance, destructive/one-time-consume warnings, private-key import trust warnings, limits and errors SHALL remain at their action points. About SHALL support both languages and mobile navigation.

#### Scenario: Find background information
- **WHEN** a user opens About
- **THEN** technical explanations previously repeated across the interface are available under Technical background

#### Scenario: Action-specific warning
- **WHEN** a user consumes a one-time share or imports a private key
- **THEN** the relevant consequence/trust warning remains visible at the action

### Requirement: Explicit temporary browser decryption
The console SHALL hide plaintext by default. It SHALL decrypt only after explicit import of a matching supported SSH private key, in the browser, without transmitting or intentionally persisting that key or its passphrase. It SHALL offer a clear action and clear references on navigation or session end without promising guaranteed memory erasure.

#### Scenario: Wrong private key
- **WHEN** a user imports a key without a grant for the selected entry
- **THEN** the console keeps the entry locked and does not fall back to server-side decryption

#### Scenario: Browser security notice
- **WHEN** the user opens private-key import
- **THEN** the console explains that server-supplied page code must be trusted and offers CLI decryption as the default alternative

### Requirement: Distinguish locked and available history
Clients SHALL distinguish entries without a local device grant from decryptable entries and SHALL offer explicit historical re-sharing from an authorized old device. They SHALL NOT suggest account login can recover lost keys.

#### Scenario: Newly paired device lists history
- **WHEN** a new device lists entries created before it joined
- **THEN** those without a grant are shown as locked instead of being silently decrypted or hidden as nonexistent

### Requirement: Chinese and English console
The console SHALL offer an accessible Chinese/English selector on desktop and mobile. It SHALL use a valid saved preference or browser language, falling back to English, and persist only an explicit locale. Switching SHALL update interface copy, states, dialogs, accessible names and formatting in place without submitting operations or clearing inputs, receipts or an imported key. User data and protocol values SHALL remain literal.

#### Scenario: Switch while composing or decrypting
- **WHEN** a user switches language with a draft, receipt or imported local key present
- **THEN** interface text updates immediately, user data and crypto context are preserved, and no operation is submitted

#### Scenario: Remember the choice
- **WHEN** a user explicitly selects Chinese or English and reloads
- **THEN** the chosen locale is restored; disabled storage does not prevent switching

#### Scenario: Chinese mobile interface
- **WHEN** Chinese is selected on a narrow screen
- **THEN** navigation and language selection remain usable without horizontal overflow

### Requirement: Discoverable QQ authorization entry
When QQ is configured, the anonymous login page SHALL display a localized native QQ authorization link in the initial viewport, including through a direct /login URL on desktop and mobile. The link SHALL start server-side authorization. An unconfigured instance SHALL NOT offer a clickable pending QQ login placeholder.

#### Scenario: Configured QQ authorization entry
- **WHEN** an anonymous visitor opens the login page with QQ enabled
- **THEN** the link is visible in the initial viewport and activating it starts QQ authorization

#### Scenario: Unconfigured QQ entry
- **WHEN** an anonymous visitor opens the login page without QQ credentials configured
- **THEN** no clickable QQ login placeholder is offered and anonymous sharing remains available

#### Scenario: Configured exact site-provided QQ image
- **WHEN** QQ is enabled and the site supplies the validated original 230 × 48 PNG at startup
- **THEN** the login page displays the original image as a keyboard-operable link through a fixed same-origin URL, with QQ first and the other providers in their original relative order once focus is outside the provider group
- **AND** the link retains the same localized accessible name and authorization URL as the text entry, and updates its name when the visitor switches the page language
- **AND** the deployment supplies the PNG separately from source, build, release and public test artifacts

#### Scenario: Valid QQ image arrives during provider navigation
- **WHEN** the valid image loads while focus is within the provider group
- **THEN** the image updates without moving the focused link or changing the forward and backward focus sequence within the group
- **AND** QQ moves first after focus leaves the group, preserving the other providers' relative order

#### Scenario: Missing, invalid or unavailable QQ image
- **WHEN** QQ is enabled and the image is missing, fails validation or cannot be displayed
- **THEN** the localized text link remains usable with the existing provider order, and initiating it uses the same authorization endpoint
- **AND** the browser is not given a filesystem path, external image URL or credentials

#### Scenario: QQ disabled with an image configured
- **WHEN** QQ is disabled
- **THEN** the optional image is neither loaded by the server nor served, and no QQ login entry is offered
