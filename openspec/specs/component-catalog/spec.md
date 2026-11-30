# Component catalog

## Purpose

Provide an independent Storybook catalog of KyrinBox's reusable browser controls for component design and code review. The catalog owns its DOM factories, styles, localized copy, examples, and verification.

## Requirements

### Requirement: Standalone catalog

The catalog SHALL render Button, Input, Modal, and Feedback with local styles and licensed fonts. It SHALL use synthetic examples and SHALL run without an application server, real data, or credentials.

#### Scenario: Preview a static build

- **WHEN** a reviewer serves the built catalog on loopback
- **THEN** the Storybook manager opens each component story
- **AND** the preview loads both bundled fonts from the same origin

### Requirement: Localized native controls

The catalog SHALL provide English and Simplified Chinese copy for each component. Button SHALL support keyboard and pointer activation and guard pending actions. Input SHALL expose native labels, help, and validation and preserve entered values across an in-place language change.

#### Scenario: Inspect action and form states

- **WHEN** a reviewer starts an action using the keyboard and attempts it again while pending
- **THEN** one operation runs, progress is announced, and the control becomes available when work settles unless it was explicitly disabled

#### Scenario: Validate and translate a field

- **WHEN** a reviewer validates an empty project name
- **THEN** focus moves to the field with its associated error
- **AND** the error remains for whitespace-only input and clears when the name contains a non-whitespace character

#### Scenario: Change the language while editing

- **WHEN** a reviewer switches languages using the Storybook toolbar or the in-canvas selector
- **THEN** both selectors, the document language, labels, help and any active error reflect the selected language
- **AND** the same native fields stay mounted with their values, selection, checked state, and chosen file intact

### Requirement: Safe confirmation

Modal SHALL use a native dialog, focus Cancel initially, keep keyboard focus inside it, and return focus to the opener or the supplied fallback on dismissal. A destructive action SHALL begin only on explicit confirmation while its opener is still connected.

#### Scenario: Cancel or confirm a sample action

- **WHEN** a reviewer opens a confirmation and presses Escape or selects Cancel
- **THEN** the dialog closes, focus is restored, and no action runs

#### Scenario: Confirm and retry a sample action

- **WHEN** the reviewer confirms with the opener still connected
- **THEN** the dialog closes and the action runs once
- **AND** a failed action requires a new confirmation before a retry

#### Scenario: Open a long confirmation in a narrow viewport

- **WHEN** a long confirmation opens at 320 × 250 CSS pixels in English or Simplified Chinese
- **THEN** the title, start of the consequence, and focused Cancel are visible together
- **AND** keyboard users can scroll the remaining description and reach both actions

### Requirement: Announced feedback

Feedback SHALL present loading, empty, success, and error examples, with accessible live status and a keyboard-reachable retry in the collection story.

#### Scenario: Retry a failed example

- **WHEN** the synthetic load fails and the reviewer activates Retry with the keyboard
- **THEN** the error clears, loading is announced, and successful completion presents the empty state and a single success status

### Requirement: Pull request verification

The catalog SHALL run a lockfile-based Node build and Chromium interaction and axe checks on pull requests. CI SHALL use read-only repository permissions and commit-pinned actions and SHALL retain browser failure diagnostics.

#### Scenario: Diagnose a failed browser check

- **WHEN** a pull request interaction or axe check fails
- **THEN** the job fails and uploads the available HTML report, screenshots, traces, and check log
