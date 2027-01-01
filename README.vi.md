<div align="center">

<p>
  <img src="docs/douyin-icon.png" width="56" height="56" alt="Biểu tượng MyDouyin">
  &nbsp;
  <img src="docs/hongguo-icon.png" width="56" height="56" alt="Biểu tượng MyHongguo">
  &nbsp;
  <img src="docs/tiktok-icon.png" width="56" height="56" alt="Biểu tượng MyTikTok">
  &nbsp;
  <img src="docs/bilibili-icon.png" width="56" height="56" alt="Biểu tượng MyBili">
  &nbsp;
  <img src="docs/youtube-icon.png" width="56" height="56" alt="Biểu tượng MyYouTube">
  &nbsp;
  <img src="docs/renren-icon.png" width="56" height="56" alt="Biểu tượng MyRenren">
  &nbsp;
  <img src="docs/tvbox-icon.png" width="56" height="56" alt="Biểu tượng MyTV">
  &nbsp;
  <img src="docs/fanqie-icon.png" width="56" height="56" alt="Biểu tượng MyFanqie">
  &nbsp;
  <img src="docs/live-icon.png" width="56" height="56" alt="Biểu tượng MyLive">
  &nbsp;
  <img src="docs/ximalaya-icon.png" width="56" height="56" alt="Biểu tượng MyXimalaya">
</p>

# MyDouyin (Phiên bản Đa Ngôn Ngữ — Tiếng Việt)

**Ứng dụng nguồn mở gốc (native) 10 trong 1 cho video ngắn, phát trực tiếp, phim bộ, truyện chữ và sách nói (Windows / macOS / Linux / Android / Android TV / iOS / Docker)**

**Tiếng Việt** · [简体中文](README.md) · [English](README.en.md)

![Go + MyGo Native](https://img.shields.io/badge/Go-MyGo%20Native-00add8?style=flat-square&logo=go&logoColor=white)
[![Apache-2.0](https://img.shields.io/badge/License-Apache%202.0-2563eb?style=flat-square)](LICENSE)
![Windows 10/11 x64](https://img.shields.io/badge/Windows-10%20%7C%2011%20x64-0078d4?style=flat-square)
![i18n vi-VN | en-US | zh-CN](https://img.shields.io/badge/i18n-Ti%E1%BA%BFng%20Vi%E1%BB%87t%20%7C%20English%20%7C%20%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87-fe2c55?style=flat-square)

</div>

---

## Giới thiệu

MyDouyin được xây dựng bằng **Go** và framework giao diện native **[MyGo](https://github.com/egoist/mygo)**, hợp nhất **Douyin, Phim ngắn Hongguo, TikTok, Bilibili, YouTube, Phim Renren, MyTV (TVBox), Truyện Fanqie, MyLive (Live tổng hợp 4 nền tảng), Ximalaya** cùng **Kho tiện ích (Plugin Market)** trong một tệp thực thi gọn nhẹ duy nhất.

Ứng dụng không dùng Electron, không cần giả lập Android, không cần FFmpeg hay Node/yt-dlp; video được giải mã trực tiếp qua phần cứng hệ điều hành (Media Foundation + D3D11 trên Windows, AVFoundation trên macOS, GStreamer trên Linux).

> [!IMPORTANT]
> MyDouyin là dự án mã nguồn mở độc lập của tác giả `@margbug01` theo giấy phép **Apache License 2.0** (xem [LICENSE](LICENSE) và [NOTICE](NOTICE)). Phiên bản Việt hóa này giữ nguyên hoàn toàn mã nguồn gốc, API Douyin thật, cơ chế xác thực, cookie/session và giấy phép bản quyền của tác giả.

---

## Điểm mới của phiên bản Việt hóa & Đa ngôn ngữ

- **Mặc định Tiếng Việt (`vi-VN`)** ngay khi cài đặt mới, với **7.951 khóa giao diện** bao phủ toàn bộ 10 chế độ, thanh bên, trình phát video, bình luận, tin nhắn, hộp thoại, thông báo, khay hệ thống (system tray), tiêu đề cửa sổ và màn hình lỗi khởi động.
- **Chuyển đổi ngôn ngữ tức thì không cần khởi động lại**:
  - Mở **Cài đặt → Giao diện & Cửa sổ → Ngôn ngữ ứng dụng** (`Tiếng Việt`, `English`, `简体中文`, `繁體中文`).
  - Giao diện tự động cập nhật ngay lập tức, **không làm mất trạng thái đăng nhập, video đang xem, lịch sử xem hay cookie**.
  - Tự động lưu vào `settings.json` và khôi phục cho lần mở tiếp theo.
- **Định dạng dữ liệu theo khu vực Việt Nam**:
  - Ngày tháng: `dd/MM/yyyy`, giờ: `HH:mm`.
  - Thời gian tương đối: `Vừa xong`, `5 phút trước`, `2 giờ trước`, `Hôm qua`, `3 ngày trước`, `1 tuần trước`.
  - Số lượt xem/thích/theo dõi: `10 N`, `100 N`, `1 Tr`, `100 Tr`, `1,2 Tỷ` (không làm thay đổi dữ liệu gốc từ API).
- **Tối ưu giao diện & kiểu chữ cho tiếng Việt**:
  - Ưu tiên font hệ thống hỗ trợ đầy đủ dấu tiếng Việt (`Segoe UI` trên Windows, `system-ui` trên macOS, `Noto Sans` trên Linux) kèm font dự phòng CJK cho nội dung tiếng Trung.
  - Tự động nới rộng thanh bên (sidebar), thanh công cụ trình phát và hỗ trợ tooltip đầy đủ cho nhãn dài trên cả Chế độ Sáng (Light Mode), Chế độ Tối (Dark Mode), DPI 100%–200% và các độ phân giải `1366x768`, `1920x1080`, `2560x1600`.
- **Dịch thuật AI với OpenAI Responses API (Tùy chọn, tắt mặc định)**:
  - Hỗ trợ dịch 6 loại nội dung: **Bình luận**, **Phản hồi bình luận**, **Mô tả video**, **Tiểu sử người dùng**, **Tiêu đề livestream** (Douyin / TikTok / MyLive) và **Phụ đề văn bản (WebVTT / .srt)**.
  - Tích hợp **OpenAI Responses API** chính thức (`POST https://api.openai.com/v1/responses`) cùng **Structured Outputs (JSON Schema)** ghép chặt theo ID từng bình luận, gom **10–20 bình luận / yêu cầu** khi dịch hàng loạt, tự hủy yêu cầu cũ khi chuyển video, lưu cache cục bộ bền vững, bỏ qua nội dung đã là tiếng Việt hoặc chỉ chứa emoji/số, và bảo toàn nguyên vẹn `@username`, `#hashtag`, URL, emoji.
  - Mục cài đặt riêng **Cài đặt → Dịch thuật AI**: bật/tắt (có xác nhận quyền riêng tư & chi phí trước khi kích hoạt), chọn model đang hoạt động có chi phí thấp (`gpt-5.4-nano` mặc định, `gpt-5.4-mini`, `gpt-5.4` hoặc model tùy chỉnh; tự động nâng cấp model cũ đã ngừng hỗ trợ), kiểm tra kết nối, ngôn ngữ nguồn (tự động nhận diện) & ngôn ngữ đích (mặc định Tiếng Việt), bật/tắt tự động dịch bình luận / mô tả / phản hồi (tất cả mặc định tắt), **Hiển thị song ngữ** / **Chỉ hiển thị bản dịch**, **Sao chép bản dịch**, **Dịch tất cả bình luận đang hiển thị**, **Thử dịch lại**, giới hạn token theo ngày, thống kê token, chi phí USD ước tính và xóa bộ nhớ đệm bản dịch.
  - **Bảo mật API Key**: KHÔNG hardcode, KHÔNG lưu dạng văn bản thuần vào `settings.json`, KHÔNG ghi vào log; lưu trực tiếp trong **Windows Credential Manager** / **macOS Keychain** hoặc đọc từ biến môi trường `OPENAI_API_KEY`. Tuyệt đối không gửi cookie, phiên đăng nhập Douyin hay tin nhắn riêng tư (DM) lên OpenAI. Khi chưa cấu hình API Key, toàn bộ giao diện tiếng Việt vẫn hoạt động bình thường 100% ngoại tuyến.

---

## Các chế độ tích hợp

| Phím tắt nhóm | Chế độ | Tính năng nổi bật |
| --- | --- | --- |
| `Ctrl+1` / `⌘1` | **Douyin (MyDouyin)** | Không gian đề xuất, giải mã phần cứng 1080p, 7 mức thu phóng, chương video, thanh bên tùy chỉnh, bình luận ảnh, phát trực tiếp |
| `Ctrl+1` / `⌘1` | **TikTok (MyTikTok)** | Đề xuất / Đang theo dõi / LIVE, dịch phụ đề WebVTT, cô lập proxy nước ngoài |
| `Ctrl+2` / `⌘2` | **Phim ngắn Hongguo** | Xem phim ngắn & phim hoạt hình miễn phí không cần đăng nhập, tự động chuyển mùa |
| `Ctrl+3` / `⌘3` | **Bilibili (MyBili)** | Đề xuất App/Web, nhiều tài khoản, tải xuống hàng loạt, bình luận chạy (danmaku) |
| `Ctrl+3` / `⌘3` | **YouTube (MyYouTube)** | Phát SABR thuần Go, đổi kênh âm thanh, phụ đề song ngữ, đăng nhập OAuth2 |
| `Ctrl+4` / `⌘4` | **Phim Renren** | Phim Mỹ / Hàn / Nhật / Hoạt hình, dự phòng CDN, danmaku |
| `Ctrl+4` / `⌘4` | **MyTV (TVBox)** | Nguồn TVBox, WebDAV/OpenList, giải mã MKV nhiều kênh âm thanh/phụ đề, IPTV M3U, DLNA |
| `Ctrl+5` / `⌘5` | **MyLive (Live tổng hợp)** | Huya / Douyu / Bilibili / Douyin, chia lưới `1x1` đến `2x2`, khuếch đại âm lượng 300% |
| `Ctrl+6` / `⌘6` | **Truyện Fanqie** | Đọc chương miễn phí, bình luận đoạn, tự động đọc, nghe sách TTS, đọc 2 trang |
| `Ctrl+6` / `⌘6` | **Ximalaya** | Sách nói & podcast, phát nền bằng thanh mini khi chuyển sang đọc truyện |
| Theo tiện ích | **Kho tiện ích (Plugins)** | Runtime TypeScript thuần Go (`moejs`): Dongpian, Xiaohongshu, Zhihu... |

---

## Chạy nhanh trên Windows 11 x64

### Cách 1: Chạy trực tiếp tệp thực thi đã build

```powershell
.\dist\MyDouyin-VI.exe
```

Ứng dụng sẽ mở ngay bằng **Tiếng Việt** mặc định. Để đổi ngôn ngữ bất kỳ lúc nào:
1. Nhấn biểu tượng **Cài đặt** ở thanh bên trái.
2. Chọn **Giao diện & Cửa sổ**.
3. Tại mục **Ngôn ngữ ứng dụng**, chọn `Tiếng Việt`, `English`, `简体中文` hoặc `繁體中文`.

### Cách 2: Chạy hoặc biên dịch từ mã nguồn

Yêu cầu **Go 1.27.3+**:

```powershell
# Chạy trực tiếp ở chế độ phát triển
go run .

# Kiểm tra tính toàn vẹn của hệ thống đa ngôn ngữ
go run ./scripts/check-i18n.go

# Chạy kiểm thử đơn vị
go test -short . ./internal/...
```

Xem chi tiết hướng dẫn build đầy đủ tại [docs/BUILD_WINDOWS.md](docs/BUILD_WINDOWS.md).

---

## Tài liệu liên quan

- Kiến trúc hệ thống đa ngôn ngữ (i18n) & dịch nội dung: [docs/I18N.md](docs/I18N.md)
- Hướng dẫn dịch thuật & bổ sung ngôn ngữ mới: [docs/TRANSLATION_GUIDE.md](docs/TRANSLATION_GUIDE.md)
- Hướng dẫn build trên Windows 11 x64: [docs/BUILD_WINDOWS.md](docs/BUILD_WINDOWS.md)
- Báo cáo kiểm toán và kiểm thử Việt hóa: [docs/I18N_REPORT.md](docs/I18N_REPORT.md)

---

## Giấy phép & Ghi nhận

- Mã nguồn gốc: [margbug01/MyDouyin](https://github.com/margbug01/MyDouyin)
- Giấy phép: [Apache License 2.0](LICENSE) — giữ nguyên toàn bộ [LICENSE](LICENSE) và [NOTICE](NOTICE) của tác giả.
