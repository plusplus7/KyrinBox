## ADDED Requirements

### Requirement: Shared button behavior
The console SHALL use a shared Button implementation for equivalent actions, with primary, secondary, destructive and low-emphasis variants. Mutation and in-place actions SHALL use native buttons with an explicit type. Navigational links SHALL preserve native link behavior when sharing button styling. Button SHALL guard against repeated activation and communicate pending state without losing focus.

#### Scenario: Activate an asynchronous action
- **WHEN** a user activates an enabled action with Enter, Space or pointer and attempts to activate it again while pending
- **THEN** the action runs once, the pending state is visible and announced, and keyboard focus remains on the connected initiator until the workflow intentionally moves it
- **AND** after success or failure the transient state clears while a permanently disabled action, including an attempted one-time claim, stays disabled

#### Scenario: Follow a provider link
- **WHEN** a user follows a configured provider entry
- **THEN** it retains a native link role, accessible name and URL behavior
- **AND** the visible QQ label is part of the accessible name

### Requirement: Shared input behavior
The console SHALL use one field composition for text, password, textarea, select, file and checkbox variants, where applicable. It SHALL preserve each control's native keyboard, labeling and value semantics, associate visible labels and persistent help with the right control, and expose a specific error and invalid state only while applicable. Read-only content SHALL remain selectable and copyable.

#### Scenario: Correct an invalid field
- **WHEN** a user supplies invalid data in a labeled field and attempts to proceed
- **THEN** the field has an accessible name, `aria-invalid` and an associated localized error in addition to any applicable persistent description
- **AND** focus moves to the relevant field or workflow correction target, and the error clears once the value is valid or the error no longer applies

#### Scenario: Render native field variants
- **WHEN** a user operates a rendered field family variant
- **THEN** text entry, select options, native file selection, checkbox toggling, password masking and read-only selection work for their corresponding variants
- **AND** controls show distinguishable rest, focus and applicable hover, invalid, disabled and read-only states in both locales
- **AND** switching locale preserves current values, file selection and applicable field state

### Requirement: Shared modal confirmation
The console SHALL use one application Modal for the four existing native confirmation workflows. It SHALL expose a localized title and consequence, prevent background interaction, contain keyboard focus, and require explicit confirmation for execution. Dismissal SHALL restore focus to a connected opener or a logical destination supplied by the caller.

#### Scenario: Cancel or execute a consequential action
- **WHEN** a user opens global entry deletion, device revocation, future-only trust reset or a selected-history grant
- **THEN** the dialog names the specific operation and its approved scope or consequence, and Cancel is the initial focus target
- **AND** the opener suppresses duplicate activation while the dialog is open and displays execution feedback only after acceptance starts the action
- **AND** keyboard focus stays in the modal until dismissal, Escape or Cancel performs no mutation, and explicit confirmation executes once using existing operation-specific prerequisites and request contracts
- **AND** a failed action exposes an error and returns focus to a recoverable target, with a deliberate retry only when the workflow permits it

#### Scenario: Leave a view with the modal open
- **WHEN** navigation, lock or teardown removes the initiating view before confirmation
- **THEN** the modal closes without authorizing an action or restoring focus into the departed view

#### Scenario: Preserve an existing inline consent flow
- **WHEN** a user deletes an owned share, cancels a newly created share, consents to foreign receipt contact, acknowledges local key import or approves a terminal login
- **THEN** the action retains its documented existing interaction and authorization boundary while adopting applicable shared controls
- **AND** a consumed or attempted claim is never retried automatically

### Requirement: Shared feedback and control styles
The console SHALL share reusable feedback for applicable loading, empty, error and success states with visible localized text. Pending indicators SHALL resolve when their operations settle, and an async outcome SHALL have one appropriate live announcement. The console SHALL use its shared style tokens for equivalent controls in the application and stories, preserve a visible focus indicator and support reduced motion.

#### Scenario: Transition out of loading
- **WHEN** a collection request settles or a form action fails
- **THEN** the current view renders the applicable outcome, removes stale loading, keeps actionable error or retry controls reachable, and ignores responses for abandoned views
- **AND** a successful empty collection and a failed collection are distinguishable

### Requirement: Adopt shared components and verify in browser
Tracked console actions, field compositions, confirmations and shared feedback in the migration inventory SHALL use canonical implementations. Retained native navigation, tabs, disclosures and provider-specific affordances SHALL have documented semantic or branding reasons. Storybook SHALL render production components and shared styling. Delivery SHALL include CI checks and an independent browser re-review.

#### Scenario: Verify shared adoption
- **WHEN** the implementation is reviewed against the migration inventory
- **THEN** each item maps to a shared component or an explicit retained native pattern
- **AND** reviewers find no duplicate button pending guard, equivalent labeled-field validation wiring, modal lifecycle or parallel story-only implementation

#### Scenario: Run reproducible browser acceptance
- **WHEN** CI and the independent reviewer exercise the candidate using local synthetic data
- **THEN** CI builds Storybook and fails on applicable interaction, accessibility or fixture-backed route test failures
- **AND** CI retains browser test reports, traces and screenshots on test failure
- **AND** stories and route tests cover applicable control variants and keyboard, pointer, focus, error, loading, empty and success paths
- **AND** the reviewer records the candidate SHA, fixture setup, results, public and signed-in coverage, gaps and verdict, and treats admin as unverified until a tracked route and authorized synthetic admin fixture exist
