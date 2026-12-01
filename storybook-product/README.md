# KyrinBox product component Storybook

The catalog uses Storybook HTML/Vite to render the native DOM factories in
`web/src/components` with the console's stylesheet, fonts and locale bindings.
The stories use synthetic inputs and manually settled operations, so they run
without a KyrinBox server or credentials. The toolbar switches between English
and Simplified Chinese. The Input story also has an in-canvas language selector
for checking that existing field values survive translation.

## Run locally

Use Node 24 LTS or Node 22.12+ and npm 10+. From the repository root:

```sh
npm --prefix storybook-product ci --ignore-scripts
npm --prefix storybook-product run dev
```

Open `http://127.0.0.1:6006`. In stories with asynchronous actions, use the
example request controls to inspect pending, failure and recovery states.

## Build and test

```sh
npm --prefix storybook-product run build
npm --prefix storybook-product exec -- playwright install chromium
CI=1 npm --prefix storybook-product test
```

On Linux CI, use `playwright install --with-deps chromium` in the install step.
The test command rebuilds the static catalog, serves it on loopback, and runs
Playwright against its rendered stories in the locked Chromium revision. Set
`KYRIN_STORYBOOK_TEST_PORT` if the default port 6106 is occupied. The static
site is in `storybook-product/storybook-static/`. To browse it, run
`npm --prefix storybook-product run preview` and open the loopback URL it prints.

The check covers native keyboard and pointer activation, pending and disabled
actions, rejection, field labels and validation, in-place locale changes,
modal focus and result handling, and loading, empty, error and success
feedback. Axe checks rendered component states in both locales. The suite
also checks a 320 px viewport, reduced motion, and local font loading. Reports
and failure screenshots/traces are in `storybook-product/playwright-report/` and
`storybook-product/test-results/`.

The console browser suite and standalone catalog run separately from this
product Storybook. The console suite uses a local TLS fixture and requires Go.
Follow [the console build and verification guide](../web/scripts/wasm/README.md)
to test the exact served assets. The product harness and its generated output
live outside the Go-embedded `web/dist`.
