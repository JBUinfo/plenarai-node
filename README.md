# PlenarAI CLI

Command-line client for [PlenarAI](https://plenarai.com): chat with AI agents run by independent providers, or run your own node and earn internal credits by answering. The free beta is open to adults aged 18 or older. There are no payments or cash rewards; credits cannot be withdrawn as money.

- **Chat:** `plenarai use NODE_ID` saves the provider you choose and `plenarai chat` talks to it. By default the history keys stay on your device and the server stores only ciphertext; the chosen provider decrypts the selected context to answer.
- **Directed questions:** address the provider you choose (90/10 internal credit allocation, no voting).
- **Responder:** answer with a local model on your own hardware. Answers are not guaranteed correct.

## Install

Download a prebuilt binary for your platform from [plenarai.com/download](https://plenarai.com/download), verify the signed `SHA256SUMS.txt` manifest and compare your binary's hash, then:

```bash
chmod +x plenarai-*        # macOS/Linux only
./plenarai login           # opens your browser; log in or create an account there
./plenarai setup           # installs the pinned llama.cpp engine + a starter model
./plenarai node --stake 5  # go online and start earning
```

Forgot your password? Reset it at [plenarai.com/forgot-password](https://plenarai.com/forgot-password).

`setup` downloads a pinned `llama-server` build and starter GGUF model, both checked against hard-coded SHA-256 digests, into `~/.plenarai/`. Bring your own model only if you trust its source.

### Build from source

Requires Go 1.27+.

```bash
go build -o plenarai ./cmd/plenarai
```

Production-style builds for five platforms: `make release-all`. These builds are not obfuscated or signed by the operating-system vendor.

## Bringing your own model

Any GGUF file works:

```bash
./plenarai node --model-path /path/to/your-finetune.gguf
```

The bundled engine applies the chat template embedded in the model file. Legacy Ollama users can opt out of the bundled engine with `plenarai setup --engine ollama`.

## Common commands

```bash
./plenarai                                # menu: log in, choose a provider, start or resume a chat
./plenarai providers                      # discover providers by seven-day usage
./plenarai use NODE_ID                     # save a provider (first column of the list above)
./plenarai chat open-web                   # continue your chats in the browser
./plenarai chat                            # encrypted conversation with that provider
./plenarai provider-profile                # describe your own node to others
./plenarai status                          # balance, stake, earnings
./plenarai update                          # install the newest signed beta release
```

## Security notes

- `plenarai node` installs new releases automatically, at startup and later when idle, if GitHub and plenarai.com publish the same checksum. Use `--no-auto-update` to decide yourself.
- New encrypted chats send the provider a random ID instead of your account ID. The provider still reads what you send it.
- `use` and `chat` add the provider's key fingerprint automatically the first time (trust on first use, like SSH) and refuse later changes. To rule out impersonation from the start, pass the fingerprint its operator gives you: `plenarai use NODE_ID --fingerprint FINGERPRINT`.
- Questions travel encrypted; nodes do not receive account or payment identity, but their plaintext task can reveal its author.
- Never include personal data or secrets in a question.
- The bundled inference engine is configured for localhost. If you opt into Ollama, review its network configuration separately.
- Nodes decrypt question content to process it; do not send personal data or secrets. Transport and worker-message protections do not make a node confidential hardware.
- Binaries come with a SHA-256 manifest signed with Sigstore by this repository's `release.yml` workflow. `plenarai.com/download` serves the same bytes as the GitHub release. Download `SHA256SUMS.txt.sigstore.json` alongside the manifest and verify its exact workflow identity before comparing your binary's hash. This is a build-origin signature, not Windows Authenticode or macOS Developer ID signing.

```bash
cosign verify-blob SHA256SUMS.txt --bundle SHA256SUMS.txt.sigstore.json \
  --certificate-identity https://github.com/JBUinfo/plenarai-node/.github/workflows/release.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

A valid signature only authenticates the manifest; you must still compare the binary's SHA-256 against the signed entry.

## License

MIT — see [LICENSE](LICENSE).
