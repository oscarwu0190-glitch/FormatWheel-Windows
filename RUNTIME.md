# Optional local runtime

The source tree does not vendor Windows system binaries, Python wheels, model weights, Office, FFmpeg or Tesseract. Full portable releases include the Windows x64 embedded Python runtime and the permitted bundled wheels/model, with their original notices. The checked-in Python and PowerShell files are source code.

For a development build, use the official Windows x64 Python 3.13 embedded distribution from [python.org](https://www.python.org/downloads/windows/) (the tested package used 3.13.17). Extract into `Runtime/` next to the built EXE. Configure `python313._pth` to include `python313.zip`, `.`, `Lib/site-packages` and `import site`. Using a separate trusted regular Python 3.13 x64 installation, install the pinned Python packages into that directory:

```powershell
py -3.13 -m pip install --only-binary=:all: --target .\Runtime\Lib\site-packages -r .\requirements-runtime.txt
Copy-Item Source\helper.py,Source\more_helper.py,Source\v07_helper.py,Source\v09_helper.py,Source\install_heic.py -Destination Runtime
Copy-Item Source\office.ps1 -Destination Runtime
```

The AI model is the U²-Net lightweight ONNX conversion distributed by rembg. Follow the upstream licensing and verify the SHA-256 of the exact model before adding it as `Runtime/u2netp.onnx`.

- [Upstream U-2-Net](https://github.com/xuebinqin/U-2-Net)
- [Model: u2netp.onnx](https://github.com/danielgatis/rembg/releases/download/v0.0.0/u2netp.onnx)
- SHA-256: `309c8469258dda742793dce0ebea8e6dd393174f89934733ecc8b14c76f4ddd8`

Keep all license files from Python, wheels, and the model. The package versions describe the existing full portable build; this development setup has not been separately tested on Windows. Runtime integration tests can run when the corresponding helper/model/runtime is beside the test executable. No FFmpeg, Microsoft Office, OCR engine, or HEIC decoder is installed automatically.
