## ADDED Requirements

### Requirement: Accessible console navigation and instance context
The console SHALL expose the visible localized mobile Menu label within its accessible name in both open and closed states. The button SHALL report its expanded state and control the navigation disclosure. The desktop rail SHALL keep the instance label and origin readable and reachable at supported viewport heights. Console navigation and any retained task-note landmarks SHALL have unambiguous names.

#### Scenario: Operate mobile navigation in either locale
- **WHEN** a user opens and closes Menu on Account or Receive at 375 px in English or Simplified Chinese, including switching locale while open
- **THEN** the accessible name contains the visible translated label in each state, `aria-expanded` and the controlled region agree, and axe reports no Label in Name violation for the control
- **AND** Enter and Space activate the control, focus enters the first available navigation item on open, Escape restores focus to Menu and selection moves focus to main

#### Scenario: Reach the instance footer on short desktop
- **WHEN** a user opens Receive at 1024 × 640 or a shorter supported desktop height and scrolls as needed
- **THEN** the rail footer and origin are reachable by ordinary keyboard and pointer scrolling, remain within the dark rail surface, and both reach at least 4.5:1 text contrast against the actual background
- **AND** navigation focus remains visible and the page has no horizontal overflow

#### Scenario: Navigate by landmark on wide screens
- **WHEN** a user inspects landmarks on desktop Share and Receive with notes visible
- **THEN** the main navigation and retained complementary landmarks are distinguishable, and axe reports no duplicate-landmark violation for them

### Requirement: Recover focus and state in console workflows
The console SHALL keep workflow-specific focus and recovery behavior usable after list mutations, validation failures and service errors.

#### Scenario: Delete an inbox entry by keyboard
- **WHEN** a user cancels or confirms global deletion of an inbox row
- **THEN** cancellation preserves the row and returns focus to its action
- **AND** after successful refresh focus moves to the next row's equivalent action, the previous row's action if there is no next row, or the Entries heading if the ledger becomes empty
- **AND** request failure preserves focus on the action when available, or on a collection error or heading if refresh failed after deletion, and communicates the actual outcome

#### Scenario: Recover from session and device load failures
- **WHEN** session or Devices loading is delayed, returns a service failure, and subsequently succeeds on deliberate retry
- **THEN** pending has visible accessible progress, failure clears progress and renders one accessible error with Retry, retry clears the old error, and success replaces the failure state
- **AND** normal signed-out startup renders Account without a failure, and late responses cannot overwrite a departed view or a newer attempt

#### Scenario: Open a receipt while account lookup is unavailable
- **WHEN** a user opens a direct Receive link containing a receipt fragment
- **THEN** the console renders the receipt and makes it available for explicit submission independently of account session lookup
- **AND** opening the link makes no claim request, and explicit submission makes one claim using the receipt credential without account cookies or CSRF

#### Scenario: Cancel a share while preparing another
- **WHEN** the user starts cancellation for one share and publishes a new share before the cancellation response arrives
- **THEN** completion applies to the share that initiated the request and preserves the newer receipt, QR code, editor state and focus
- **AND** success for the current result restores focus to the editor, and failure preserves that result for deliberate retry

#### Scenario: Correct invalid text or receipt
- **WHEN** a user submits empty New text input or an invalid Receive receipt
- **THEN** a localized error is associated with the appropriate editable control and focus is guided to correction
- **AND** correcting the input clears the stale invalid state without triggering publication or consuming a share
