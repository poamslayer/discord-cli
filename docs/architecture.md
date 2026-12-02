# CLI architecture

Discord CLI follows the separation between the command registry, shared runtime, and API client in [Cloudflare's `cf` CLI](https://github.com/cloudflare/cf/blob/cd2503efbcb0399a52a3df59de9a82eec3979063/docs/architecture.md). It uses Go and Cobra with handwritten modules for Discord user-account operations and workflows that combine live requests with local exports.

| Location | Responsibility |
| --- | --- |
| `cmd/discord` | Set up process streams, terminal detection, and cancellation. Exit with the status returned by `cli.Run`. |
| `internal/cli` | Assemble the Cobra tree, run the selected command, and present help and version output. |
| `internal/cli/commands` | Register nouns and verbs and own their flags, validation, and workflow logic. The registry also supplies the command list printed by a bare `discord`. |
| `internal/cli/runtime` | Own invocation-wide options, output and error handling, configuration paths, and the API client. Construct the client on first use so help and local workflows can run offline. |
| `internal/discord` | Own endpoint paths and response types, HTTP requests, timeouts, and rate limiting. |
| `internal/store`, `internal/export`, `internal/search` | Own persistent configuration and lookup data, export files, and the local search index. |

Add a verb to its resource module and include it in that module's command factory. Add a noun to `internal/cli/commands/registry.go`. Keep endpoint paths and response decoding in `internal/discord`, and share invocation services through `internal/cli/runtime`. Tests in `internal/cli` exercise the registered commands through `cli.Run` with temporary data and a fake Discord API.
