# Security Policy

## Security Model & Scope

Because **qing** is a local HTTP/HTTPS man-in-the-middle (MITM) debugging proxy, understanding its intended trust boundaries is essential:

1. **Dynamic Local Root CA**: Each installation generates its own unique Root CA key pair locally on first launch (never shipped prebuilt in source or release artifacts). On Android, `android:allowBackup="false"` is enforced to prevent backing up CA private keys or pairing credentials. Treat your local CA private key as highly sensitive and never share it.
2. **Local Management API & Trust Boundary**: The UI/API server binds to loopback (`127.0.0.1`) and restricts `/api/*` to loopback clients (`lanGuard`), enforcing same-origin `Origin` and `Content-Type: application/json` checks against browser CSRF and DNS rebinding. Note that other non-browser processes running under the same local OS user share loopback trust with `/api/*` (standard for local developer debugging proxies); avoid running untrusted local software alongside active capture sessions.
3. **LAN Collaboration Authorization**: `GET /qing/ping` exposes only non-sensitive discovery metadata and never returns authorization credentials. Sensitive collaboration endpoints (`/qing/collab/*`, including sub-CA issuance and rule mutations) require a per-process 128-bit random `pairToken` verified in constant time. This token is served strictly to loopback (`/api/network`) and transferred to mobile devices only via explicit desktop QR code scanning or manual copy. Separately, `POST /qing/appinfo` and `POST /qing/appinfo/missing` accept private-LAN requests without `pairToken` solely to preserve zero-config compatibility with Clash Meta for Android (CMFA) app metadata sync; these endpoints only update app display names/icons, never expose captured traffic, strictly validate package names without filesystem path interpolation, and enforce body (8 MB) and entry-count (5,000) limits.
4. **Release Signing**: Official Android release APKs built via GitHub Actions require configured Keystore Secrets; if signing secrets are absent, CI explicitly produces `-unsigned.apk` artifacts rather than falling back to the publicly known Android debug key.
5. **Authorized Use Only**: Only install the generated CA and intercept traffic on devices and networks you own or have explicit authorization to test.

## Supported Versions

Security fixes are provided for the latest released `1.x` version:

| Version | Supported |
|---|---|
| `1.x` (latest) | Yes |
| `< 1.0` | No |

## Reporting a Vulnerability

**Please do not open a public GitHub Issue for security vulnerabilities.**

Instead, please report security issues privately via **GitHub Security Advisories**:

- https://github.com/qover12/qing/security/advisories/new

When reporting, please include:

- Affected platform(s) and version (`Windows`, `macOS`, `Android`, or `core`)
- Clear reproduction steps or a minimal proof-of-concept
- Potential impact and any suggested mitigation

We aim to acknowledge reports within **5 business days** and coordinate disclosure once a fix is ready.
