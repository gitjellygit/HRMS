# JellyGit Work Connect — employee-only signed releases

This is an internal-use application for company-managed Windows 10/11 devices.
**Private distribution does not bypass Windows Smart App Control.** Smart App
Control expects a code signature from a certificate authority in Microsoft's
Trusted Root Program; a locally self-signed certificate is not sufficient.

## One-time JellyGit setup (company action)

1. Purchase an **organization-validated (OV) Windows code-signing certificate**
   from a CA that chains to the Microsoft Trusted Root Program. Apply under the
   **exact legal business name** to be displayed in the Windows publisher
   dialog. EV can also be used; it is not essential for Smart App Control.
   The provider verifies the legal entity before issuing the credential.
2. Follow the provider's required HSM/USB hardware-token or approved cloud-HSM
   procedure. Modern OV private keys must use hardware-backed storage. Never
   export or upload a signing private key, PFX, token PIN, or HSM credentials to
   GitHub secrets, chat, a shared drive, or employee computers.
3. On a dedicated signing workstation install the vendor token/HSM software,
   the certificate in the Windows Personal cert store, and Windows SDK
   **Signing Tools for Desktop Apps** (SignTool).
4. Confirm the installed certificate has EKU **Code Signing** and its legal
   organization matches JellyGit's registered entity. An unsigned build cannot
   be turned into a publicly trusted release by changing Go source or
   renaming its extension.

Microsoft Artifact Signing Public Trust is an option only if JellyGit's legal
entity is eligible under Microsoft's geographic/business requirements. If the
entity is India-registered and not eligible, use an independent public CA
instead of trying to change the account's Azure region.

## Each release (trusted signing workstation)

1. Review the changes; ensure PR checks and the Windows companion cross-build
   have passed for the **exact commit** being released.
2. Download the GitHub Actions **UNSIGNED-PILOT** artifact ZIP from the trusted
   repository, extract the EXE and original SHA256SUMS.txt.
3. Verify the *unsigned* download matches the supplied manifest in PowerShell:

       $exe = ".\JellyGit_Work_Connect_Windows_v0.8.3.exe"
       $expected = ((Get-Content .\SHA256SUMS.txt -First 1) -split "\s+")[0]
       $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $exe).Hash
       if ($actual -ine $expected) { throw "Build artifact checksum mismatch" }

4. Connect the hardware token / unlock the managed HSM. Identify the
   certificate thumbprint from Windows certificate manager (certmgr.msc)
   without displaying or exporting the private key.
5. Run the signing script from this directory (adjust version and thumbprint):

       .\release\Sign-WorkConnect.ps1 `
         -InputExe $exe `
         -CertificateThumbprint "THUMBPRINT_FROM_CERTIFICATE" `
         -ExpectedPublisher "JellyGit" `
         -OutputDirectory ".\signed-release"

   The script uses SHA-256 Authenticode signatures and an RFC3161 timestamp,
   checks certificate validity, verifies the signed file with SignTool's
   **/pa** policy and Get-AuthenticodeSignature, and writes a **new** signed
   SHA256SUMS manifest. Signing modifies EXE bytes: the unsigned checksum is
   not the final signed checksum.
6. Scan the signed EXE using Microsoft Defender and your organization's
   malware scanning tools. Pilot it on at least one real Windows 11 device
   with Smart App Control enabled. Verify Windows **Publisher** identity.
7. Distribute only the **signed-release** EXE and its matching checksum.
   An authenticated, employee-only portal or managed software distribution
   is preferable to an unrestricted public link. Protect the file from
   changes and use access-controlled distribution.
8. Employee installation: obtain appropriate monitoring notice/authorization,
   copy the signed EXE to a durable approved folder (not a temporary email
   attachment folder), double-click it, and confirm the tray app reports to
   HRMS. An EXE is a portable app, not an MSI installer: double-clicking it
   starts the process. Windows auto-start/install/update requires a separate
   managed deployment mechanism.

## Verification / troubleshooting

On an employee test machine:

    Get-AuthenticodeSignature .\JellyGit_Work_Connect_Windows_v0.8.3.exe |
      Select-Object Status, StatusMessage, SignerCertificate

    Get-FileHash .\JellyGit_Work_Connect_Windows_v0.8.3.exe -Algorithm SHA256

The signature must show **Valid** and the expected publisher. A trusted
signature is important but does not promise that every security engine or
company app-control policy will accept the software. If Smart App Control
still blocks it, inspect the Windows CodeIntegrity events and the signer
chain, and test against Microsoft's guidance. Do **not** turn off Smart
App Control or Defender to force an install.

An unsigned GitHub Actions artifact is always for development/pilot testing;
never email it as the employee release. This procedure intentionally keeps
private-key operations outside cloud GitHub runners.

Official references:
- https://learn.microsoft.com/windows/apps/develop/smart-app-control/code-signing-for-smart-app-control
- https://learn.microsoft.com/windows/apps/package-and-deploy/code-signing-options
- https://learn.microsoft.com/windows/security/application-security/application-control/smart-app-control
