# Changelog

Each change is recorded under the version it is released in, when the change is made.

## v0.3.0

yaff is rewritten as one small package with no dependencies. The v0.2 API is gone: programs
that use it can stay on v0.2.0.

- `yaff.Write` takes any struct, map, list or JSON document. There are no plugins to register.
- Formats: table, JSON, compact JSON, CSV, tab-separated text, Markdown and HTML. YAML and Go
  template output are removed.
- Package `web` shows values as HTML tables in `html/template` pages and HTTP responses.
- Text in the data cannot send commands to a terminal, add markup to Markdown or HTML, or run
  as a formula in a comma-separated CSV file.
- An array that contains itself is an error, as it is for a slice.
- The license is MIT.

## v0.2.0

- Added Markdown output.

## v0.1.0

- First public version.
