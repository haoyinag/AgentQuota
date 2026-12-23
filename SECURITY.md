# Security & Privacy Policy

## Supported Versions

Security fixes are provided for the latest minor release line:

| Version | Supported |
| :--- | :--- |
| `0.6.x` | Yes |
| `< 0.6.0` | No (please upgrade to the latest release) |

---

## Privacy Principles

- **Zero Telemetry**: `agent-quota` does not collect analytics, usage metrics, or crash reports.
- **Local-First & Zero-Credential Hosting**:
  - **Google Antigravity** delegates to your local `agy` CLI session and never reads browser cookies or OAuth tokens.
  - **VS Code Codex** and **Claude Code** are strictly local read-only file scanners (`~/.codex/sessions` and `~/.claude/projects`).
  - **API-key providers** (DeepSeek, OpenRouter, Moonshot, SiliconFlow, One-API) are opt-in and only read keys you explicitly configure in your local `config.json` or environment variables.
  - Credentials are never logged, printed by `--doctor`, or sent anywhere other than the provider's official/configured API endpoint.
- **Release Integrity**: Every official release on [GitHub Releases](https://github.com/haoyinag/AgentQuota/releases) is built by GitHub Actions, includes a `SHA256SUMS.txt` checksum file, and publishes [GitHub Artifact Attestations](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations) (verify with `gh attestation verify <artifact> --repo haoyinag/AgentQuota`).

---

## Reporting a Vulnerability

**Please do not report security or privacy vulnerabilities through public GitHub issues.**

Instead, report them privately via [GitHub Security Advisories](https://github.com/haoyinag/AgentQuota/security/advisories/new).

Please include:
- A description of the vulnerability and potential impact
- Steps to reproduce or a minimal proof of concept
- Affected `agent-quota` version and OS

We aim to acknowledge reports within **72 hours** and coordinate a fix and disclosure timeline with you.
