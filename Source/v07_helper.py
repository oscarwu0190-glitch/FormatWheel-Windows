"""Additional local tools for FormatWheel v0.7. No network use."""
from __future__ import annotations
import csv,html,io,json,math,os,re,zipfile
from pathlib import Path
from more_helper import load_picture,white_back

def argument():
    return os.environ.get("FW_ARGUMENT","").strip()

def img_quality(action,source,out):
    from PIL import Image,ImageOps,ImageFilter,ImageDraw,ImageFont
    im=load_picture(source)
    if action=="imgflip":im=ImageOps.mirror(im);name="flip-horizontal.png"
    elif action=="imgflipv":im=ImageOps.flip(im);name="flip-vertical.png"
    elif action=="imgsharpen":
        rgb=im.convert("RGB").filter(ImageFilter.UnsharpMask(radius=1.6,percent=120,threshold=3)).convert("RGBA")
        rgb.putalpha(im.getchannel("A"));im=rgb;name="sharpen.png"
    elif action=="imgup2":
        if im.width*im.height*4>80_000_000:raise ValueError("放大後超過 8,000 萬像素")
        im=im.resize((im.width*2,im.height*2),Image.Resampling.LANCZOS);name="2x.png"
    elif action=="imgresize":
        m=re.fullmatch(r"(\d+)x(\d+)",argument())
        if not m:raise ValueError("請設定尺寸")
        w,h=map(int,m.groups())
        if w<1 or h<1 or w>16000 or h>16000 or w*h>80_000_000:raise ValueError("尺寸超過限制")
        im.thumbnail((w,h),Image.Resampling.LANCZOS);name=f"fit-{im.width}x{im.height}.png"
    elif action=="imgwatermark":
        text=argument()
        if not text or len(text)>80 or "\n" in text:raise ValueError("浮水印文字須為 1–80 字元")
        size=max(12,min(72,im.width//22))
        paths=[Path(os.environ.get("WINDIR","C:/Windows"))/"Fonts"/"msjh.ttc",Path(os.environ.get("WINDIR","C:/Windows"))/"Fonts"/"segoeui.ttf",Path("/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf")]
        font=None
        for p in paths:
            try: font=ImageFont.truetype(str(p),size=size);break
            except OSError:pass
        if font is None:font=ImageFont.load_default()
        d=ImageDraw.Draw(im);bbox=d.textbbox((0,0),text,font=font,stroke_width=1)
        tw,th=bbox[2]-bbox[0],bbox[3]-bbox[1]
        if tw>im.width-20:
            size=max(10,int(size*(im.width-20)/max(tw,1)))
            try:font=ImageFont.truetype(str(p),size=size)
            except:font=ImageFont.load_default()
            bbox=d.textbbox((0,0),text,font=font,stroke_width=1);tw,th=bbox[2]-bbox[0],bbox[3]-bbox[1]
        if tw>im.width-8 or th>im.height-8:raise ValueError("文字太長或圖片太小")
        x=max(4,im.width-tw-12);y=max(4,im.height-th-12)
        d.text((x-bbox[0],y-bbox[1]),text,font=font,fill=(255,255,255,230),stroke_width=2,stroke_fill=(20,20,20,240))
        name="watermark.png"
    elif action=="imgico":
        im.thumbnail((256,256),Image.Resampling.LANCZOS);canvas=Image.new("RGBA",(256,256));canvas.alpha_composite(im,((256-im.width)//2,(256-im.height)//2));p=out/"converted.ico";canvas.save(p,format="ICO",sizes=[(16,16),(24,24),(32,32),(48,48),(64,64),(128,128),(256,256)]);return [p]
    elif action=="imgtga":
        p=out/"converted.tga";im.save(p,format="TGA");return [p]
    elif action in ("imgtarget500","imgtarget200","imgtarget1000"):
        kb=int(action.removeprefix("imgtarget"));limit=kb*1024
        alpha=im.getchannel("A").getextrema()[0]<255
        fmt="WEBP" if alpha else "JPEG";ext=".webp" if alpha else ".jpg"
        if not alpha:im=white_back(im)
        best=None
        for attempts in range(10):
            lo,hi=30,95
            while lo<=hi:
                q=(lo+hi)//2;b=io.BytesIO();im.save(b,format=fmt,quality=q)
                raw=b.getvalue()
                if len(raw)<=limit:best=raw;lo=q+1
                else:hi=q-1
            if best is not None:break
            if min(im.width,im.height)<32:break
            im=im.resize((max(1,int(im.width*.80)),max(1,int(im.height*.80))),Image.Resampling.LANCZOS)
        if best is None:raise ValueError("無法在合理畫質與尺寸下達成目標大小")
        p=out/(f"under-{kb}KB"+ext);p.write_bytes(best);return [p]
    else:raise ValueError("unknown image tool")
    p=out/name;im.save(p,optimize=True);return [p]

def img_group(action,inputs,out):
    from PIL import Image
    if not 1<=len(inputs)<=50:raise ValueError("每組最多 50 張圖片")
    ims=[];total=0
    for path in inputs:
        im=load_picture(path);total+=im.width*im.height
        if total>45_000_000:raise ValueError("圖片組總像素超過 4,500 萬，請分批處理")
        ims.append(im)
    if action=="imgpptx":
        from pptx import Presentation
        from pptx.util import Inches
        prs=Presentation();prs.slide_width=Inches(13.333);prs.slide_height=Inches(7.5)
        sw,sh=prs.slide_width,prs.slide_height
        for im in ims:
            b=io.BytesIO();white_back(im).save(b,format="PNG");b.seek(0)
            scale=min(sw/im.width,sh/im.height);w,h=int(im.width*scale),int(im.height*scale)
            slide=prs.slides.add_slide(prs.slide_layouts[6]);slide.shapes.add_picture(b,(sw-w)//2,(sh-h)//2,width=w,height=h)
        p=out/"slides.pptx";prs.save(p);return [p]
    if action=="imggif":
        width=min(1000,max(i.width for i in ims));height=min(1000,max(i.height for i in ims));frames=[]
        for im in ims:
            im.thumbnail((width,height),Image.Resampling.LANCZOS)
            canvas=Image.new("RGBA",(width,height),"white");canvas.alpha_composite(im,((width-im.width)//2,(height-im.height)//2));frames.append(canvas.convert("RGB"))
        p=out/"animation.gif";frames[0].save(p,save_all=True,append_images=frames[1:],loop=0,duration=500,optimize=True);return [p]
    horizontal=action=="imgstitchh"
    w=sum(x.width for x in ims) if horizontal else max(x.width for x in ims)
    h=max(x.height for x in ims) if horizontal else sum(x.height for x in ims)
    if w*h>50_000_000 or max(w,h)>40_000:raise ValueError("合併圖片過大，請先縮放")
    c=Image.new("RGBA",(w,h),(0,0,0,0));x=y=0
    for im in ims:
        c.alpha_composite(im,(x if horizontal else (w-im.width)//2,y if not horizontal else (h-im.height)//2))
        if horizontal:x+=im.width
        else:y+=im.height
    p=out/"stitched.png";c.save(p,optimize=True);return [p]

def pdf_pages(source,out):
    from pypdf import PdfReader,PdfWriter
    r=PdfReader(str(source))
    if r.is_encrypted:raise ValueError("目前不支援加密 PDF")
    indexes=[]
    for group in argument().split(","):
        values=[int(s.strip()) for s in group.split("-")]
        first,last=values[0],values[-1]
        if first<1 or last<first or last>len(r.pages):raise ValueError(f"頁碼超出範圍，PDF 共 {len(r.pages)} 頁")
        indexes.extend(range(first-1,last))
        if len(indexes)>250:raise ValueError("一次最多輸出 250 頁")
    w=PdfWriter()
    for i in indexes:w.add_page(r.pages[i])
    p=out/"selected-pages.pdf";w.write(str(p));w.close();return [p]

def pdf_embedded_images(source,out):
    from pypdf import PdfReader
    from PIL import Image
    r=PdfReader(str(source))
    if r.is_encrypted or len(r.pages)>200:raise ValueError("PDF 加密或頁數超過 200 頁")
    result=[];total=0
    for i,page in enumerate(r.pages):
        for j,pic in enumerate(page.images):
            data=pic.data;total+=len(data)
            if total>100_000_000 or len(result)>=300:raise ValueError("擷取圖片超過 300 張或 100 MB")
            suffix=Path(pic.name).suffix.lower()
            if suffix not in (".jpg",".jpeg",".png",".tif",".tiff",".jp2",".bmp",".webp"):
                with Image.open(io.BytesIO(data)) as im:
                    p=out/f"page-{i+1:03d}-image-{j+1:03d}.png";im.save(p)
            else:
                p=out/f"page-{i+1:03d}-image-{j+1:03d}{suffix}";p.write_bytes(data)
            result.append(p)
    if not result:raise ValueError("找不到內嵌圖片")
    return result

def tidy_cell(x):return "" if x is None else x
def spreadsheet_rows(source):
    import datetime
    suffix=source.suffix.lower()
    if suffix in (".xlsx",".xlsm"):
        from openpyxl import load_workbook
        wb=load_workbook(source,read_only=True,data_only=True)
        try:
            for ws in wb:
                rows=[];count=0
                for row in ws.iter_rows(values_only=True):
                    count+=len(row)
                    if count>500000:raise ValueError("每張工作表最多 50 萬格")
                    rows.append([x.isoformat() if isinstance(x,(datetime.date,datetime.datetime,datetime.time)) else tidy_cell(x) for x in row])
                yield ws.title,rows
        finally:wb.close()
    elif suffix in (".csv",".tsv"):
        with source.open("r",encoding="utf-8-sig",newline="") as f:
            reader=csv.reader(f,delimiter="\t" if suffix==".tsv" else ",")
            rows=[];count=0
            for row in reader:
                count+=len(row)
                if count>500000:raise ValueError("資料超過 50 萬格")
                rows.append(row)
        yield "table",rows
    elif suffix==".json":
        if source.stat().st_size>30_000_000:raise ValueError("JSON 超過 30 MB")
        val=json.loads(source.read_text(encoding="utf-8-sig"))
        if not isinstance(val,list):raise ValueError("JSON 必須是陣列（物件列或資料列）")
        if not val:raise ValueError("JSON 沒有資料")
        if all(isinstance(v,dict) for v in val):
            keys=list(dict.fromkeys(k for v in val for k in v))
            rows=[keys]+[[v.get(k,"") for k in keys] for v in val]
        elif all(isinstance(v,list) for v in val):rows=val
        else:rows=[[v] for v in val]
        if sum(map(len,rows))>500000:raise ValueError("JSON 超過 50 萬格")
        yield "table",[[json.dumps(x,ensure_ascii=False) if isinstance(x,(list,dict)) else tidy_cell(x) for x in row] for row in rows]
    else:raise ValueError("支援 XLSX/XLSM/CSV/TSV/JSON；舊版 XLS 或 ODS 請先轉 XLSX")
def csv_value(x):
    # Prevent spreadsheet formula injection for imported strings; raw JSON keeps real values.
    if isinstance(x,str) and x.lstrip().startswith(("=","+","-","@")) and not re.fullmatch(r"[+-]?\d+(?:\.\d+)?",x.strip()):
        return "'"+x
    return x
def data_convert(action,source,out):
    result=[]
    for index,(name,rows) in enumerate(spreadsheet_rows(source),1):
        if not rows:continue
        suffix=action.removeprefix("data")
        if suffix not in ("json","csv","tsv","html","md"):raise ValueError("未知表格格式")
        # output filenames never use untrusted worksheet names.
        p=out/f"sheet-{index:02d}.{suffix}"
        if suffix=="json":p.write_text(json.dumps(rows,ensure_ascii=False,indent=2,default=str),encoding="utf-8")
        elif suffix in ("csv","tsv"):
            with p.open("w",newline="",encoding="utf-8-sig") as f:
                w=csv.writer(f,delimiter="\t" if suffix=="tsv" else ",")
                for row in rows:w.writerow([csv_value(x) for x in row])
        elif suffix=="html":
            with p.open("w",encoding="utf-8") as f:
                f.write('<!doctype html><meta charset="utf-8"><title>'+html.escape(name)+'</title><table border="1">')
                for row in rows:f.write("<tr>"+"".join("<td>"+html.escape(str(x))+"</td>" for x in row)+"</tr>\n")
                f.write("</table>")
        else:
            width=max(map(len,rows))
            if width>3000:raise ValueError("Markdown 表格欄位太多")
            def line(row):return "| "+" | ".join(str(x).replace("|",r"\|").replace("\n","<br>") for x in list(row)+[""]*(width-len(row)))+" |"
            with p.open("w",encoding="utf-8") as f:
                f.write(line(rows[0])+"\n"+line(["---"]*width)+"\n")
                for row in rows[1:]:f.write(line(row)+"\n")
        result.append(p)
    if not result:raise ValueError("沒有資料可轉換")
    return result

def barcode_action(action,source,out):
    import zxingcpp,numpy as np
    from PIL import Image
    if action=="imgbarcode":
        im=white_back(load_picture(source))
        # Bounded image dimensions for CPU use; no URL is opened.
        im.thumbnail((3200,3200),Image.Resampling.LANCZOS)
        codes=zxingcpp.read_barcodes(im)
        if not codes:raise ValueError("找不到可辨識的 QR Code 或條碼")
        content="\n\n".join(f"{b.format}:\n{b.text}" for b in codes)
        p=out/"barcodes.txt";p.write_text(content,encoding="utf-8-sig");return [p]
    if source.stat().st_size>1500:raise ValueError("QR Code 文字最多 1500 UTF-8 bytes")
    text=source.read_text(encoding="utf-8-sig")
    if not text.strip():raise ValueError("文字檔沒有內容")
    barcode=zxingcpp.create_barcode(text,zxingcpp.BarcodeFormat.QRCode)
    im=Image.fromarray(np.asarray(zxingcpp.write_barcode_to_image(barcode,scale=6)))
    p=out/"qr-code.png";im.save(p);return [p]

def metadata_report(action,source,out):
    lines=[f"檔案: {source.name}",f"大小: {source.stat().st_size} bytes", "此報告只列出指定格式可讀到的常見資訊，並非完整鑑識。"]
    if action=="imgmeta":
        from PIL import Image,ExifTags
        if source.suffix.lower() in (".heic",".heif"):
            from pillow_heif import register_heif_opener
            register_heif_opener()
        with Image.open(source) as im:
            lines += [f"尺寸: {im.width} x {im.height}",f"格式: {im.format}"]
            ex=im.getexif()
            for k,v in ex.items():
                if k in (271,272,274,306,315,33432,36867,36868,42033):
                    lines.append(f"{ExifTags.TAGS.get(k,k)}: {str(v)[:500]}")
            if 34853 in ex:
                try: lines.append("GPS: "+str(ex.get_ifd(34853))[:2000])
                except: lines.append("GPS: 存在 GPS 標記")
            if any(x in im.info for x in ("xmp","XML:com.adobe.xmp")):lines.append("XMP: 存在")
    elif action=="pdfmeta":
        from pypdf import PdfReader
        r=PdfReader(str(source))
        if r.is_encrypted:raise ValueError("無法讀取加密 PDF")
        lines.append(f"頁數: {len(r.pages)}")
        for k,v in (r.metadata or {}).items():lines.append(f"{k}: {str(v)[:500]}")
        if r.xmp_metadata:lines.append("XMP: 存在")
    elif action=="wordmeta":
        with zipfile.ZipFile(source) as z:
            for name in ("docProps/core.xml","docProps/app.xml","docProps/custom.xml"):
                if name in z.namelist():
                    if z.getinfo(name).file_size>1_000_000:continue
                    import xml.etree.ElementTree as ET
                    root=ET.fromstring(z.read(name));lines.append(name)
                    for child in root:
                        text=" ".join(child.itertext()).strip()
                        if text:lines.append(f"{child.tag.split('}')[-1]}: {text[:500]}")
    p=out/"metadata-report.txt";p.write_text("\n".join(lines),encoding="utf-8-sig");return [p]

def run_v07(action,out,inputs):
    p=inputs[0]
    if action in ("imgresize","imgwatermark","imgflip","imgflipv","imgsharpen","imgup2","imgico","imgtga","imgtarget500","imgtarget200","imgtarget1000"):return img_quality(action,p,out)
    if action in ("imgpptx","imggif","imgstitchh","imgstitchv"):return img_group(action,inputs,out)
    if action=="pdfpages":return pdf_pages(p,out)
    if action=="pdfextractimages":return pdf_embedded_images(p,out)
    if action in ("dataxlsx","recordjson","structcsv","structtsv","structjson","structmin","structyaml","structtoml","structxml","imgbgcolor","imgpalette"):
        from v09_helper import run_v09
        return run_v09(action,out,inputs)
    if action.startswith("data"):return data_convert(action,p,out)
    if action in ("imgbarcode","qrmake"):return barcode_action(action,p,out)
    if action in ("imgmeta","pdfmeta","wordmeta"):return metadata_report(action,p,out)
    raise ValueError("unknown action")
