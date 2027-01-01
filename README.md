# Play Store MCP Server (Go)

A fast, lightweight Model Context Protocol (MCP) server written in Go that enables AI assistants (such as Claude Desktop, Cursor, and Antigravity) to interact with the Google Play Console to deploy and manage Android applications.

Built using the official [`github.com/modelcontextprotocol/go-sdk`](https://github.com/modelcontextprotocol/go-sdk).

## Key Features & Advantages

- **Zero JVM Dependency**: Single standalone binary with no runtime dependencies.
- **Ultra-Fast & Lightweight**: Instant startup (< 10ms vs > 2-5s JVM startup) with a tiny memory footprint (~15MB vs > 100MB).
- **Strict Protocol Conformance**: Standard output is exclusively reserved for MCP JSON-RPC messages; all diagnostic logs are sent to `stderr`.
- **Resilient Uploads**: Extended HTTP timeouts (up to 10 minutes) for uploading large `.aab` (Android App Bundle) and `.apk` files without connection drops.

## Available Tools

### 1. `deploy_app`
Deploys a new version of an application to the Play Store.

**Parameters:**
- `packageName` (string, required): App package name (e.g., `com.example.myapp`)
- `track` (string, optional): Release track (`internal`, `alpha`, `beta`, `production`). Defaults to configured `PLAY_STORE_DEFAULT_TRACK` (or `internal`).
- `apkPath` (string, required): Path to local APK or AAB file.
- `versionCode` (integer, required): Version code (must be higher than current).
- `releaseNotes` (string, optional): Release notes for this version.
- `symbolFiles` (string array, optional): Paths to an R8 `mapping.txt` and/or a native debug symbols `.zip`. Not needed when the AAB already bundles them.
- `validateOnly` (boolean, optional): Upload and let Play check the release, then discard it. Nothing is published.
- `rolloutPercentage` (number): Fraction of users, above `0` and up to `1`: `0.1` is 10%, `1` is everyone. Required for production, otherwise `1`. Anything else is refused.

### 2. `promote_release`
Promotes an existing release from one track to another (e.g. from internal testing to alpha/production).

**Parameters:**
- `packageName` (string, required): App package name.
- `fromTrack` (string, optional): Source track (`internal`, `alpha`, `beta`, default: `internal`).
- `toTrack` (string, optional): Target track (`alpha`, `beta`, `production`, default: `alpha`).
- `versionCode` (integer, required): Version code to promote.
- `validateOnly` (boolean, optional): Let Play check the promotion, then discard it.
- `rolloutPercentage` (number): Same as for `deploy_app`.

### 3. `get_releases`
Lists the releases on the production, beta, alpha and internal tracks, with version codes and review status. It only reads, and Google leaves out rollout percentages there. `list_tracks` has them. Google allows only a few of these requests, and each track takes one.

**Parameters:**
- `packageName` (string, required): App package name (e.g., `com.example.myapp`).

### 4. `get_anrs`
Gets top Application Not Responding (ANR) error issues for a specific package from Android Vitals.

**Parameters:**
- `packageName` (string, required): App package name (e.g., `com.example.myapp`).
- `pageSize` (integer, optional, default: 5): Number of ANRs to return (1-50).
- `userPerceivedOnly` (boolean, optional, default: true): Return only user-perceived ANRs.
- `excludeNonActionable` (boolean, optional, default: false): Exclude non-actionable ANRs such as "Main thread idle" (`nativePollOnce`).
- `orderBy` (string, optional, default: `errorReportCount desc`): Order by `errorReportCount desc` or `distinctUsers desc`.
- `includeSampleReport` (boolean, optional, default: false): Include a sample report / stack trace snippet for each ANR.

### Play Console tools

Tools marked ✏️ commit to Play right away. Store listing changes can go to review.

**Releases & rollout**
- `list_tracks`: every track with version codes, status, rollout fraction, release notes and country targeting.
- ✏️ `update_rollout`: `action` is `set` (needs `userFraction`, e.g. `0.2`), `halt`, `resume` or `complete`. `track` defaults to `production`. `validateOnly` checks the change without publishing it.
- ✏️ `update_release_notes`: replace notes for the languages you pass. Other languages are kept.
- `get_testers` / ✏️ `set_testers`: Google Groups allowed to test a track. `set_testers` replaces the whole list.

**Reviews**
- `list_reviews`: rating, text, device, app version and developer reply. Filters: `minStars`, `maxStars`, `unrepliedOnly`, `translationLanguage`. Play only serves reviews with text from the last 7 days.
- ✏️ `reply_to_review`: post or replace the public reply (max 350 characters).

**Vitals & stats**
- `get_vitals_metrics`: daily `crashRate`, `anrRate`, `slowStartRate`, `slowRenderingRate`, `excessiveWakeupRate`, `stuckBackgroundWakelockRate`, `lmkRate` or `errorCount`, for the last `days` Play has data for. Optional `dimensions` (e.g. `versionCode`, `apiLevel`, `deviceModel`, `countryCode`) and `filter` (e.g. `versionCode = 1234`).
- `search_error_issues`: top `CRASH`, `ANR` or `NON_FATAL` clusters, optionally for one `versionCode`.

**Store listing**
- `get_store_listings`: contact details, default language and localized title and descriptions.
- ✏️ `update_store_listing`: patch title (30), short description (80), full description (4000) or video for one language.
- `list_listing_images` / ✏️ `upload_listing_image`: screenshots, icon, feature graphic and TV banner. `replaceExisting` clears that image type first.

**App setup**
- `list_apps`: every app the service account can access.
- ✏️ `upload_symbol_file`: attach an R8 `mapping.txt` or a native debug symbols `.zip` to a version already on Play.
- ✏️ `update_app_details`: contact email, phone, website and default language. Empty fields are kept.
- ✏️ `update_data_safety`: replace the whole data safety form with a CSV in the format Play Console exports. Review the answers first, they are a public declaration.
- ✏️ `create_track`: create a closed testing track. Use a `wear:` or `automotive:` prefix for those form factors.

Play has no API for creating a public app, content rating, target audience, ads declaration or privacy policy. Those stay in Play Console.

**Monetization (read-only)**
- `list_subscriptions`: subscriptions with base plans, offers and regional prices.
- `list_one_time_products`: in-app products with purchase options and prices.

---

## Command Line

The same program runs single commands, for scripts and for agents without MCP:

```bash
play-store-mcp cli releases --app com.example.myapp
play-store-mcp cli anrs --app com.example.myapp --limit 10 --actionable
play-store-mcp cli promote --app com.example.myapp --from beta --to production --version 42 --rollout 10
play-store-mcp cli help
```

Here `--rollout` is a percentage, so `10` is a tenth of users. Every other tool works too, with dashes instead of underscores:
`play-store-mcp cli list-reviews --app com.example.myapp --max-stars 2`. `cli help` lists them and marks the ones that open
a draft edit: Google then cancels any edit the same account has open, such as an upload in CI.

---

## Setup Guide

### 1. Google Cloud and Play Console Setup

#### Step 1: Enable Google Play APIs
1. Navigate to the [Google Cloud Console](https://console.cloud.google.com/).
2. Select your project.
3. Go to **APIs & Services** → **Library**, search for and enable:
   - **Google Play Android Developer API** (for app deployment & releases)
   - **Google Play Developer Reporting API** (for Android Vitals, ANRs, & crashes)

#### Step 2: Create a Service Account & Download Key
1. In Google Cloud Console, go to **IAM & Admin** → **Service Accounts**.
2. Click **Create Service Account** (e.g., named `play-store-mcp`).
3. After creating the service account, select it and go to the **Keys** tab.
4. Click **Add Key** → **Create new key** → choose **JSON**.
5. Save the downloaded JSON file (e.g., `service-account-key.json`).

#### Step 3: Grant Permissions in Google Play Console
1. Go to the [Google Play Console](https://play.google.com/console).
2. Navigate to **Users & Permissions** → **Invite new users**.
3. Enter the email address of the service account created above.
4. Under **App permissions**, select the apps the service account should manage.
5. Under **Account permissions**, ensure:
   - **Releases**: permissions to create and publish releases.
   - **View app information (read-only)**: enabled to access Android Vitals reports and ANRs.
   - **Reply to reviews**: for `reply_to_review`.
   - **Manage store presence**: for store listing and image updates.
   - **View financial data**: for subscription and one-time product listing.
   - **Manage testing tracks and edit tester lists**: for `set_testers`.

---

## MCP Client Configuration

Add this server to your MCP client configuration (e.g., `claude_desktop_config.json` or your MCP settings):

```json
{
  "mcpServers": {
    "play-store-mcp": {
      "command": "/path/to/play-store-mcp-go/bin/play-store-mcp",
      "env": {
        "PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH": "/path/to/service-account-key.json",
        "PLAY_STORE_DEFAULT_TRACK": "internal"
      }
    }
  }
}
```

### Environment Variables

| Variable | Description | Required | Default |
|---|---|---|---|
| `PLAY_STORE_SERVICE_ACCOUNT_KEY_PATH` | Absolute path to the service account JSON key file | **Yes** | — |
| `PLAY_STORE_DEFAULT_TRACK` | Default release track for deployments | No | `internal` |
| `PLAY_STORE_DEFAULT_PACKAGE` | App for commands that only read when `--app` is left out | No | — |
| `PLAY_STORE_APPLICATION_NAME` | Custom application identifier sent to Google API | No | `Play Store MCP Server` |
| `LOG_LEVEL` | Log verbosity (`info` or `debug`) written to stderr | No | `info` |

---

## Building & Developing

### Requirements
- Go 1.24 or higher

### Build
```bash
make build
# Or directly with Go:
go build -o bin/play-store-mcp ./cmd/play-store-mcp
```

### Test
```bash
make test
# Or with coverage report:
make test-coverage
```

---

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
