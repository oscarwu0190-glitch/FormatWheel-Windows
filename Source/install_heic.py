"""Optional codec setup, only executed when the user explicitly runs Install-HEIC.cmd.
Fetches the original wheel directly from PyPI, checks pinned SHA-256, then installs
into the existing bundled runtime. No file content is uploaded.
"""
from pathlib import Path,PurePosixPath
import hashlib,io,sys,urllib.request,zipfile,tempfile,shutil
URL="https://files.pythonhosted.org/packages/ac/3b/617a2479e8d0b834efebefb63f153b144c9d44424c78e99642522f9ef28f/pillow_heif-1.9.0-cp313-cp313-win_amd64.whl"
SHA256="82ac7e36788841a933b63ce5621d6cb20631b3e6d82df8a7f934f5271f3a1610"
def main():
    runtime=Path(__file__).resolve().parent
    site=runtime/"Lib"/"site-packages"
    if not (site/"PIL"/"__init__.py").is_file():raise RuntimeError("Original Runtime/Pillow not found.")
    if sys.platform!="win32" or sys.version_info[:2]!=(3,13):raise RuntimeError("This package requires the bundled Windows Python 3.13 x64.")
    print("Optional HEIC support. Downloading the original published Pillow-HEIF 1.9.0 wheel (approximately 6.4 MB) from PyPI.")
    print("License: the original binary wheel is GPLv2; libraries and source links are in its included license notices.")
    if input("Type YES to download and install into this Runtime (no admin): ").strip().upper()!="YES":print("Cancelled.");return
    with urllib.request.urlopen(URL,timeout=90) as r:raw=r.read(15_000_000)
    if hashlib.sha256(raw).hexdigest()!=SHA256:raise RuntimeError("SHA-256 verification failed; nothing installed.")
    with tempfile.TemporaryDirectory(prefix="fw-heif-") as d,zipfile.ZipFile(io.BytesIO(raw)) as z:
        tmp=Path(d)
        for entry in z.infolist():
            if entry.is_dir():continue
            parts=PurePosixPath(entry.filename).parts
            if not parts or any(p in ("..","/","") or "\\" in p or ":" in p for p in parts):raise RuntimeError("Unsafe wheel entry")
            if parts[0].endswith(".data"):
                if len(parts)<3 or parts[1] not in ("platlib","purelib"):continue
                parts=parts[2:]
            if not (parts[0].startswith("pillow_heif") or parts[0].startswith("_pillow_heif") or parts[0].lower().endswith(".dll")):
                raise RuntimeError("Unexpected wheel entry: "+entry.filename)
            dest=tmp.joinpath(*parts);dest.parent.mkdir(parents=True,exist_ok=True)
            dest.write_bytes(z.read(entry))
        # Existing unrelated Runtime modules stay in place. No installer or administrator needed.
        for x in tmp.iterdir():
            if x.is_dir():shutil.copytree(x,site/x.name,dirs_exist_ok=True)
            else:shutil.copy2(x,site/x.name)
    from pillow_heif import register_heif_opener
    register_heif_opener()
    print("Installed and import checked. Restart FormatWheel to enable HEIC.")
if __name__=="__main__":
    try:main()
    except Exception as e:
        print("Installation failed:",e)
        sys.exit(1)
