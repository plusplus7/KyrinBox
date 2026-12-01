# Shared console components

## Why

People using the console need consistent controls, understandable status and errors, and predictable keyboard focus while they navigate and complete actions.

## What Changes

- Use shared native buttons, labeled inputs, confirmation dialogs and feedback while preserving link semantics and explicit consent.
- Keep navigation usable on mobile and short desktop windows. Give landmarks clear names and place focus predictably after deletion or validation failure.
- Let people recover from session and device-loading failures without an abandoned response changing the current view.
- Exercise the shared controls and console routes with localized interaction and accessibility checks.

## Capabilities

### New Capabilities

- `shared-console-components`: reusable controls and feedback with consistent interaction and accessibility.

### Modified Capabilities

- `text-clients`: accessible navigation, focus, field errors and recovery.

## Impact

The console and product Storybook share control implementations and styles. Tests use local synthetic data.
