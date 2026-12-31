# Windows desktop Office COM conversions. Source files open read-only; Office security remains enabled.
$ErrorActionPreference='Stop'
$src=$env:FW_IN
$out=$env:FW_OUT
$action=$env:FW_ACTION
$files=New-Object 'System.Collections.Generic.List[string]'
$app=$null; $doc=$null; $owned=$false; $oldSec=$null; $oldAlerts=$null; $oldEvents=$null
function Connect-Office([string]$progid) {
    $existing=$null
    try { $existing=[Runtime.InteropServices.Marshal]::GetActiveObject($progid) } catch {}
    $new=New-Object -ComObject $progid
    $isOwned=$true
    if ($null -ne $existing) {
        $a=[Runtime.InteropServices.Marshal]::GetIUnknownForObject($existing)
        $b=[Runtime.InteropServices.Marshal]::GetIUnknownForObject($new)
        try { $isOwned=($a -ne $b) } finally { [void][Runtime.InteropServices.Marshal]::Release($a);[void][Runtime.InteropServices.Marshal]::Release($b) }
    }
    return @($new,$isOwned)
}
function Ensure-NotOpen($coll) {
    foreach ($obj in $coll) {
        try {
            if ([string]::Equals([string]$obj.FullName,$src,[StringComparison]::OrdinalIgnoreCase)) { throw '來源文件已在 Office 開啟；請儲存並關閉它後再轉換。' }
        } catch {
            if ($_.Exception.Message -like '*來源文件已*') { throw }
        }
    }
}
function Save-File([string]$name) { $files.Add($name) }
try {
    if ($action -in @('wordpdf','worddocx','wordrtf','wordtxt','pdfdocx','wordhtml','wordmd','wordodt','worddoc')) {
        $tuple=Connect-Office 'Word.Application';$app=$tuple[0];$owned=$tuple[1]
        Ensure-NotOpen $app.Documents
        $oldSec=$app.AutomationSecurity;$app.AutomationSecurity=3
        if($owned){$app.Visible=$false;$oldAlerts=$app.DisplayAlerts;$app.DisplayAlerts=0}
        $doc=$app.Documents.Open($src,$false,$true,$false)
        $app.AutomationSecurity=$oldSec;$oldSec=$null
        switch($action){
            'wordpdf' {$doc.ExportAsFixedFormat((Join-Path $out 'converted.pdf'),17);Save-File 'converted.pdf'}
            'worddocx' {$doc.SaveAs2((Join-Path $out 'converted.docx'),16);Save-File 'converted.docx'}
            'pdfdocx' {$doc.SaveAs2((Join-Path $out 'converted.docx'),16);Save-File 'converted.docx'}
            'wordrtf' {$doc.SaveAs2((Join-Path $out 'converted.rtf'),6);Save-File 'converted.rtf'}
             'wordhtml' {$body=[System.Net.WebUtility]::HtmlEncode([string]$doc.Content.Text);[IO.File]::WriteAllText((Join-Path $out 'converted.html'),('<!doctype html><meta charset="utf-8"><pre style="white-space:pre-wrap">'+$body+'</pre>'),([Text.UTF8Encoding]::new($true)));Save-File 'converted.html'}
            'wordmd' {[IO.File]::WriteAllText((Join-Path $out 'converted.md'),[string]$doc.Content.Text,([Text.UTF8Encoding]::new($true)));Save-File 'converted.md'}
            'wordodt' {$doc.SaveAs2((Join-Path $out 'converted.odt'),23);Save-File 'converted.odt'}
            'worddoc' {$doc.SaveAs2((Join-Path $out 'converted.doc'),0);Save-File 'converted.doc'}
            'wordtxt' {[IO.File]::WriteAllText((Join-Path $out 'converted.txt'),[string]$doc.Content.Text,([Text.UTF8Encoding]::new($true)));Save-File 'converted.txt'}
        }
    } elseif ($action -in @('excelpdf','excelxlsx','excelcsv','excelods')) {
        $tuple=Connect-Office 'Excel.Application';$app=$tuple[0];$owned=$tuple[1]
        Ensure-NotOpen $app.Workbooks
        $oldSec=$app.AutomationSecurity;$app.AutomationSecurity=3
        $oldEvents=$app.EnableEvents;$app.EnableEvents=$false
        if($owned){$app.Visible=$false;$oldAlerts=$app.DisplayAlerts;$app.DisplayAlerts=$false}
        # UpdateLinks=0 and ReadOnly=True.
        $doc=$app.Workbooks.Open($src,0,$true)
        $app.AutomationSecurity=$oldSec;$oldSec=$null
        if($action -eq 'excelpdf'){$doc.ExportAsFixedFormat(0,(Join-Path $out 'converted.pdf'));Save-File 'converted.pdf'}
        elseif($action -eq 'excelods'){$doc.SaveAs((Join-Path $out 'converted.ods'),60);Save-File 'converted.ods'}
        elseif($action -eq 'excelxlsx'){$doc.SaveAs((Join-Path $out 'converted.xlsx'),51);Save-File 'converted.xlsx'}
        else {
            # Export worksheet values to separate UTF-8 CSV files, without copying or altering workbooks.
            $idx=0
            foreach($sheet in $doc.Worksheets){
                $idx++;$range=$sheet.UsedRange;$rows=[int]$range.Rows.Count;$cols=[int]$range.Columns.Count
                if([int64]$rows*[int64]$cols -gt 2000000){throw '工作表超過 200 萬格，CSV 第一版暫不處理。'}
                $values=$range.Value2; $name=('{0:D2}-' -f $idx)+(([string]$sheet.Name) -replace '[\\/:*?"<>|]','_')+'.csv'
                $writer=[IO.StreamWriter]::new((Join-Path $out $name),$false,[Text.UTF8Encoding]::new($true))
                try {
                    for($r=1;$r -le $rows;$r++){
                        $line=New-Object 'System.Collections.Generic.List[string]'
                        for($c=1;$c -le $cols;$c++){
                            if($rows -eq 1 -and $cols -eq 1){$val=$values}else{$val=$values[$r,$c]}
                            if($null -eq $val){$v=''}elseif($val -is [IFormattable]){$v=$val.ToString($null,[Globalization.CultureInfo]::InvariantCulture)}else{$v=[string]$val}
                            $line.Add('"'+$v.Replace('"','""')+'"')
                        }
                        $writer.WriteLine([string]::Join(',', $line))
                    }
                } finally {$writer.Dispose()}
                Save-File $name
            }
        }
    } elseif ($action -in @('pptpdf','pptxmodern','pptpng','pptjpg')) {
        $tuple=Connect-Office 'PowerPoint.Application';$app=$tuple[0];$owned=$tuple[1]
        Ensure-NotOpen $app.Presentations
        $oldSec=$app.AutomationSecurity;$app.AutomationSecurity=3
        # ReadOnly=True, Untitled=False, WithWindow=False.
        $doc=$app.Presentations.Open($src,-1,0,0)
        $app.AutomationSecurity=$oldSec;$oldSec=$null
        if($action -eq 'pptpdf'){$doc.SaveAs((Join-Path $out 'converted.pdf'),32);Save-File 'converted.pdf'}
        elseif($action -eq 'pptxmodern'){$doc.SaveCopyAs((Join-Path $out 'converted.pptx'),24);Save-File 'converted.pptx'}
        else{
            $w=1600;$h=[int][Math]::Round($w*$doc.PageSetup.SlideHeight/$doc.PageSetup.SlideWidth)
            $fmt=if($action -eq 'pptpng'){'PNG'}else{'JPG'}
            foreach($slide in $doc.Slides){
                $name=('slide-{0:D3}.{1}' -f $slide.SlideIndex,$fmt.ToLower())
                $slide.Export((Join-Path $out $name),$fmt,$w,$h)
                Save-File $name
            }
        }
    } else { throw '不支援此 Office 轉換' }
    if($files.Count -eq 0){throw 'Office 未輸出檔案'}
    $json=@{files=($files.ToArray())}|ConvertTo-Json -Compress
    [Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
    [Console]::WriteLine($json)
} catch {
    [Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
    [Console]::WriteLine((@{error=$_.Exception.Message}|ConvertTo-Json -Compress))
    exit 1
} finally {
    if($null -ne $doc){
        try {
            if($action -like 'ppt*'){$doc.Close()}else{$doc.Close($false)}
        } catch {}
    }
    if($null -ne $app){
        if($null -ne $oldSec){try{$app.AutomationSecurity=$oldSec}catch{}}
        if($null -ne $oldAlerts){try{$app.DisplayAlerts=$oldAlerts}catch{}}
        if($null -ne $oldEvents){try{$app.EnableEvents=$oldEvents}catch{}}
        if($owned){try{$app.Quit()}catch{}}
    }
}
