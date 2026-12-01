# Verifiable console build and safe inbox access

## Why

People decrypting an inbox entry need the console to keep their selection through loading or recovery. Maintainers need to verify the exact embedded assets and protect data before a schema upgrade.

## What Changes

- Keep the selected inbox entry through local decryption. Handle missing entries and stale responses without showing another entry's content.
- Rebuild both WASM components from pinned inputs and verify the embedded bytes served by the console.
- Verify a schema-2 snapshot before migration and retain compatible rollback and share anti-reuse requirements.
- Verify the console and standalone catalog with separate checks on a pinned source tree.

## Capabilities

### New Capabilities

- `console-release-readiness`: verifiable assets, upgrade safeguards and integrated acceptance.

### Modified Capabilities

- `text-clients`: entry selection and recovery when decrypting from the inbox.

## Impact

The console build, inbox interaction and release safeguards use local synthetic fixtures for verification. Operational acceptance remains subject to its own requirements.
