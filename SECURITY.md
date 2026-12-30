# Security Policy

English | [简体中文](SECURITY.zh-CN.md)

## Supported Versions

Security fixes are provided for the latest release line on `master`:

| Version | Supported |
| ------- | --------- |
| `v2.x`  | Yes       |
| `v1.x`  | Best-effort critical security fixes only |

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub issues.**

Instead, please report them privately through one of the following channels:

1. **GitHub Private Vulnerability Reporting** (preferred): Open a draft advisory at [https://github.com/ZhangShenao/harness9/security/advisories/new](https://github.com/ZhangShenao/harness9/security/advisories/new).
2. **Email**: Send details to `zhangshenaohappy@gmail.com` with the subject prefix `[SECURITY] harness9`.

Please include as much of the following information as possible:

- Affected component (e.g., `internal/sandbox`, `internal/tools/web_safety.go`, `internal/hooks`, `internal/httpapi`, `desktop/`)
- Step-by-step reproduction instructions or proof-of-concept
- Potential security impact (e.g., sandbox escape, SSRF bypass, path traversal, arbitrary command execution, credential leak)
- Any suggested fix or mitigation

### Response Timeline

- **Acknowledgement**: Within 48 hours
- **Initial triage & severity assessment**: Within 5 business days
- **Coordinated disclosure**: We will work with you on a patch and release timeline before publishing an advisory.

## Security Architecture Highlights

Because **harness9** executes model-driven tools on developer machines and servers, security is a first-class design requirement:

- **Sandbox isolation**: available on the macOS desktop app (Docker when the sandbox setting is unset, local execution when `SANDBOX_ENABLED=false`, Seatbelt/`sandbox-exec` when selected). The public Go SDK and `harness9-server` run built-in tools, including bash, in the local process and do not provide a sandbox option. Docker containers use `--cap-drop all`, `--security-opt no-new-privileges:true`, and `--pids-limit 256`.
- **Desktop workspace approvals (HITL)**: Three-level permission hooks (`allow` / `deny` / `ask`), high-risk command guards, and sensitive path protection (`~/.ssh`, `~/.aws`, etc.).
- **Path traversal prevention**: File tools validate and resolve symlinks against the configured workspace root.
- **SSRF defense**: `web_search` and `web_fetch` enforce scheme validation, DNS resolution, private/loopback/link-local IPv4 & IPv6 blocking, and per-hop redirect re-validation.

The SDK caller chooses which tools to expose. The HTTP server registers built-in tools without desktop approval hooks. Keep it on loopback.

`harness9-server` additionally:

- Accepts only loopback `Host` values by default (`localhost`, `127.0.0.1`, `::1`), plus names listed in `HARNESS9_ALLOWED_HOSTS` or the non-loopback listen host.
- Rejects browser requests whose `Origin` is neither the current host nor the CORS allowlist, on every method.
- Requires an API token for `/runs` and `/api`. The token comes from `--token`, `HARNESS9_API_TOKEN`, or a value generated at startup. Open the printed console URL so the web UI can store the token. CLI clients should send `Authorization: Bearer <token>`. `/healthz` stays unauthenticated for process checks.

Prompts and tool results can reach the configured model endpoint.
