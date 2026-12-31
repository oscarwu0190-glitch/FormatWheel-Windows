# Changelog

## 0.11
- New Media settings: balanced, high quality, or smaller lossy output; optional 1080p/720p/480p fit without upscaling and fixed 30/60 FPS. Existing lossless, dedicated compression, copy and explicit-format tools retain their behavior.
- Output filename rules: action suffix, FW_ prefix, _converted suffix, or local date; collision numbering and original protection remain unchanged. Multi-step workflows apply the filename rule only to final results.
- Verify the FFmpeg executable on the conversion worker once per job; keep media encoding on CPU. Five responsive settings tabs fit the existing minimum window width.
- New tests exercise actual FFmpeg resolution, frame rate, audio bitrate, preferences, workflow naming and no-overwrite.

## 0.10
- Independent light/dark wheel themes, customizable accent color, multiple wheel sizes, placement, and soft or minimal styling.
- Format hints, icon visibility and recent-output visibility controls; appearance-only reset.
- Real file/step progress and cached wheel availability checks.

## 0.9
- Tool search, favorites, JSON/YAML/TOML/XML and table conversions; custom image background and palette extraction.

## 0.8
- Multi-step workflows, saved recipes, atomic final publication, no intermediate outputs left behind.

## Earlier
- Standard Windows drag-and-drop target, local AI background removal, Office/PDF conversions, archive tools, tray controls, optional startup, output settings, OCR/QR and optional multimedia tools.
