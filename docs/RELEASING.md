# Releasing the Mac and Windows apps

A release is one tag push. The **Release** workflow (`.github/workflows/release.yml`) then:

1. builds `Fetchup.app` (universal, with Postgres inside) with the tag's version,
2. makes `Fetchup-<version>.dmg` (drag to Applications), `Fetchup-<version>-mac.zip` (what Sparkle installs) and `SHA256SUMS.txt`,
3. signs the zip for Sparkle and creates the GitHub release with those files,
4. writes the update feed, `marketing-website/public/appcast.xml`, commits it to `main`, and redeploys the website so the feed is live at <https://fetchup.dev/appcast.xml>.

Installed apps check that feed once a day and on **Check for Updates…** in the menu.

## Make a release

```bash
# optional: release notes (otherwise GitHub writes them from the commits)
$EDITOR docs/releases/v0.2.0.md && git add docs/releases && git commit -m "Notes for 0.2.0" && git push

git tag v0.2.0
git push origin v0.2.0
```

Versions are `MAJOR.MINOR.PATCH`. The build number (`CFBundleVersion`, which Sparkle compares) is the commit count, so it always goes up.

## License notices

Both apps contain `LICENSE.txt` and `THIRD-PARTY-NOTICES.txt`, linked from Settings › General. The build scripts write the notices with `internal/tools/notices`, from the licenses of what is in that build. The build fails if something has no license listed, or if Postgres, Sparkle or Velopack changed version; `main.go` there says what to do.

## One-time setup: the update-signing key

Sparkle accepts an update only if it is signed with the private key matching `SUPublicEDKey` in `apps/mac/Info.plist`. The key was made with Sparkle's `generate_keys --account todo-for-ai` and lives in the login Keychain of the Mac that made it.

The workflow needs a copy as the repository secret `SPARKLE_PRIVATE_KEY`. With the Sparkle release's `bin/` folder at hand:

```bash
./generate_keys --account todo-for-ai -x /tmp/sparkle-key.txt
gh secret set SPARKLE_PRIVATE_KEY < /tmp/sparkle-key.txt
rm /tmp/sparkle-key.txt
```

Keep the Keychain item (or a backup of it in a password manager). If the key is lost, installed apps can't take signed updates any more: they would need a manual reinstall of a build with a new public key.

## Releasing from a Mac instead

```bash
SPARKLE_BIN=/path/to/Sparkle-2.11.0/bin scripts/release.sh 0.2.0
```

This signs with the Keychain key (macOS asks once to let `sign_update` use it) and leaves everything in `dist/release/` plus the new `appcast.xml`; create the release and push the feed by hand.

## Signing and notarization

With the secrets below, the Release workflow signs the app with the Developer ID certificate (hardened runtime on), notarizes and staples the app, then does the same for the `.dmg`. The Sparkle zip is made from the stapled app. If Apple rejects a file, the release stops and prints Apple's log.

Without `DEVELOPER_ID_P12` the workflow warns and makes an **ad-hoc signed** build. Those need **Open Anyway** in System Settings › Privacy & Security on first launch, and are signed without the hardened runtime: its library validation refuses to load Sparkle.framework when nothing has a team ID.

### One-time setup

1. **Certificate.** In Xcode › Settings › Accounts, pick the team, then **Manage Certificates… › + › Developer ID Application**. Only the team's Account Holder can make one. (An "Apple Development" or "Apple Distribution" certificate doesn't work here.)
2. **Export it.** In Keychain Access › My Certificates, right-click "Developer ID Application: …" › **Export**, as a `.p12` with a password. Keep a backup in a password manager.
3. **Notary key.** In App Store Connect › Users and Access › Integrations › App Store Connect API, make a **Team Key** with the Developer role. Download the `.p8` (possible only once) and note the Key ID and Issuer ID.
4. **Repository secrets.** Commands without a value ask for it:

```bash
base64 -i /path/to/developer-id.p12 | gh secret set DEVELOPER_ID_P12
gh secret set DEVELOPER_ID_P12_PASSWORD
gh secret set NOTARY_KEY < /path/to/AuthKey_XXXXXXXXXX.p8
gh secret set NOTARY_KEY_ID
gh secret set NOTARY_ISSUER_ID
```

Then run **Actions › Release › Run workflow** with `windows_tag` empty: it signs and notarizes a 0.0.1 build without releasing anything. The `.dmg` and the zip stay on the run's page for 7 days, as the artifact `mac-trial`.

To notarize from a Mac, save the key once with `xcrun notarytool store-credentials todo-for-ai`, then add `SIGN_IDENTITY="Developer ID Application: …" NOTARY_PROFILE=todo-for-ai` to the `scripts/release.sh` command above.

## The app icon

The drawings are `icon.svg`, `icon-small.svg` and `icon-16.svg` in `apps/mac/Icon/`. `scripts/make-icon.sh` makes every icon from them, for both apps, the web viewer and the website (all committed). Rerun it after changing a drawing.

## Windows

The same tag also builds the Windows app (the `windows` job, after the Mac job has created the release). It runs `scripts/build-windows-app.ps1` with the tag's version, packs it with Velopack (`vpk pack`, package id `TodoForAI`), and adds these to the release:

- `Fetchup-<version>-windows-setup.exe`: the installer people download. It installs for the current user only, in `%LOCALAPPDATA%\TodoForAI`, with no admin prompt.
- `releases.win.json` and `TodoForAI-<version>-full.nupkg` (plus a `-delta.nupkg` after the first release): what installed apps download to update. They read `releases.win.json` from the latest GitHub release, so there is no feed to publish.

To add the Windows app to a release that already exists (say the Mac app went out first), run **Actions › Release › Run workflow** with `windows_tag` set to that tag. The Mac files and `appcast.xml` are left alone.

Build by hand on Windows (Go, Node, .NET 10 SDK, and `dotnet tool install -g vpk --version 1.2.161`):

```powershell
$env:VERSION = '0.2.1'; pwsh scripts/build-windows-app.ps1
vpk pack --packId TodoForAI --packVersion 0.2.1 --packTitle 'Fetchup' --packDir dist\windows\app --mainExe TodoForAI.exe --icon apps\windows\TodoForAI\AppIcon.ico --shortcuts StartMenuRoot --outputDir dist\windows\releases
```

The Windows app is **unsigned** for now, so SmartScreen shows "Windows protected your PC" on the first run of the installer: **More info › Run anyway**. Signing needs a certificate or a signing service (docs/WINDOWS-APP-PLAN.md W4).
