# JellyGit Activity Companion v0.7 (Windows pilot)

This portable Windows tray executable is built from the user's v0.5 Go source and adapted for **automatic pending device registration**, without manually creating a configuration file.

Build on a workstation with Go:
```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags='-s -w -H windowsgui' -o JellyGit_Activity_Companion_Windows_v0.7.exe main.go
```

On first run it detects Windows hostname, calls `https://api-hrms.jellygit.com/activity-agent/register-auto` and automatically saves its device bearer token under the running user's local AppData directory. If offline, it retries. No activity should be collected until the backend reports that HR assigned an active employee. Assigned status is rechecked periodically.

The API requires `HRMS_ACTIVITY_AUTO_REGISTER_ENABLED=true` and the migration from PR #57 applied. Rate-limit this untrusted endpoint at the edge. **A self-reported hostname is not evidence of company device identity.** HR must verify the company asset and provide monitoring notice before assignment. The tray provides visible notice. No covert recording, screenshots, keystrokes or URLs are implemented.

**Release gates:** source review, Windows 10/11 end-to-end tests against Hostinger, authenticated role checks, reconnection/revocation verification, employee privacy review, signing and malware scan. No build artifacts or developer secrets should be committed to GitHub. This is a portable EXE, not a service or MSI installer.
## v0.7 reliability
- Every accepted monitoring heartbeat is acknowledged; failures are retried after about 10 seconds rather than silently swallowed.
- Temporary assignment-check failures preserve the last verified HR assignment. Definitive pending, rejected, or revoked status still pauses monitoring.
- Diagnostic connection events (no bearer token, application names, or browsing details) are written to `%LOCALAPPDATA%\\JellyGitActivity\\connection.log` with rotation at 64 KiB.
- Windows sleep/resume and network disruptions should be tested on the actual laptop before distribution. Do not treat a running process or internet access as proof of successful data reporting.
- The tray window shows the last accepted heartbeat, and the user can exit with a reason.

## Browser tab monitoring boundary
This pilot records only foreground application names and aggregate active/idle time, not Chrome tabs, URLs, page titles, page content, or typing. Domain-level reporting would require a separate approved managed-browser extension, explicit employee notice, a work-domain allowlist, and security/privacy review. Do not equate browser time with employee productivity.
