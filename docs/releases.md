# Releases and updates

GitHub Actions (`.github/workflows/build.yml`) does the work:

| When | What happens |
|---|---|
| Push to `main`, pull request | Privacy check, all tests, build. `PicMend-windows-amd64.exe` is attached to the run |
| Tag such as `v1.2.3` | The same. Then the program is signed and published as a GitHub release |

Installed versions find the newest release and offer it. They only install a file that was signed with your private key, so nobody else can send an update to them, not even with access to the release page.

## Set up once

Do this before the first release. The repository must be **public**, otherwise installed versions cannot see the releases. You need the [GitHub command line](https://cli.github.com) and the Wails command line (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`).

1. Make the pair of keys in a folder **outside** of this one:

   ```powershell
   wails3 updater genkey -out picmend.key
   ```

2. Save the private key as a secret and the public key as a variable. Replace `OWNER/REPO`:

   ```powershell
   Get-Content -Raw picmend.key | gh secret set UPDATE_PRIVATE_KEY --repo OWNER/REPO
   ```

   ```powershell
   gh variable set UPDATE_PUBLIC_KEY --repo OWNER/REPO --body (Get-Content -Raw picmend.key.pub)
   ```

3. Keep `picmend.key` in a safe place, for example a password manager. If you lose it, installed versions refuse every later update and must be replaced by hand. If somebody else gets it, make a new pair and tell your users.

## Publish a version

The text of the tag appears on the release page and in the app:

```powershell
git tag -a v1.2.3 -m "What is new"
```

```powershell
git push origin v1.2.3
```

Only numbers such as `v1.2.3` are accepted, and each must be higher than the last. A few minutes later the release is there. If a step fails, nothing is published.

## Good to know

- The first version must be downloaded by hand from the release page.
- Windows shows a SmartScreen warning for that download, because the program has no certificate from Microsoft's list. Such a certificate costs money. The signature for updates is something else and does not remove the warning.
- PicMend replaces its own file, so its folder must be writable. `C:\Program Files` is not.
- `build.ps1` on your computer makes version `0.0.0-dev`. It shows its commit and date, but does not look for updates.
