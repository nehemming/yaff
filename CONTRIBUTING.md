# Contributing

Bug reports and ideas are welcome: [open an issue](https://github.com/nehemming/yaff/issues).
Pull requests are open to the maintainer only, so please describe the change you would like in
an issue. The rest of this page is for the maintainer.

## Making a change

1. Create a branch.
2. Make the change, with tests. Bug fixes need a test that fails without the fix.
3. Run `make check`. It runs everything CI runs and takes a few minutes. `make test` is
   enough while you work.
4. Open a pull request.

## Rules

- **No dependencies.** yaff uses only the standard library, tests included. `make deps-check`
  fails if `go.mod` gains one.
- **Keep it small.** yaff formats values. Reading files, command-line frameworks and
  configuration belong in the program that uses it.
- **Treat all data as untrusted.** Text that reaches a terminal goes through `visible`, and
  text that reaches a spreadsheet goes through `csvText`. A new format needs the same care
  and a check in `FuzzWrite`.
- Exported names need doc comments. A change in behavior needs a README update and a line in
  `CHANGELOG.md`.
- Pull request titles follow [Conventional Commits](https://www.conventionalcommits.org), as in
  `fix: keep the last column`. Pull requests are squashed, and the title becomes the commit.
- The golangci-lint version is set in both `Makefile` and `.github/workflows/ci.yml`. Change
  them together.

## Security problems

Do not open a public issue. See [SECURITY.md](SECURITY.md).
