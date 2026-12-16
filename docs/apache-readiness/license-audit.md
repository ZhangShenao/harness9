# ASF Dependency License Audit Report

**Audit date**: 2026-12-16
**Scope**: Root Go module (`go.mod`), macOS Desktop Go module (`desktop/go.mod`), Web Console (`web/package-lock.json`), Desktop Frontend (`desktop/frontend/package-lock.json`).
**Policy reference**: [Apache Software Foundation 3rd Party License Policy](https://www.apache.org/legal/resolved.html) (Category A = allowed; Category B = weak copyleft / binary-only or attributed data; Category X = disallowed, e.g., GPL/LGPL/AGPL/SSPL).

---

## Executive Summary

| Component | Manifest | Packages Audited | Category A | Category B | Category X | Status |
| --------- | -------- | ---------------- | ---------- | ---------- | ---------- | ------ |
| Core Runtime & SDK (Go) | `go.mod` | 54 | 54 (100%) | 0 | 0 | **ASF Clean** |
| Desktop Shell (Go / Wails) | `desktop/go.mod` | 79 | 79 (100%) | 0 | 0 | **ASF Clean** |
| Web Console (npm) | `web/package-lock.json` | 254 | 253 | 1 (dev-only) | 0 | **ASF Clean for Source Releases** |
| Desktop Frontend (npm) | `desktop/frontend/package-lock.json` | 220 | 219 | 1 (dev-only) | 0 | **ASF Clean for Source Releases** |

**Key takeaway**: Zero Category X (GPL / LGPL / AGPL / SSPL / proprietary) dependencies exist anywhere in the repository.

---

## Detailed Breakdown

### 1. Root Go Module (`go.mod`)

All 54 direct and indirect Go modules use ASF Category A licenses:

- **Apache-2.0**: `github.com/openai/openai-go/v3`, `go.opentelemetry.io/otel*`, `google.golang.org/grpc`, `google.golang.org/genproto/googleapis/*`, `github.com/go-logr/*`, `github.com/wk8/go-ordered-map/v2`, `gopkg.in/yaml.v3`
- **MIT**: `github.com/anthropics/anthropic-sdk-go`, `github.com/JohannesKaufmann/html-to-markdown`, `github.com/go-shiori/go-readability`, `github.com/go-shiori/dom`, `github.com/tidwall/{gjson,match,pretty,sjson}`, `github.com/invopop/jsonschema`, `github.com/mailru/easyjson`, `github.com/buger/jsonparser`, `github.com/cenkalti/backoff/v5`, `github.com/cespare/xxhash/v2`, `github.com/yuin/goldmark`, etc.
- **BSD-3-Clause / BSD-2-Clause**: `modernc.org/{sqlite,libc,mathutil,memory}`, `golang.org/x/{net,sync,sys,text}`, `google.golang.org/protobuf`, `github.com/google/uuid`, `github.com/PuerkitoBio/goquery`, `github.com/andybalholm/cascadia`, `github.com/grpc-ecosystem/grpc-gateway/v2`, etc.

### 2. Desktop Go Module (`desktop/go.mod`)

All 79 direct and indirect Go modules (including `github.com/wailsapp/wails/v2` and its platform bindings) use ASF Category A licenses: **Apache-2.0**, **MIT**, **BSD-3-Clause**, **BSD-2-Clause**, and **ISC** (`github.com/jchv/go-winloader`).

### 3. Frontend npm Dependencies (`web/` & `desktop/frontend/`)

- **Category A (99.6%)**: `MIT`, `ISC`, `Apache-2.0`, `BSD-3-Clause`.
- **Single Category B finding (dev-only)**:
  - `node_modules/caniuse-lite` (`1.0.30001833` in `web/`, `1.0.30001820` in `desktop/frontend/`) — licensed under **`CC-BY-4.0`**.
  - **Assessment**: `caniuse-lite` is a `devDependency` browser-compatibility data table used only during Vite/PostCSS builds and is **not bundled into ASF source releases**. Under ASF Legal Policy, `CC-BY-4.0` is permissible for build-time / unbundled dev dependencies and must simply be excluded from source release tarballs (and attributed if ever shipped inside a convenience binary).

---

## Pre-Incubation IP & Licensing Checklist

To prepare for a formal Apache Incubator donation (IP Clearance + SGA):

1. **Continuous CI enforcement**: `.github/workflows/compliance.yml` runs Apache SkyWalking Eyes (`license-eye dependency check`) on `go.mod` and `desktop/go.mod` plus DCO `Signed-off-by` validation on every PR.
2. **MIT to Apache-2.0 relicensing**: Obtain written consent from all existing external contributors (currently 4 single-PR contributors) before switching the root `LICENSE` from MIT to Apache-2.0 and adding standard ASF headers + `NOTICE`.
3. **Podling Name Search (PNS)**: Evaluate trademark clearance for the name `harness9` (notably against Harness.io) before submitting an ASF Incubator proposal.
