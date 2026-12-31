"""Offline FormatWheel helper. Input is local files; never sends network requests."""
from __future__ import annotations
import sys, pathlib, json, re, math, io, os

def safe_name(name):
    return re.sub(r'[^\w\-.]+', '_', name, flags=re.UNICODE).strip("._")[:72] or "output"

def open_pdf(source):
    import pypdfium2 as pdfium
    pdf=pdfium.PdfDocument(str(source))
    if len(pdf)<1 or len(pdf)>250: 
        pdf.close()
        raise ValueError("PDF頁數需介於1至250頁")
    return pdf

def render_page(page,max_px=2400):
    from PIL import Image
    w,h=page.get_size()
    if w<=0 or h<=0: raise ValueError("invalid page size")
    scale=min(2.0,max_px/max(w,h))
    b=page.render(scale=scale)
    try: return b.to_pil().convert("RGB").copy()
    finally: b.close()

def remove_bg(source,out):
    from PIL import Image,ImageOps
    import numpy as np
    import onnxruntime as ort
    Image.MAX_IMAGE_PIXELS=80_000_000
    if source.suffix.lower() in (".heic",".heif"):
        try:
            from pillow_heif import register_heif_opener
            register_heif_opener()
        except ImportError as e: raise ValueError("HEIC 需 Pillow-HEIF 擴充元件") from e
    with Image.open(source) as original:
        im=ImageOps.exif_transpose(original).convert("RGBA")
    rgb=im.convert("RGB").resize((320,320),Image.Resampling.LANCZOS)
    ar=np.asarray(rgb,dtype=np.float32)/255.0
    ar=(ar-np.array([.485,.456,.406],dtype=np.float32))/np.array([.229,.224,.225],dtype=np.float32)
    ar=np.transpose(ar,(2,0,1))[None,:,:,:]
    ort.disable_telemetry_events()
    so=ort.SessionOptions()
    so.log_severity_level=3
    so.intra_op_num_threads=min(4,max(1,os.cpu_count() or 1))
    so.inter_op_num_threads=1
    model=pathlib.Path(__file__).with_name("u2netp.onnx")
    session=ort.InferenceSession(str(model),sess_options=so,providers=["CPUExecutionProvider"])
    prediction=np.asarray(session.run(None,{session.get_inputs()[0].name:ar})[0]).squeeze()
    if prediction.ndim!=2 or not np.isfinite(prediction).all(): raise ValueError("invalid background mask")
    lo,hi=float(prediction.min()),float(prediction.max())
    if hi-lo<1e-6: raise ValueError("AI無法辨識此圖像的主體，請換一張照片")
    prediction=np.clip((prediction-lo)/(hi-lo),0,1)
    mask=Image.fromarray((prediction*255).astype("uint8"),"L").resize(im.size,Image.Resampling.LANCZOS)
    # Respect existing transparency, rather than restoring removed pixels.
    from PIL import ImageChops
    im.putalpha(ImageChops.multiply(im.getchannel("A"),mask))
    path=out/"no-bg.png";im.save(path,optimize=True)
    return [path]

def pdf_images(source,out,extension):
    pdf=open_pdf(source);files=[]
    try:
        for i in range(len(pdf)):
            page=pdf[i]
            try: im=render_page(page); p=out/f"page-{i+1:03d}.{extension}"
            finally: page.close()
            if extension=="jpg": im.save(p,quality=92,optimize=True)
            else: im.save(p,optimize=True)
            files.append(p)
    finally: pdf.close()
    return files

def pdf_text(source,out):
    pdf=open_pdf(source);text=[]
    try:
        for page in pdf:
            try:
                tp=page.get_textpage()
                try: text.append(tp.get_text_range())
                finally: tp.close()
            finally: page.close()
    finally: pdf.close()
    if not any(x.strip() for x in text): raise ValueError("此PDF沒有可讀取的文字（掃描圖片需要OCR，目前未包含）")
    p=out/"text.txt";p.write_text("\n\n".join(text),encoding="utf-8-sig");return [p]

def pdf_pptx(source,out):
    from pptx import Presentation
    from pptx.util import Inches
    pdf=open_pdf(source);prs=Presentation()
    try:
        first=pdf[0]
        try: w,h=first.get_size()
        finally: first.close()
        ratio=w/h;prs.slide_width=Inches(10 if ratio>=1 else 10*ratio);prs.slide_height=Inches(10/ratio if ratio>=1 else 10)
        for i in range(len(pdf)):
            page=pdf[i]
            try: im=render_page(page,2200)
            finally: page.close()
            b=io.BytesIO();im.save(b,format="JPEG",quality=94);b.seek(0)
            slide=prs.slides.add_slide(prs.slide_layouts[6]);sw,sh=prs.slide_width,prs.slide_height
            scale=min(sw/im.width,sh/im.height);iw,ih=int(im.width*scale),int(im.height*scale)
            slide.shapes.add_picture(b,(sw-iw)//2,(sh-ih)//2,width=iw,height=ih)
    finally: pdf.close()
    p=out/"slides.pptx";prs.save(p);return [p]

def pdf_xlsx(source,out):
    import pdfplumber
    from openpyxl import Workbook
    wb=Workbook();wb.remove(wb.active); count=0
    with pdfplumber.open(source) as pdf:
        if len(pdf.pages)>150: raise ValueError("PDF 表格轉 Excel 第一版最多150頁")
        for i,page in enumerate(pdf.pages):
            for j,table in enumerate(page.extract_tables()):
                if not table or not any(any(cell is not None and str(cell).strip() for cell in row) for row in table): continue
                ws=wb.create_sheet(f"Page{i+1}_Table{j+1}")
                for row in table:
                    vals=[str(x) if x is not None else "" for x in row]
                    ws.append(vals)
                    # Preserve literal strings rather than creating formulas from imported PDF text.
                    for c in ws[ws.max_row]:
                        if c.value is not None: c.data_type="s"
                count+=1
    if count==0: raise ValueError("沒有偵測到可抽取的 PDF 表格；掃描檔或無框線表格可能需要人工或 OCR")
    p=out/"tables.xlsx";wb.save(p);return [p]

def pdf_split(source,out):
    import pypdfium2 as pdfium
    pdf=open_pdf(source);files=[]
    try:
        for i in range(len(pdf)):
            doc=pdfium.PdfDocument.new()
            try:
                doc.import_pages(pdf,[i]);p=out/f"page-{i+1:03d}.pdf";doc.save(str(p));files.append(p)
            finally: doc.close()
    finally: pdf.close()
    return files

def pdf_merge(sources,out):
    import pypdfium2 as pdfium
    merged=pdfium.PdfDocument.new()
    try:
        total=0
        for source in sources:
            pdf=open_pdf(source)
            try:
                total+=len(pdf)
                if total>500: raise ValueError("合併PDF第一版最多500頁")
                merged.import_pages(pdf)
            finally: pdf.close()
        p=out/"merged.pdf";merged.save(str(p));return [p]
    finally: merged.close()

def run(action,out,inputs):
    if action=="pdfmerge": return pdf_merge(inputs,out)
    source=inputs[0]
    if action=="removebg":return remove_bg(source,out)
    if action=="pdfpng":return pdf_images(source,out,"png")
    if action=="pdfjpg":return pdf_images(source,out,"jpg")
    if action=="pdftxt":return pdf_text(source,out)
    if action=="pdfpptx":return pdf_pptx(source,out)
    if action=="pdfxlsx":return pdf_xlsx(source,out)
    if action=="pdfsplit":return pdf_split(source,out)
    from more_helper import run_extra
    return run_extra(action,out,inputs)

def main():
    try:
        if len(sys.argv)<4:raise ValueError("argument error")
        action=sys.argv[1];out=pathlib.Path(sys.argv[2]).resolve();inputs=[pathlib.Path(p).resolve() for p in sys.argv[3:]]
        paths=run(action,out,inputs)
        print(json.dumps({"files":[p.name for p in paths]},ensure_ascii=True))
    except Exception as e:
        print(json.dumps({"error":str(e)},ensure_ascii=True))
        sys.exit(1)
if __name__=="__main__":main()
