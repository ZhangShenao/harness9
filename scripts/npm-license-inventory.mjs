#!/usr/bin/env node
/**
 * Repeatable ASF dependency license inventory for npm lockfiles.
 *
 * Reads:
 *   - web/package-lock.json
 *   - desktop/frontend/package-lock.json
 *   - website/package-lock.json
 *
 * Usage:
 *   node scripts/npm-license-inventory.mjs
 *
 * Notes:
 *   - Uses only Node.js built-in modules and works on a clean checkout without
 *     running `npm ci`.
 *   - Classifies SPDX license expressions into ASF Category A, Category B,
 *     Category X, or "unknown / missing license field" following
 *     docs/apache-readiness/license-audit.md and
 *     https://www.apache.org/legal/resolved.html.
 *   - Packages without a `license` field are never guessed as Category A and
 *     are always listed separately under "Unknown / Missing `license` Field".
 *     If `node_modules` happens to exist locally, the script notes whether an
 *     installed license file is present without changing the classification.
 */

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

const LOCKFILES = [
  "web/package-lock.json",
  "desktop/frontend/package-lock.json",
  "website/package-lock.json",
];

// ASF Third Party License Policy categories (https://www.apache.org/legal/resolved.html)
const CATEGORY_A = new Set([
  "0BSD",
  "Apache-2.0",
  "BlueOak-1.0.0",
  "BSD-1-Clause",
  "BSD-2-Clause",
  "BSD-3-Clause",
  "BSL-1.0",
  "CC0-1.0",
  "HPND",
  "ISC",
  "MIT",
  "MIT-0",
  "NCSA",
  "PostgreSQL",
  "PSF-2.0",
  "Python-2.0",
  "SGI-B-2.0",
  "Unicode-3.0",
  "UNICODE-DFS-2016",
  "Unlicense",
  "UPL-1.0",
  "Zlib",
]);

const CATEGORY_B = new Set([
  "CC-BY-2.0",
  "CC-BY-2.5",
  "CC-BY-3.0",
  "CC-BY-4.0",
  "CDDL-1.0",
  "CDDL-1.1",
  "CPL-1.0",
  "EPL-1.0",
  "EPL-2.0",
  "MPL-1.1",
  "MPL-2.0",
]);

const CATEGORY_X = new Set([
  "AGPL-1.0",
  "AGPL-1.0-only",
  "AGPL-1.0-or-later",
  "AGPL-3.0",
  "AGPL-3.0-only",
  "AGPL-3.0-or-later",
  "BSL-1.1",
  "CC-BY-NC-4.0",
  "CC-BY-SA-4.0",
  "CPAL-1.0",
  "EUPL-1.2",
  "GPL-1.0",
  "GPL-1.0-only",
  "GPL-1.0-or-later",
  "GPL-2.0",
  "GPL-2.0-only",
  "GPL-2.0-or-later",
  "GPL-3.0",
  "GPL-3.0-only",
  "GPL-3.0-or-later",
  "JSON",
  "LGPL-2.0",
  "LGPL-2.0-only",
  "LGPL-2.0-or-later",
  "LGPL-2.1",
  "LGPL-2.1-only",
  "LGPL-2.1-or-later",
  "LGPL-3.0",
  "LGPL-3.0-only",
  "LGPL-3.0-or-later",
  "OSL-3.0",
  "SSPL-1.0",
  "UNLICENSED",
]);

function classifyToken(licenseId) {
  if (CATEGORY_A.has(licenseId)) return "A";
  if (CATEGORY_B.has(licenseId)) return "B";
  if (CATEGORY_X.has(licenseId)) return "X";
  return "unknown";
}

function tokenizeSpdx(expr) {
  const tokens = [];
  let i = 0;
  while (i < expr.length) {
    const ch = expr[i];
    if (/\s/.test(ch)) {
      i += 1;
      continue;
    }
    if (ch === "(" || ch === ")") {
      tokens.push(ch);
      i += 1;
      continue;
    }
    let j = i;
    while (j < expr.length && !/[\s()]/.test(expr[j])) {
      j += 1;
    }
    tokens.push(expr.slice(i, j));
    i = j;
  }
  return tokens;
}

function combineOr(left, right) {
  if (left === "A" || right === "A") return "A";
  if (left === "B" || right === "B") return "B";
  if (left === "unknown" || right === "unknown") return "unknown";
  return "X";
}

function combineAnd(left, right) {
  if (left === "X" || right === "X") return "X";
  if (left === "unknown" || right === "unknown") return "unknown";
  if (left === "B" || right === "B") return "B";
  return "A";
}

function classifyLicense(rawLicense) {
  if (typeof rawLicense !== "string" || rawLicense.trim() === "") {
    return "unknown";
  }

  const tokens = tokenizeSpdx(rawLicense.trim());
  if (tokens.length === 0) return "unknown";

  let pos = 0;

  function parseOr() {
    let result = parseAnd();
    while (tokens[pos] === "OR") {
      pos += 1;
      result = combineOr(result, parseAnd());
    }
    return result;
  }

  function parseAnd() {
    let result = parsePrimary();
    while (tokens[pos] === "AND") {
      pos += 1;
      result = combineAnd(result, parsePrimary());
    }
    return result;
  }

  function parsePrimary() {
    const tok = tokens[pos];
    if (tok === undefined) {
      throw new Error("unexpected end of SPDX expression");
    }
    if (tok === "(") {
      pos += 1;
      const result = parseOr();
      if (tokens[pos] !== ")") {
        throw new Error("unclosed parenthesis in SPDX expression");
      }
      pos += 1;
      return result;
    }
    if (tok === ")" || tok === "AND" || tok === "OR" || tok === "WITH") {
      throw new Error(`unexpected SPDX token: ${tok}`);
    }
    pos += 1;
    // Conservatively treat licenses with SPDX exceptions as unknown unless
    // explicitly reviewed.
    if (tokens[pos] === "WITH") {
      pos += 1;
      if (tokens[pos] === undefined) {
        throw new Error("missing exception identifier after WITH");
      }
      pos += 1;
      return "unknown";
    }
    return classifyToken(tok);
  }

  try {
    const category = parseOr();
    if (pos !== tokens.length) {
      return "unknown";
    }
    return category;
  } catch {
    return "unknown";
  }
}

function extractPackageName(pkgKey, entry) {
  if (typeof entry.name === "string" && entry.name.trim() !== "") {
    return entry.name.trim();
  }
  const marker = "node_modules/";
  const idx = pkgKey.lastIndexOf(marker);
  if (idx !== -1) {
    return pkgKey.slice(idx + marker.length);
  }
  return pkgKey;
}

function inspectInstalledLicenseFile(lockfileDir, pkgKey) {
  const nodeModulesRoot = path.join(lockfileDir, "node_modules");
  if (!fs.existsSync(nodeModulesRoot)) {
    return "not installed (`node_modules` absent)";
  }
  const pkgDir = path.join(lockfileDir, pkgKey);
  if (!fs.existsSync(pkgDir)) {
    return "package directory absent";
  }
  let entries;
  try {
    entries = fs.readdirSync(pkgDir, { withFileTypes: true });
  } catch {
    return "unreadable";
  }
  const match = entries.find(
    (item) => item.isFile() && /^licen[cs]e(\.(md|txt))?$/i.test(item.name),
  );
  if (!match) {
    return "no license file found";
  }
  return `\`${match.name}\` present (not auto-classified)`;
}

function escapeMarkdownCell(value) {
  return String(value).replace(/\r?\n/g, " ").replace(/\|/g, "\\|");
}

function readLockfileInventory(relLockfilePath) {
  const absPath = path.join(REPO_ROOT, relLockfilePath);
  const lockfileDir = path.dirname(absPath);
  const lock = JSON.parse(fs.readFileSync(absPath, "utf8"));

  if (!lock || typeof lock !== "object" || !lock.packages || typeof lock.packages !== "object") {
    throw new Error(`${relLockfilePath}: missing lockfile v2/v3 "packages" map`);
  }

  const packages = [];
  for (const [pkgKey, entry] of Object.entries(lock.packages)) {
    if (pkgKey === "" || !entry || typeof entry !== "object" || entry.link === true) {
      continue;
    }
    const name = extractPackageName(pkgKey, entry);
    const version =
      typeof entry.version === "string" && entry.version.trim() !== ""
        ? entry.version.trim()
        : "(unknown)";
    const hasLicenseField =
      typeof entry.license === "string" && entry.license.trim() !== "";
    const license = hasLicenseField ? entry.license.trim() : "(missing)";
    const dev = entry.dev === true;
    const category = hasLicenseField ? classifyLicense(license) : "unknown";
    const installedLicenseNote =
      category === "unknown"
        ? inspectInstalledLicenseFile(lockfileDir, pkgKey)
        : "";

    packages.push({
      lockfile: relLockfilePath,
      name,
      version,
      license,
      dev,
      category,
      installedLicenseNote,
    });
  }

  packages.sort(
    (a, b) =>
      a.name.localeCompare(b.name) ||
      a.version.localeCompare(b.version) ||
      a.license.localeCompare(b.license),
  );

  return packages;
}

function summarize(packages) {
  const summary = {
    total: packages.length,
    dev: 0,
    A: 0,
    B: 0,
    X: 0,
    unknown: 0,
  };
  for (const pkg of packages) {
    if (pkg.dev) summary.dev += 1;
    summary[pkg.category] += 1;
  }
  return summary;
}

function renderPackageTable(packages, includeInstalledNote = false) {
  if (packages.length === 0) {
    return "_None._\n";
  }
  const lines = includeInstalledNote
    ? [
        "| Lockfile | Package | Version | License Field | Dev-only | Installed License File |",
        "| --- | --- | --- | --- | --- | --- |",
      ]
    : [
        "| Lockfile | Package | Version | License Field | Dev-only |",
        "| --- | --- | --- | --- | --- |",
      ];

  for (const pkg of packages) {
    const base = [
      `\`${escapeMarkdownCell(pkg.lockfile)}\``,
      `\`${escapeMarkdownCell(pkg.name)}\``,
      `\`${escapeMarkdownCell(pkg.version)}\``,
      pkg.license === "(missing)"
        ? "(missing)"
        : `\`${escapeMarkdownCell(pkg.license)}\``,
      pkg.dev ? "yes" : "no",
    ];
    if (includeInstalledNote) {
      base.push(escapeMarkdownCell(pkg.installedLicenseNote));
    }
    lines.push(`| ${base.join(" | ")} |`);
  }
  return `${lines.join("\n")}\n`;
}

function main() {
  const perLockfile = LOCKFILES.map((lockfile) => {
    const packages = readLockfileInventory(lockfile);
    return { lockfile, packages, summary: summarize(packages) };
  });

  const allPackages = perLockfile.flatMap((item) => item.packages);
  const total = summarize(allPackages);

  const byCategory = {
    unknown: allPackages.filter((pkg) => pkg.category === "unknown"),
    X: allPackages.filter((pkg) => pkg.category === "X"),
    B: allPackages.filter((pkg) => pkg.category === "B"),
    A: allPackages.filter((pkg) => pkg.category === "A"),
  };

  const out = [];
  out.push("# npm Dependency License Inventory");
  out.push("");
  out.push("Generated by `node scripts/npm-license-inventory.mjs`.");
  out.push(
    "Dual `OR` expressions are classified under their most permissive ASF option (for example, `(MPL-2.0 OR Apache-2.0)` counts as Category A via `Apache-2.0`). Missing or unrecognized license fields are reported as unknown for manual review.",
  );
  out.push("");
  out.push("## Summary");
  out.push("");
  out.push(
    "| Lockfile | Packages | Dev-only | Category A | Category B | Category X | Unknown / Missing |",
  );
  out.push("| --- | ---: | ---: | ---: | ---: | ---: | ---: |");
  for (const item of perLockfile) {
    const s = item.summary;
    out.push(
      `| \`${item.lockfile}\` | ${s.total} | ${s.dev} | ${s.A} | ${s.B} | ${s.X} | ${s.unknown} |`,
    );
  }
  out.push(
    `| **Total** | **${total.total}** | **${total.dev}** | **${total.A}** | **${total.B}** | **${total.X}** | **${total.unknown}** |`,
  );
  out.push("");

  out.push("## Unknown / Missing `license` Field");
  out.push("");
  out.push(renderPackageTable(byCategory.unknown, true).trimEnd());
  out.push("");

  out.push("## ASF Category X (Disallowed)");
  out.push("");
  out.push(renderPackageTable(byCategory.X).trimEnd());
  out.push("");

  out.push("## ASF Category B (Weak Copyleft / Attributed Data)");
  out.push("");
  out.push(renderPackageTable(byCategory.B).trimEnd());
  out.push("");

  out.push("## ASF Category A (Allowed)");
  out.push("");
  out.push(renderPackageTable(byCategory.A).trimEnd());
  out.push("");

  process.stdout.write(`${out.join("\n")}`);
}

main();
