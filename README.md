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
- `rolloutPercentage` (number, optional): Rollout percentage (`0.0` to `1.0`, default: `1.0` for 100% full rollout).

### 2. `promote_release`
Promotes an existing release from one track to another (e.g. from internal testing to alpha/production).

**Parameters:**
- `packageName` (string, required): App package name.
- `fromTrack` (string, optional): Source track (`internal`, `alpha`, `beta`, default: `internal`).
- `toTrack` (string, optional): Target track (`alpha`, `beta`, `production`, default: `alpha`).
- `versionCode` (integer, required): Version code to promote.

### 3. `get_releases`
Gets the current status and deployment summary of app releases for a specific package.

**Parameters:**
- `packageName` (string, required): App package name (e.g., `com.example.myapp`).

---

## Setup Guide

### 1. Google Cloud and Play Console Setup

#### Step 1: Enable Google Play Android Developer API
1. Navigate to the [Google Cloud Console](https://console.cloud.google.com/).
2. Select your project.
3. Go to **APIs & Services** → **Library**, search for **Google Play Android Developer API**, and enable it.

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
5. Under **Account permissions**, ensure permissions under **Releases** are enabled (e.g., create and publish releases).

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
