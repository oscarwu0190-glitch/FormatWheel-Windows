# FormatWheel Windows

免費、MIT 開源、以本機處理為主的 Windows 圓形轉檔工具。靈感來自 [Elise616/FormatWheel](https://github.com/Elise616/FormatWheel)，為獨立的 Windows 實作，並非原作者官方移植版。

## 怎麼用

1. 下載 Releases 裡的完整可攜版本（發布後），將 ZIP 全部解壓縮。
2. 保持 EXE 和 Runtime 資料夾在一起，雙擊 EXE。
3. 拖曳檔案時按 Shift，放進圓形介面，再點選要轉換的格式；也可從主視窗選檔。
4. 輪盤中心「搜尋」找工具，搜尋結果點星號收藏。「串接」可加入連續動作，只保留最後輸出。
5. 預設轉換結果會放在原檔旁，不覆蓋原檔；可在設定更改位置。
6. 按 X 預設隱藏至右下角系統匣；右鍵選「結束」才會退出。

支援圖片轉檔及 AI 本機去背、Office / PDF / 結構資料、壓縮檔、字幕、QR/條碼、文字工具、搜尋與常用、連續工作流程、深淺色與自訂配色。

影音處理需要另行安裝 FFmpeg；OCR 需 Tesseract；Office 原生版面轉換需要已安裝的 Office；HEIC 需選用元件。第一次安裝不要只下載增量更新包。

本版本仍在開發中，已通過核心及部分本機 Runtime 測試；Windows 介面與 Office 轉換仍需實機驗證。未經程式碼簽章，請遵守 Windows 和公司安全政策。

原始碼位於 Source。編譯方式看 [英文說明](README.md)，Runtime 結構看 [RUNTIME.md](RUNTIME.md)。MIT 授權允許免費使用、分享與修改；第三方元件仍遵循各自授權。
