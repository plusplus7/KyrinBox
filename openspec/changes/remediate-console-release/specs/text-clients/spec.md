## ADDED Requirements

### Requirement: Preserve the inbox row selected for local decryption
Local decryption opened from an inbox row SHALL select that entry by stable ID when available. If the current entry is unavailable, the view SHALL display and announce a localized status, clear old plaintext and require an explicit new selection. Responses for superseded selections, routes or accounts SHALL leave the current view intact.

#### Scenario: Open a non-first inbox entry
- **WHEN** a user opens local decryption from a non-first row and imports an authorized key
- **THEN** the chooser identifies that row by its stable ID and an explicit decrypt action displays its plaintext locally
- **AND** opening the view alone neither decrypts nor transmits a private key or plaintext

#### Scenario: Selected entry is unavailable
- **WHEN** the current selected ID is absent from the authorized results or becomes unavailable before decryption
- **THEN** the view displays and announces the localized unavailable status, clears old plaintext and leaves the chooser unselected
- **AND** the keyboard user can reach the chooser from the recovery state, and decryption is unavailable until a valid entry is explicitly selected

#### Scenario: A superseded entry response arrives after a valid selection
- **WHEN** a pending response for entry A arrives after entry B has been selected and confirmed available
- **THEN** entry B remains selected and its feedback and focus are preserved
- **AND** explicit decryption still yields B's plaintext, and any B result already displayed stays intact
