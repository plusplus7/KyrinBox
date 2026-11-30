# KyrinBox component catalog

Review Button, Input, Modal, and Feedback in a standalone Storybook. The catalog demonstrates native controls with sample content and manually settled actions, so pending, error, and recovery states can be inspected without a server or credentials. The preview toolbar switches between English and Simplified Chinese. Input also has an in-canvas language selector for checking live translation while editing.

Both language selectors update the catalog copy and document language in place, including active validation errors. Entered values and selected files stay in the mounted fields. Native file-picker captions follow the browser language.

## Run and verify

Use the Node version in [`.node-version`](.node-version). From the repository root:

```sh
npm --prefix storybook ci --ignore-scripts
npm --prefix storybook run dev
```

Open http://127.0.0.1:6006. In async stories, use the example request controls to settle operations.

```sh
npm --prefix storybook run install:chromium
CI=1 npm --prefix storybook test
npm --prefix storybook run preview -- --port 6006 --strictPort
openspec validate component-catalog --type spec --strict
```

The test command typechecks and rebuilds the static site in `storybook-static/`, then serves it on loopback and runs 14 Chromium cases. Set `KYRIN_STORYBOOK_TEST_PORT` if port 6106 is occupied. On Linux, pass `-- --with-deps` to the Chromium install command to install system dependencies. The [pull request workflow](../.github/workflows/storybook.yml) retains the check log, Playwright HTML report, and available screenshots and traces for seven days after a failure.

## Design and ownership

`src/components/` owns the reusable DOM factories. Callers supply localized labels and action callbacks. Button controls re-entry and announces pending work. Input owns label, hint, and error associations. Modal handles the confirmation result and focus. Feedback provides live status and state presentation. `src/i18n.ts` updates authored copy in place, preserving native field state. `stories/` owns sample content and the controls that settle example operations. The [OpenSpec contract](../openspec/specs/component-catalog/spec.md) defines the behaviors under review.

The preview pairs a cool gray canvas and white control surfaces with teal actions, a distinct keyboard focus ring, and red destructive and error states. Locally bundled IBM Plex Sans and Mono use system fallbacks for Chinese glyphs. Font provenance and checksums are in [`src/fonts/sources.json`](src/fonts/sources.json). The build includes both SIL Open Font License notices under `assets/licenses/`.

The catalog is a review and reference surface. Its package, static build, and verification are owned here. Product integration and release are separate work.
