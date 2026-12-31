# FormatWheel Windows

**A free, open-source, local-first file conversion wheel for Windows.**

[繁體中文](README.zh-TW.md) · MIT License · Windows 10/11 x64

FormatWheel Windows is an independent Windows implementation inspired by [Elise616/FormatWheel](https://github.com/Elise616/FormatWheel). Drag a file, hold Shift to reveal a circular drop target, drop it, and pick a conversion. You can also open the desktop app and choose files directly.

## Features

- Convert images, remove image backgrounds locally with AI, create PDFs, resize, rotate, and compress.
- Convert Word, Excel, PowerPoint, PDF, and structured data; installed Microsoft Office is required for native Office-based layout conversion.
- Search for tools in Chinese or English, star your favorites, and save 2–8-step workflows that publish only their final outputs.
- Work with archives, text, QR/barcodes, subtitles, and optional local FFmpeg/Tesseract tools.
- Choose independent light/dark themes, eight preset accents or a custom color, wheel size, placement, and appearance.
- Customize ordinary lossy media conversions with quality, maximum frame size and frame rate presets; name outputs using standard, prefix, suffix or date rules. Dedicated compression, lossless, GIF, stream-copy and explicit 720p actions retain their specialized settings.
- No account, cloud upload, or subscription required. Originals are not overwritten. Optional startup registration is user-controlled.

## Getting started

Use a **full portable release** if available from this project's Releases page. Extract the entire ZIP into one folder; keep `FormatWheel-Windows.exe` next to `Runtime/`. Run the EXE. The current build is unsigned; follow your Windows and workplace security policies.

1. Drag one or more files and press Shift.
2. Drop them on the circle, release, and click a conversion.
3. Use **Search** to find tools and **Workflow** to chain operations.
4. In Settings > Output, choose destination, JPEG quality, or filename rule; in Media, choose video/audio quality, maximum dimensions, and frame rate. Existing defaults are unchanged. The resolution limit fits within the selected dimensions without upscaling; fixed frame rates may duplicate or drop frames.
5. Close the window to hide it in the tray. Right-click the tray icon and select Exit to quit.

A cumulative update archive is not a standalone installation. Preserve the complete Runtime when updating.

## Build from source

The original app code, scripts, and test suite live in `Source/`. On a machine with the Go SDK version specified in `Source/go.mod`:

```powershell
cd Source
go test ./...
.\build.ps1
```

The Windows x64 executable is created at the repository root. The Go-only functions work without the optional Python runtime; AI and advanced conversions require the separately distributed runtime. See [runtime setup](RUNTIME.md) for the layout and dependency list.

A Linux Go test run checks the platform-independent engine; the Windows GUI and Office automation also need real Windows tests. The project remains an early development release. Do not treat its file signature check as malware scanning.

## Optional software

- FFmpeg: optional audio/video conversions. Obtain it through [ffmpeg.org](https://ffmpeg.org/download.html); it is not included. Encoding is CPU-based; supported encoders depend on your FFmpeg build. Quality presets are not a guaranteed output size.
- Tesseract: optional OCR, with the language data you need.
- Microsoft Office: separately licensed, optional for native Office conversions.
- HEIC: optional Pillow-HEIF support.

## License

The project source is available under [MIT](LICENSE). Third-party code, models and distributed runtimes retain their own licenses and notices. See [Licenses/NOTICE.txt](Licenses/NOTICE.txt). The original FormatWheel project is credited separately; this is not an official upstream Windows release. Contributions and issues are welcome.
