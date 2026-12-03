# JellyGit Activity Companion v0.8.3 (Windows pilot)

**Internal employee distribution:** the Actions artifact is unsigned and may be blocked by Smart App Control. See [SIGNING.md](SIGNING.md) for CA certificate issuance, signed release preparation, verification, and private employee distribution. Do not disable endpoint security to run the unsigned build.

This portable Windows tray executable is built from the user's v0.5 Go source and adapted for **automatic pending device registration**, without manually creating a configuration file.

Build on a workstation with Go:
```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags='-s -w -H windowsgui' -o JellyGit_Activity_Companion_Windows_v0.8.3.exe main.go
```

On first run it detects Windows hostname, calls `https://api-hrms.jellygit.com/activity-agent/register-auto` and automatically saves its device bearer token under the running user's local AppData directory. If offline, it retries. No activity should be collected until the backend reports that HR assigned an active employee. Assigned status is rechecked periodically.

The API requires `HRMS_ACTIVITY_AUTO_REGISTER_ENABLED=true` and the migration from PR #57 applied. Rate-limit this untrusted endpoint at the edge. **A self-reported hostname is not evidence of company device identity.** HR must verify the company asset and provide monitoring notice before assignment. The tray provides visible notice. Screenshots are available only after HR enables the policy and a visible employee acknowledgement. Keystrokes and URLs are not captured.

**Release gates:** source review, Windows 10/11 end-to-end tests against Hostinger, authenticated role checks, reconnection/revocation verification, employee privacy review, signing and malware scan. No build artifacts or developer secrets should be committed to GitHub. This is a portable EXE, not a service or MSI installer.
## v0.8.3 reliability
- Every accepted monitoring heartbeat is acknowledged; failures are retried after about 10 seconds rather than silently swallowed.
- Temporary assignment-check failures preserve the last verified HR assignment. Definitive pending, rejected, or revoked status still pauses monitoring.
- Diagnostic connection events (no bearer token, application names, or browsing details) are written to `%LOCALAPPDATA%\\JellyGitActivity\\connection.log` with rotation at 64 KiB.
- Windows sleep/resume and network disruptions should be tested on the actual laptop before distribution. Do not treat a running process or internet access as proof of successful data reporting.
- The tray window shows the last accepted heartbeat, and the user can exit with a reason.

## Browser tab monitoring boundary
This pilot records only foreground application names and aggregate active/idle time, not Chrome tabs, URLs, page titles, page content, or typing. Domain-level reporting would require a separate approved managed-browser extension, explicit employee notice, a work-domain allowlist, and security/privacy review. Do not equate browser time with employee productivity.

## Screenshot pilot (v0.8.3)
Screenshots are **disabled by default**, including after an EXE update. HR must explicitly enable the policy on an assigned device in HRMS, the server must be configured with \`HRMS_SCREENSHOTS_ENABLED=true\` and \`HRMS_SCREENSHOT_FERNET_KEY\`, and the employee must acknowledge the notice on their company work device using the visible tray status window. No automatic, covert opt-in is implemented.

Once both approvals are recorded, the companion takes an image of the primary work desktop approximately every 5 minutes when active; only a JPEG at up to 1280x720 is uploaded. It cannot provide reliable per-Chrome-tab history. The encrypted screenshots are stored in the private uploads volume; PostgreSQL stores metadata only. HR-accessible images expire after seven days, and the background worker deletes expired files. Do not use this pilot on personal laptops or before the employee privacy notice/authorization is in place. Screenshots can contain sensitive information; do not enable them without appropriate policy, exclusions and review.

Generate the server-only key once with \`python -c 'from cryptography.fernet import Fernet; print(Fernet.generate_key().decode())'\` and add it to your protected production environment as \`HRMS_SCREENSHOT_FERNET_KEY\`. Never commit or share that secret. Key rotation must be planned because the old key is needed to read existing encrypted screenshots. For high-assurance production, use managed object storage/KMS and retention automation.

Before the first acknowledgement employees may choose 'Not now'. After acknowledgement, screenshot controls disappear from the status window; HR manages device screenshot policy. The status window's X button hides it to the system tray and does not stop reporting. Explicit 'Exit Work Connect' still requires a reason. A device paused under an older version can re-acknowledge the policy. Best-effort sensitive-app exclusions are applied; this cannot guarantee redaction of sensitive content within browser windows. Use only on approved work desktops with clear notice.

## Windows UI freeze fix introduced in v0.8.1
The Win32 message-loop goroutine is pinned to the window-creating OS thread using runtime.LockOSThread. This is required for Win32 GUI thread affinity. The initial status timer no longer re-enters tick from WM_CREATE. Regression test manually on a Windows desktop: open from tray, type in the reason box, Cancel, Confirm exit (including with internet disconnected), relaunch, and check heartbeat recovery. This is a cross-compiled pilot until verified on an actual laptop.

## Screenshot upload MIME fix (v0.8.3)
The Windows client now explicitly labels the multipart JPEG file part as `image/jpeg`. Go's default `CreateFormFile` labels it `application/octet-stream`, which the screenshot API correctly rejects with HTTP 415. The server continues to require valid JPEG content, and no screenshot file or bearer token is written to diagnostic logs.
