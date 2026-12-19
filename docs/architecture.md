# Architecture

Tesser is a single Windows process with one library and an independent top-level window per endpoint.

```mermaid
flowchart LR
    Library["Device library"] --> Session["Session window"]
    Session --> Viewer["viewer"]
    Viewer --> RFB["rfb · control"]
    Viewer --> Media["rfb/ard/media · audio and video"]
    Media --> MF["Media Foundation"]
    Media --> AAC["Optional AAC decoder"]
    RFB --> Mac["Mac"]
    Media <--> Mac
```

## A connection

1. `launch.go` resolves a persistent device ID against saved devices. New entries use random IDs. Existing entries retain the ID used by their original shortcut. Changing the endpoint clears credentials while preserving the ID and display overrides. Command-line arguments cannot provide a password or inject a new endpoint.
2. `windows.go` reserves the normalized host and port. Reopening that endpoint focuses its window. A hostname and its IP can still identify separate entries.
3. `session.go` snapshots connection settings and starts a cancellable worker. The library owns persistence. Per-device resolution and full screen inherit independently from global defaults. A rejected display request releases the duplicate filter and restores the last visible frame mode. Each session has its own input, clipboard, display and media state. UI callbacks check the active session or generation before publishing.
4. `rfb/` handles the control connection, Apple authentication, display negotiation and file channels. `rfb/ard/media/` routes UDP packets by local address and exact peer to bounded queues. Each stream authenticates its own packets.
5. `viewer/` schedules decoding and rendering. `internal/mf/` handles Windows Media Foundation and GPU selection. The optional `internal/eldaudio/` decoder validates its DLL before loading it.
6. `remote.go` and `internal/win32/` map the rendered viewport, input and cursor hotspot. Only the focused remote window owns keyboard interception. Losing focus releases held keys.

## Pointer rendering

The cursor travels separately from the video. Convert Mac points to framebuffer pixels, apply viewport scaling and then Windows DPI exactly once. Both the native cursor and software fallback call `RasterCursor` with the same hotspot. The split divider is matched before the native-size shortcut. A thin bar at the hotspot and one or two detached, outward-pointing triangles distinguish it from a connected resize arrow. The bar is aligned to the click position even if it shrinks to a single physical pixel. Other bitmaps pass through unchanged at native size. The cache keys include the rounded device size and hotspot so small changes in viewport scale can reuse the same cursor.

For short frame arrows and column or row dividers, match the dark core including the central bar and spaces between strokes, then align straight edges to physical pixels. For enlarged diagonal arrows with separate heads, match the two silhouettes and retain the intensity of each head so disabled directions stay gray. For other enlarged monochrome double arrows, fit the two outlines in coordinates aligned with its shaft. Check a rendering at source resolution against the received pixels before drawing at device resolution. Unmatched monochrome shapes retain their bitmap with local edge enhancement. Colored cursors use ordinary resampling.

## Boundaries to preserve

- Never read credentials from a worker after a different device is selected. Do not log clipboard payloads, paths, addresses or key material.
- Map physical modifiers to Mac roles for native input. Use the configured pair of physical shortcuts for cross-device copy and paste in the focused session. Menu-only mode reserves neither key. Consume key repeats and release the complete chord before sending a synthetic Command gesture. Menu actions use the same handlers.
- Automatic sync defaults to on for text, HTML and PNG. Record the Windows clipboard sequence at connection and on re-enable so old entries require explicit paste. An explicit copy can request Finder paths after a fresh announcement and file metadata. Only issue Finder keys while focused. An outstanding request can finish in Explorer with the same session, tagged request, clipboard generation and exact normalized names. Switching to a different remote invalidates pending requests. Unsolicited announcements in the focused session update paste precedence without importing data. A failed import consumes the entire paste key press. Ignore stale replies and never infer file access from ordinary text.
- A confirmed Finder file list publishes a delayed OLE `IDataObject` on a separate STA. Format queries and drop-effect requests do not fetch files. The first `CF_HDROP` data request starts one shared transfer. Clipboard readers can request this format without a paste gesture, so the offer opts out of history and cloud sync. Never flush it on shutdown.
- ARD delivers directory entries together with content. Stage the entire selection under one receive budget before returning local paths. Pastes in the source Mac stay native. Other sessions request the same staged batch asynchronously, keeping MyGo's event loop free. Replacing the selection or disconnecting cancels pending reads. The text and image preference is independent of file transfer.
- Closing a session cancels its timers and releases handles. Closing the library while sessions remain hides it. A direct shortcut can keep the library hidden for the entire connection.
- `internal/ardtest/` contains loopback-only peers. Use these for tests. Never commit a recording, packet capture or exported user profile.
