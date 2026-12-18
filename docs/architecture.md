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

1. `launch.go` resolves a shortcut identifier against saved devices. Command-line arguments cannot provide a password or inject a new endpoint.
2. `windows.go` reserves the normalized host and port. Reopening that endpoint focuses its window. A hostname and its IP can still identify separate entries.
3. `session.go` snapshots connection settings and starts a cancellable worker. The library owns persistence. Each session has its own input, clipboard, display and media state. UI callbacks check the active session or generation before publishing.
4. `rfb/` handles the control connection, Apple authentication, display negotiation and file channels. `rfb/ard/media/` routes UDP packets by local address and exact peer to bounded queues. Each stream authenticates its own packets.
5. `viewer/` schedules decoding and rendering. `internal/mf/` handles Windows Media Foundation and GPU selection. The optional `internal/eldaudio/` decoder validates its DLL before loading it.
6. `remote.go` and `internal/win32/` map the rendered viewport, input and cursor hotspot. Only the focused remote window owns keyboard interception. Losing focus releases held keys.

## Pointer rendering

The cursor travels separately from the video. Convert Mac points to framebuffer pixels, apply viewport scaling and then Windows DPI exactly once. Both the native cursor and software fallback call `RasterCursor` with the same hotspot. The split divider is matched before the native-size shortcut. A thin bar at the hotspot and one or two detached, outward-pointing triangles distinguish it from a connected resize arrow. The bar is aligned to the click position even if it shrinks to a single physical pixel. Other bitmaps pass through unchanged at native size. The cache keys include the rounded device size and hotspot so small changes in viewport scale can reuse the same cursor.

For short frame arrows and column or row dividers, match the dark core including the central bar and spaces between strokes, then align straight edges to physical pixels. For enlarged diagonal arrows with separate heads, match the two silhouettes and retain the intensity of each head so disabled directions stay gray. For other enlarged monochrome double arrows, fit the two outlines in coordinates aligned with its shaft. Check a rendering at source resolution against the received pixels before drawing at device resolution. Unmatched monochrome shapes retain their bitmap with local edge enhancement. Colored cursors use ordinary resampling.

## Boundaries to preserve

- Never read credentials from a worker after a different device is selected. Do not log clipboard payloads, paths, addresses or key material.
- A new clipboard gesture supersedes an older pending reply. Remote file requests require a user gesture. A single receive budget covers all selected roots and their descendants. Only a complete batch reaches Explorer.
- Closing a session cancels its timers and releases handles. Closing the library while sessions remain hides it. A direct shortcut can keep the library hidden for the entire connection.
- `internal/ardtest/` contains loopback-only peers. Use these for tests. Never commit a recording, packet capture or exported user profile.
