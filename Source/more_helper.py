"""Additional offline conversion helpers. All outputs are new files, never originals."""
from __future__ import annotations
import html, io, os, pathlib, re, subprocess, tempfile, zipfile
from xml.etree import ElementTree as ET

def load_picture(source):
    from PIL import Image,ImageOps
    Image.MAX_IMAGE_PIXELS=80_000_000
    if source.suffix.lower() in ('.heic','.heif'):
        try:
            from pillow_heif import register_heif_opener
            register_heif_opener()
        except ImportError as e: raise ValueError("HEIC 需 Pillow-HEIF 擴充元件") from e
    with Image.open(source) as im:
        if getattr(im,"n_frames",1)>1: raise ValueError("此工具僅處理單張靜態圖片，不會丟棄動畫影格")
        if im.width*im.height>80_000_000: raise ValueError("圖片超過 8,000 萬像素")
        im=ImageOps.exif_transpose(im).convert("RGBA")
        # Explicit pixel-only copy: no EXIF/XMP/text comments from the original.
        out=Image.new("RGBA",im.size);out.paste(im)
    return out

def white_back(im):
    from PIL import Image
    b=Image.new("RGBA",im.size,"white");b.alpha_composite(im);return b.convert("RGB")

def image_action(action,source,out):
    from PIL import Image,ImageOps
    im=load_picture(source)
    base="converted"
    if action=="imgavif":
        p=out/"converted.avif";im.save(p,format="AVIF",quality=85)
    elif action=="imgheic":
        try:
            from pillow_heif import register_heif_opener
            register_heif_opener()
        except ImportError as e: raise ValueError("HEIC 需 Pillow-HEIF 擴充元件") from e
        p=out/"converted.heic";im.save(p,format="HEIF",quality=85)
    elif action=="imgstrip":
        # Pixel-only PNG avoids an additional lossy JPEG encode. No claim that visible text is removed.
        p=out/"metadata-removed.png";im.save(p,optimize=True)
    elif action=="imgbg":
        p=out/"white-background.png";white_back(im).save(p,optimize=True)
    elif action.startswith("imgbasic-"):
        k=action.removeprefix("imgbasic-")
        if k=="half":im=im.resize((max(1,im.width//2),max(1,im.height//2)),Image.Resampling.LANCZOS);base="half";k="png"
        elif k=="gray":im=ImageOps.grayscale(im).convert("RGBA");base="gray";k="png"
        elif k=="rotate":im=im.transpose(Image.Transpose.ROTATE_270);base="rotated";k="png"
        elif k=="compress":base="compressed";k="jpg"
        if k not in {"png","jpg","bmp","tiff","gif","webp"}:raise ValueError("不支援此格式")
        p=out/(base+"."+k)
        if k=="jpg":white_back(im).save(p,quality=70 if base=="compressed" else 92)
        elif k=="bmp":white_back(im).save(p)
        else:im.save(p)
    else:raise ValueError("不支援的圖片動作")
    return [p]

def image_pdf(sources,out):
    if len(sources)>100:raise ValueError("圖片 PDF 合併最多 100 張")
    images=[];total=0
    for p in sources:
        im=white_back(load_picture(p));total+=im.width*im.height
        if total>45_000_000:raise ValueError("圖片總像素過多，請分批合併")
        images.append(im)
    p=out/"converted.pdf";images[0].save(p,save_all=True,append_images=images[1:],resolution=144,quality=92)
    return [p]

def pdf_long(source,out):
    from PIL import Image
    from helper import open_pdf,render_page
    pdf=open_pdf(source)
    try:
        if len(pdf)>75:raise ValueError("長圖最多 75 頁，請先拆頁")
        sizes=[]
        for page in pdf:
            try:sizes.append(page.get_size())
            finally:page.close()
        # Limit actual allocation to 28 million pixels and 40,000 vertical pixels.
        ratios=[h/w for w,h in sizes]
        width=max(180,min(1400,int(40_000/max(0.1,sum(ratios))),int((28_000_000/max(.1,sum(ratios)))**.5)))
        heights=[max(1,round(width*h/w)) for w,h in sizes];total=sum(heights)+8*(len(heights)-1)
        if total>42_000 or width*total>30_000_000:raise ValueError("頁面過長，請分批合併")
        canvas=Image.new("RGB",(width,total),"white");y=0
        for i,h in enumerate(heights):
            page=pdf[i]
            try:im=render_page(page,max_px=max(width,h)).resize((width,h),Image.Resampling.LANCZOS)
            finally:page.close()
            canvas.paste(im,(0,y));y+=h+8
        p=out/"long.png";canvas.save(p,optimize=True);return [p]
    finally:pdf.close()

def pdf_edit(action,source,out):
    from pypdf import PdfReader,PdfWriter
    reader=PdfReader(str(source))
    if reader.is_encrypted:raise ValueError("目前不支援加密 PDF")
    if len(reader.pages)>250:raise ValueError("PDF 最多 250 頁")
    writer=PdfWriter(clone_from=reader)
    if action=="pdfrotate":
        for page in writer.pages:page.rotate(90)
        name="rotated.pdf"
    elif action=="pdfcompress":
        for page in writer.pages:page.compress_content_streams()
        writer.compress_identical_objects(remove_identicals=True,remove_orphans=True)
        name="compressed.pdf"
    elif action=="pdfstrip":
        # Remove document information + XMP only; not visible page text, annotations, attachments, etc.
        writer.metadata=None
        writer.xmp_metadata=None
        name="metadata-removed.pdf"
    else:raise ValueError("未知 PDF 編輯動作")
    p=out/name;writer.write(str(p));writer.close();return [p]

def pdf_gray(source,out):
    from PIL import Image
    from helper import open_pdf,render_page
    pdf=open_pdf(source);ims=[];total=0
    try:
        if len(pdf)>80:raise ValueError("黑白 PDF 最多 80 頁")
        for page in pdf:
            try:im=render_page(page,1600).convert("L")
            finally:page.close()
            total+=im.width*im.height
            if total>45_000_000:raise ValueError("頁面總像素過多，請先拆頁")
            ims.append(im.convert("RGB"))
        p=out/"grayscale.pdf";ims[0].save(p,save_all=True,append_images=ims[1:],resolution=144,quality=90);return [p]
    finally:pdf.close()

def pdf_text_formats(action,source,out):
    from helper import open_pdf
    pdf=open_pdf(source);texts=[]
    try:
        for page in pdf:
            try:
                tp=page.get_textpage()
                try:texts.append(tp.get_text_range())
                finally:tp.close()
            finally:page.close()
    finally:pdf.close()
    if not any(t.strip() for t in texts):raise ValueError("掃描版或無文字層 PDF 請使用 OCR")
    text="\n\n".join(texts)
    if action=="pdfmd":name="converted.md";result=text
    elif action=="pdfhtml":
        name="converted.html";result='<!doctype html><meta charset="utf-8"><title>PDF text</title><pre style="white-space:pre-wrap">'+html.escape(text)+"</pre>"
    else:
        name="converted.rtf"
        # Produce standards-compatible Unicode escapes, preserving plain text only.
        units=text.encode("utf-16-le","surrogatepass")
        parts=[]
        for i in range(0,len(units),2):
            x=int.from_bytes(units[i:i+2],"little")
            if x==10:parts.append(r"\par ")
            elif x==13:continue
            elif x in (92,123,125):parts.append("\\"+chr(x))
            elif 32<=x<127:parts.append(chr(x))
            else:parts.append(r"\u"+str(x if x<32768 else x-65536)+"?")
        result=r"{\rtf1\ansi\uc1 "+"".join(parts)+"}"
    p=out/name;p.write_text(result,encoding="utf-8" if action!="pdfrtf" else "ascii");return [p]

def ocr(action,source,out):
    exe=os.environ.get("FW_TESSERACT","")
    if not exe:raise ValueError("需要本機 Tesseract OCR 和語言包")
    langs=subprocess.run([exe,"--list-langs"],capture_output=True,text=True,encoding="utf-8",errors="replace",timeout=15,check=True).stdout.splitlines()
    wanted=[x for x in ("chi_tra","eng","chi_sim") if x in langs]
    if not wanted:raise ValueError("Tesseract 尚未安裝英文或中文語言包")
    lang="+".join(wanted)
    texts=[]
    def read(im):
        p=out/"ocr-input.png";im.save(p)
        try:
            result=subprocess.run([exe,str(p),"stdout","-l",lang,"--psm","3"],capture_output=True,encoding="utf-8",errors="replace",timeout=120,check=True)
            return result.stdout
        finally:p.unlink(missing_ok=True)
    if action=="imgocr":texts.append(read(white_back(load_picture(source))))
    else:
        from helper import open_pdf,render_page
        pdf=open_pdf(source)
        try:
            if len(pdf)>50:raise ValueError("OCR 最多 50 頁")
            for page in pdf:
                try:texts.append(read(render_page(page,2500)))
                finally:page.close()
        finally:pdf.close()
    if not any(x.strip() for x in texts):raise ValueError("未辨識到文字")
    p=out/"ocr.txt";p.write_text("\n\n".join(texts),encoding="utf-8-sig");return [p]

def word_strip(source,out):
    if source.suffix.lower()!=".docx":raise ValueError("文件屬性清除目前只支援 DOCX")
    # Update known properties only, keep the rest of the package byte-identical at entry level.
    p=out/"metadata-removed.docx"
    with zipfile.ZipFile(source) as z,zipfile.ZipFile(p,"w",compression=zipfile.ZIP_DEFLATED) as new:
        entries=z.infolist()
        if len(entries)>10000 or sum(i.file_size for i in entries)>350_000_000:raise ValueError("DOCX 檔案超過安全處理上限")
        for entry in entries:
            data=z.read(entry)
            if entry.filename in ("docProps/core.xml","docProps/app.xml","docProps/custom.xml"):
                root=ET.fromstring(data)
                if entry.filename.endswith("core.xml"):
                    for child in list(root):root.remove(child)
                elif entry.filename.endswith("custom.xml"):
                    for child in list(root):root.remove(child)
                else:
                    for child in list(root):
                        if child.tag.split("}")[-1] in ("Company","Manager","Template","HyperlinkBase"):
                            child.text=""
                data=ET.tostring(root,encoding="utf-8",xml_declaration=True)
            new.writestr(entry,data)
    return [p]

def run_extra(action,out,inputs):
    source=inputs[0]
    if action=="imgpdf":return image_pdf(inputs,out)
    if action.startswith("imgbasic-") or action in ("imgavif","imgheic","imgstrip","imgbg"):return image_action(action,source,out)
    if action=="pdflong":return pdf_long(source,out)
    if action in ("pdfrotate","pdfcompress","pdfstrip"):return pdf_edit(action,source,out)
    if action=="pdfgray":return pdf_gray(source,out)
    if action in ("pdfmd","pdfrtf","pdfhtml"):return pdf_text_formats(action,source,out)
    if action in ("imgocr","pdfocr"):return ocr(action,source,out)
    if action=="wordstrip":return word_strip(source,out)
    from v07_helper import run_v07
    return run_v07(action,out,inputs)
