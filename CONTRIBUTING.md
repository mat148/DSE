# Contributing to DSE

Keep changes in the smallest relevant repository. For a Lua-only bug, reproduce it with the affected mod alone. For a runtime problem, include a minimal example and identify the [subsystem](docs/ARCHITECTURE.md). Discuss changes to the Lua API before introducing a new permission, breaking a manifest or changing save behavior.

## Checks before opening a pull request

From the repository root on a POSIX shell run the following with Go 1.25 or newer.

```sh
go mod verify
GOOS=windows GOARCH=386 go vet -tags 'events alpha' ./...
sh package-alpha.sh
```

Format changed Go files with gofmt. Follow the [build guide](docs/BUILD.md) for the Mac wrapper. Record which platform, game version and DLC you actually checked. Never report a skipped live test as passed.

- For UI changes, check mouse input, keyboard interaction and dismissal at 1280×720 and 1280×800.
- For state changes, test an accepted action, a refusal and a reconnect. Verify an existing save and a new character with the same name.
- For storage, test with a disposable profile. Compare stack counts before the operation, after saving and after reloading. Retain a known-good backup outside the profile.
- For packaging, inspect the ZIP root and run the empty-library test. Keep the player package free of examples and private fixtures.

Describe the behavior change, test evidence, known limitations and rollback steps. Update the player or API guide when the behavior changes. Use the issue template for reproducible bugs. Keep credentials, local configuration, real saves, raw logs, executables and game assets out of commits and issues. Report sensitive problems directly to the repository owner.

## Version tags

Use an annotated Git tag named `v<version>` on the exact source commit for each DSE build, including prereleases such as `v0.38.0-alpha.3`. Verify the version against the source and package before pushing the tag. Keep published tags fixed. Give a changed build a new version and tag.

Design every new DSE feature as a reusable capability. Keep individual mod IDs, checksums, content, UI skins, recipes and gameplay rules in the mod repository. Test new APIs with unrelated examples and verify combined use. Keep platform safeguards separate from mod behavior.
