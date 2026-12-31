"""Bounded, local structured-data conversions and spreadsheet value export."""
from __future__ import annotations
import datetime, json, math, re, csv, xml.etree.ElementTree as ET
from pathlib import Path

MAX_INPUT=16*1024*1024
MAX_NODES=250_000
MAX_DEPTH=64
NS="urn:formatwheel:structured-json:1"
ET.register_namespace("fw",NS)
def read_text(source):
    if source.stat().st_size>MAX_INPUT:raise ValueError("結構化資料檔案最多 16 MB")
    raw=source.read_bytes()
    if raw.startswith((b"\xff\xfe",b"\xfe\xff")):return raw.decode("utf-16")
    return raw.decode("utf-8-sig")
def pairs_unique(items):
    d={}
    for k,v in items:
        if k in d:raise ValueError("重複的欄位名稱或鍵："+str(k)[:100])
        d[k]=v
    return d
def reject_constant(s):raise ValueError("不支援非有限數值："+s)
def normalize(value,depth=0,counter=None):
    if counter is None:counter=[0]
    counter[0]+=1
    if counter[0]>MAX_NODES or depth>MAX_DEPTH:raise ValueError("資料巢狀深度或項目數超過上限")
    if value is None or isinstance(value,(str,bool,int)):return value
    if isinstance(value,float):
        if not math.isfinite(value):raise ValueError("不支援 NaN / Infinity")
        return value
    if isinstance(value,(datetime.date,datetime.time,datetime.datetime)):return value.isoformat()
    if isinstance(value,list):return [normalize(x,depth+1,counter) for x in value]
    if isinstance(value,dict):
        if any(not isinstance(k,str) for k in value):raise ValueError("物件的欄位名稱必須為文字")
        return {k:normalize(v,depth+1,counter) for k,v in value.items()}
    raise ValueError("此格式含無法安全互轉的資料類型："+type(value).__name__)

def yaml_read(text):
    import yaml
    from yaml.tokens import AliasToken,AnchorToken
    for i,tok in enumerate(yaml.scan(text)):
        if i>MAX_NODES*4:raise ValueError("YAML token 過多")
        if isinstance(tok,(AliasToken,AnchorToken)):raise ValueError("為避免膨脹與循環，暫不支援 YAML anchor / alias")
    class StrictLoader(yaml.SafeLoader):pass
    # Avoid surprising YAML 1.1 yes/no/on/off coercion.
    StrictLoader.yaml_implicit_resolvers={k:[(tag,rg) for tag,rg in v if tag!="tag:yaml.org,2002:bool"] for k,v in yaml.SafeLoader.yaml_implicit_resolvers.items()}
    StrictLoader.add_implicit_resolver("tag:yaml.org,2002:bool",re.compile(r"^(?:true|false|True|False|TRUE|FALSE)$"),list("tTfF"))
    def mapping(loader,node):
        values=[]
        for k,v in node.value:
            key=loader.construct_object(k,deep=True)
            if not isinstance(key,str):raise ValueError("YAML mapping 的鍵必須為文字")
            values.append((key,loader.construct_object(v,deep=True)))
        return pairs_unique(values)
    StrictLoader.add_constructor("tag:yaml.org,2002:map",mapping)
    return yaml.load(text,Loader=StrictLoader)

def xml_to_tree(node,depth=0,counter=None):
    if counter is None:counter=[0]
    counter[0]+=1
    if depth>MAX_DEPTH or counter[0]>MAX_NODES:raise ValueError("XML 資料過深或項目過多")
    return {"tag":node.tag,"attributes":dict(node.attrib),"text":node.text,"tail":node.tail,
            "children":[xml_to_tree(child,depth+1,counter) for child in node]}
def xml_read(text):
    if re.search(r"<!\s*(DOCTYPE|ENTITY)\b",text,re.I):raise ValueError("為安全起見，不解析含 DTD / ENTITY 的 XML")
    root=ET.fromstring(text)
    # A FormatWheel typed XML document can round-trip ordinary JSON objects.
    if root.tag=="{"+NS+"}data" and root.get("version")=="1" and len(root)==1:
        counter=[0]
        def decode(node,depth=0):
            counter[0]+=1
            if counter[0]>MAX_NODES or depth>MAX_DEPTH:raise ValueError("XML 資料過深或項目過多")
            typ=node.attrib.get("type")
            if typ=="object":
                vals=[]
                for c in node:
                    if c.tag!="{"+NS+"}field" or "name" not in c.attrib:raise ValueError("FormatWheel XML 結構不正確")
                    vals.append((c.attrib["name"],decode(c,depth+1)))
                return pairs_unique(vals)
            if typ=="array":
                if any(c.tag!="{"+NS+"}item" for c in node):raise ValueError("FormatWheel XML 陣列結構不正確")
                return [decode(c,depth+1) for c in node]
            if len(node):raise ValueError("FormatWheel XML 純值不得含子元素")
            if typ=="string":return node.text or ""
            if typ in ("null","boolean","number"):
                v=json.loads(node.text or "",parse_constant=reject_constant)
                if typ=="null" and v is not None or typ=="boolean" and not isinstance(v,bool) or typ=="number" and (isinstance(v,bool) or not isinstance(v,(int,float))):raise ValueError("XML 純值型態錯誤")
                return v
            raise ValueError("未知的 FormatWheel XML 純值類型")
        return decode(root[0])
    return {"$format":"formatwheel.xml-tree.v1","root":xml_to_tree(root)}

def load_structured(source):
    text=read_text(source);suffix=source.suffix.lower()
    if suffix==".json":value=json.loads(text,object_pairs_hook=pairs_unique,parse_constant=reject_constant)
    elif suffix in (".yaml",".yml"):value=yaml_read(text)
    elif suffix==".toml":
        import tomllib
        value=tomllib.loads(text)
    elif suffix==".xml":value=xml_read(text)
    else:raise ValueError("支援 JSON / YAML / TOML / XML")
    return normalize(value)

def tree_xml(tree,depth=0):
    if depth>MAX_DEPTH or not isinstance(tree,dict):raise ValueError("XML 樹狀資料無效")
    if set(tree)!={"tag","attributes","text","tail","children"}:raise ValueError("XML 節點欄位不完整")
    name=tree["tag"];attrs=tree["attributes"]
    if not isinstance(name,str) or not name or not isinstance(attrs,dict) or any(not isinstance(v,str) for v in attrs.values()):raise ValueError("XML 元素或屬性無效")
    if not isinstance(tree["children"],list):raise ValueError("XML children 必須是陣列")
    for v in (tree["text"],tree["tail"]):
        if v is not None and not isinstance(v,str):raise ValueError("XML text/tail 必須是文字或 null")
    b=ET.Element(name,attrs);b.text=tree["text"];b.tail=tree["tail"]
    for child in tree["children"]:b.append(tree_xml(child,depth+1))
    return b
def to_xml(value):
    if isinstance(value,dict) and set(value)=={"$format","root"} and value["$format"]=="formatwheel.xml-tree.v1":
        root=tree_xml(value["root"])
    else:
        def encode(node,val):
            if isinstance(val,dict):
                node.set("type","object")
                for k,v in val.items():encode(ET.SubElement(node,"{"+NS+"}field",{"name":k}),v)
            elif isinstance(val,list):
                node.set("type","array")
                for v in val:encode(ET.SubElement(node,"{"+NS+"}item"),v)
            elif isinstance(val,str):node.set("type","string");node.text=val
            else:
                node.set("type","null" if val is None else "boolean" if isinstance(val,bool) else "number")
                node.text=json.dumps(val,allow_nan=False)
        root=ET.Element("{"+NS+"}data",{"version":"1"})
        encode(ET.SubElement(root,"{"+NS+"}value"),value)
    # No indent for lossless XML tree reconstruction: indentation would alter
    # meaningful whitespace/mixed content. Typed data may use readable indent.
    if root.tag=="{"+NS+"}data":
        # Do not indent strings; ET.indent won't modify a nonempty string, but
        # empty string semantics remain explicit through the type marker.
        ET.indent(root,space="  ")
    raw=ET.tostring(root,encoding="utf-8",xml_declaration=True)
    # Validate serialization before publishing; user-supplied tree tags or control
    # characters cannot create malformed XML.
    ET.fromstring(raw)
    return raw

def contains_null(value):
    if value is None:return True
    if isinstance(value,dict):return any(contains_null(v) for v in value.values())
    if isinstance(value,list):return any(contains_null(v) for v in value)
    return False
def convert_structured(action,source,out):
    val=load_structured(source)
    if action in ("structjson","structmin"):
        p=out/"converted.json";p.write_text(json.dumps(val,ensure_ascii=False,allow_nan=False,indent=2 if action=="structjson" else None,separators=(",",":") if action=="structmin" else None),encoding="utf-8")
    elif action=="structyaml":
        import yaml
        p=out/"converted.yaml";p.write_text(yaml.safe_dump(val,allow_unicode=True,sort_keys=False,default_flow_style=False),encoding="utf-8")
    elif action=="structtoml":
        import tomli_w
        if not isinstance(val,dict) or contains_null(val):raise ValueError("TOML 要求根節點為物件且不含 null")
        p=out/"converted.toml";raw=tomli_w.dumps(val)
        import tomllib
        tomllib.loads(raw);p.write_text(raw,encoding="utf-8")
    elif action=="structxml":
        p=out/"converted.xml";p.write_bytes(to_xml(val))
    else:raise ValueError("未知結構資料格式")
    return [p]

def scalar_cell(x):
    if x is None or isinstance(x,(str,int,bool,float)):return x
    raise ValueError("表格欄位不可為巢狀物件或陣列，請先展平")
def table_rows(source):
    if source.suffix.lower() in (".json",".yaml",".yml",".toml",".xml"):
        val=load_structured(source)
        if isinstance(val,dict) and set(val)=={"rows"}:val=val["rows"]
        if not isinstance(val,list) or not val:raise ValueError("資料必須為列陣列（或單一 rows 欄位）")
        if all(isinstance(x,dict) for x in val):
            keys=list(dict.fromkeys(k for row in val for k in row))
            if not keys:raise ValueError("資料缺少欄位")
            if len(keys)*(len(val)+1)>500_000:raise ValueError("資料超過 50 萬格")
            rows=[keys]+[[scalar_cell(row.get(k)) for k in keys] for row in val]
        elif all(isinstance(x,list) for x in val):
            if sum(map(len,val))>500_000:raise ValueError("資料超過 50 萬格")
            rows=[[scalar_cell(x) for x in row] for row in val]
        else:raise ValueError("不支援混合列型態")
        yield "Data",rows;return
    from v07_helper import spreadsheet_rows
    yield from spreadsheet_rows(source)

def table_export(action,source,out):
    from v07_helper import csv_value
    if action=="dataxlsx":
        from openpyxl import Workbook
        wb=Workbook(write_only=True);count=0
        for title,rows in table_rows(source):
            if not rows:continue
            count+=1;ws=wb.create_sheet(f"Sheet{count}")
            from openpyxl.cell import WriteOnlyCell
            for row in rows:
                if len(row)>16384:raise ValueError("Excel 欄位上限 16384")
                cells=[]
                for x in row:
                    cell=WriteOnlyCell(ws,value=x)
                    if isinstance(x,str):cell.data_type="s"  # preserve formula-looking data as literal text
                    cells.append(cell)
                ws.append(cells)
        if count==0:raise ValueError("沒有可輸出資料")
        p=out/"converted.xlsx";wb.save(p);return [p]
    results=[]
    for index,(title,rows) in enumerate(table_rows(source),1):
        if not rows:continue
        if action=="recordjson":
            keys=[str(x).strip() if x is not None else "" for x in rows[0]]
            if any(not k for k in keys) or len(set(keys))!=len(keys):raise ValueError("首列必須為唯一且非空白的欄位名稱")
            if any(len(r)!=len(keys) for r in rows[1:]):raise ValueError("資料列欄位數不一致")
            p=out/f"sheet-{index:02d}-records.json"
            p.write_text(json.dumps([dict(zip(keys,r)) for r in rows[1:]],ensure_ascii=False,indent=2,allow_nan=False,default=str),encoding="utf-8")
        else:
            extn="csv" if action=="structcsv" else "tsv"
            p=out/f"sheet-{index:02d}.{extn}"
            with p.open("w",encoding="utf-8-sig",newline="") as f:
                w=csv.writer(f,delimiter="," if extn=="csv" else "\t")
                for row in rows:w.writerow([csv_value(x) for x in row])
        results.append(p)
    if not results:raise ValueError("沒有可輸出資料")
    return results

def image_tools(action,source,out):
    from PIL import Image,ImageColor
    import os
    from more_helper import load_picture
    im=load_picture(source)
    if action=="imgbgcolor":
        raw=os.environ.get("FW_ARGUMENT","")
        if not re.fullmatch(r"#[0-9A-Fa-f]{6}",raw):raise ValueError("色碼格式不正確")
        color=ImageColor.getrgb(raw)
        base=Image.new("RGBA",im.size,color+(255,));base.alpha_composite(im)
        p=out/"background.png";base.convert("RGB").save(p,optimize=True);return [p]
    im.thumbnail((200,200),Image.Resampling.LANCZOS)
    pixels=[(r,g,b) for r,g,b,a in im.getdata() if a>=128]
    if not pixels:raise ValueError("圖片沒有可見的不透明像素")
    sample=Image.new("RGB",(len(pixels),1));sample.putdata(pixels)
    q=sample.quantize(colors=min(8,len(pixels)),method=Image.Quantize.MEDIANCUT)
    palette=q.getpalette();counts=sorted(q.getcolors() or [],reverse=True)
    lines=["主要色票（縮圖量化估計，忽略透明像素）："]
    for count,index in counts:
        r,g,b=palette[index*3:index*3+3]
        lines.append(f"#{r:02X}{g:02X}{b:02X}    RGB({r}, {g}, {b})    約 {count/len(pixels)*100:.1f}%")
    p=out/"palette.txt";p.write_text("\n".join(lines),encoding="utf-8-sig");return [p]

def run_v09(action,out,inputs):
    source=inputs[0]
    if action in ("imgbgcolor","imgpalette"):return image_tools(action,source,out)
    if action in ("structjson","structmin","structyaml","structtoml","structxml"):return convert_structured(action,source,out)
    if action in ("dataxlsx","recordjson","structcsv","structtsv"):return table_export(action,source,out)
    raise ValueError("未知新增功能")
