# Hướng dẫn Build MyDouyin (Phiên bản Tiếng Việt) trên Windows 11 x64

Tài liệu này hướng dẫn chi tiết cách thiết lập môi trường, chạy kiểm thử, biên dịch và đóng gói `MyDouyin-VI.exe` trên Windows 10/11 x64.

---

## 1. Yêu cầu môi trường

- **Hệ điều hành**: Windows 10 (1903+) hoặc Windows 11 x64.
- **Go**: Phiên bản **1.27.3 trở lên** (theo khai báo `go 1.27.3` trong `go.mod`).
  - Tải từ https://go.dev/dl/ hoặc cài qua winget:
    ```powershell
    winget install GoLang.Go
    ```
- **Git**: Để quản lý mã nguồn và đồng bộ upstream.
- **Runtime hệ thống khi chạy**:
  - **Direct3D 11 & Media Foundation**: có sẵn trên Windows 10/11 (không cần cài FFmpeg).
  - **Microsoft Edge WebView2 Runtime**: thường đã tích hợp sẵn trên Windows 11 (dùng cho trang đăng nhập/ký chữ ký khi cần).
  - **HEVC Video Extensions** (tùy chọn): chỉ cần nếu phát video HEVC 10-bit trên Hongguo; có thể cài trực tiếp qua nút trong ứng dụng.

---

## 2. Kiểm tra mã nguồn & Đa ngôn ngữ trước khi build

```powershell
# 1. Kiểm tra tính đồng bộ và toàn vẹn của 3 tệp ngôn ngữ (vi-VN, en-US, zh-CN)
go run ./scripts/check-i18n.go

# 2. Kiểm tra tĩnh với go vet cho Windows x64
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go vet . ./internal/...

# 3. Chạy kiểm thử đơn vị (i18n, translate và toàn bộ repo)
go test -short ./internal/i18n ./internal/translate
go test -short . ./internal/...
```

---

## 3. Build tệp thực thi độc lập (`dist/MyDouyin-VI.exe`)

MyDouyin nhúng toàn bộ tài nguyên đa ngôn ngữ (`internal/i18n/locales/*.json`), biểu tượng và cấu hình trực tiếp vào tệp thực thi thông qua `go:embed`. Không cần kèm theo tệp DLL ngoài hay thư mục `locales/` rời.

### Cách A: Build nhanh trực tiếp ra `dist/MyDouyin-VI.exe` (Windows GUI, không hiện cửa sổ console)

```powershell
New-Item -ItemType Directory -Force -Path dist | Out-Null
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/MyDouyin-VI.exe .
```

> **Lưu ý**:
> - Cờ `-H=windowsgui` ẩn cửa sổ dòng lệnh (console) khi mở ứng dụng bằng cách nhấp đúp.
> - Cờ `-s -w` giảm kích thước tệp thực thi bằng cách lược bỏ bảng ký hiệu debug.
> - Tệp nhị phân đã bao gồm toàn bộ 3 bộ ngôn ngữ (`vi-VN`, `en-US`, `zh-CN`) và bảng chuyển phồn thể (`zh-Hant`).

### Cách B: Build theo quy trình phát hành chính thức của MyGo (kèm metadata icon/manifest & trình cài đặt)

Quy trình chính thức của repository sử dụng công cụ tích hợp `go tool mygo build` (cấu hình trong `mygo.json`):

```powershell
# Build bản giải nén (không tạo bộ cài NSIS)
go tool mygo build -platform windows/amd64 -skip-installer -o build.noindex/windows-vi

# Sao chép bản chính thức sang dist/MyDouyin-VI.exe
Copy-Item build.noindex/windows-vi/windows-amd64/MyDouyin.exe dist/MyDouyin-VI.exe -Force
```

Hoặc sử dụng script PowerShell 7 chính thức của repository (yêu cầu working tree sạch và đã commit):

```powershell
pwsh ./scripts/build-windows.ps1 -Arch amd64 -SkipInstaller
```

### Quy trình build trên macOS (tham khảo)

Trên macOS 13+ (Apple Silicon / Intel) với Go 1.27.3+:

```sh
# Chạy phát triển
go run .

# Đóng gói bản phát hành đa nền tảng (darwin/arm64, darwin/amd64, windows/amd64, ...)
./scripts/build-release.sh --platform darwin/arm64
```

---

## 4. Chạy ứng dụng

```powershell
.\dist\MyDouyin-VI.exe
```

- **Đường dẫn lưu cấu hình & dữ liệu người dùng**: `%APPDATA%\Douyin\` (bao gồm `settings.json`, cookie đăng nhập được mã hóa DPAPI, lịch sử xem và tệp nhật ký `logs\app.log`).
- **Chế độ tương thích phần mềm (nếu GPU gặp lỗi trình điều khiển)**:
  ```powershell
  $env:MYGO_GPU = "0"
  .\dist\MyDouyin-VI.exe
  ```
- **Chế độ di động (Portable)**: đặt tệp rỗng `portable.txt` cạnh `MyDouyin-VI.exe` để lưu toàn bộ cấu hình ngay trong thư mục ứng dụng.

---

## 5. Xử lý sự cố thường gặp

| Triệu chứng | Nguyên nhân & Cách khắc phục |
| --- | --- |
| `go: command not found` | Cài Go 1.27.3+ và thêm thư mục `go\bin` vào biến môi trường `PATH`. |
| Windows SmartScreen cảnh báo khi mở tệp build cục bộ | Tệp biên dịch cục bộ chưa được ký số; nhấn **More info → Run anyway**. |
| Lỗi tải module Go do mạng chậm | Thiết lập `GOPROXY=https://proxy.golang.org,direct`. |
| Không hiển thị trang đăng nhập QR WebView | Kiểm tra đã cài đặt Microsoft Edge WebView2 Runtime trên Windows. |
