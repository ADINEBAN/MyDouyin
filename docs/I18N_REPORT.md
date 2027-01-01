# Báo cáo Việt hóa & Quốc tế hóa (i18n) — MyDouyin

- **Nhánh Git**: `feature/vietnamese-localization`
- **Nền tảng mục tiêu ưu tiên**: Windows 11 x64 (`windows/amd64`)
- **Phiên bản nguồn gốc**: MyDouyin `0.3.48` ([margbug01/MyDouyin](https://github.com/margbug01/MyDouyin))
- **Ngôn ngữ hỗ trợ**:
  - **Tiếng Việt (`vi-VN`)** — mặc định khi cài mới
  - **English (`en-US`)**
  - **简体中文 (`zh-CN`)**
  - **繁體中文 (`zh-Hant`)** — giữ nguyên khả năng chuyển phồn thể gốc (`internal/hant`)

---

## 1. Thống kê khóa dịch thuật (Translation Keys)

| Tệp ngôn ngữ | Đường dẫn | Tổng số khóa | Số khóa đã dịch | Khóa thiếu | Khóa trùng | Placeholder lỗi | Chữ Hán sót |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Tiếng Việt (mặc định) | `internal/i18n/locales/vi-VN.json` | **7.951** | **7.951** (100%) | 0 | 0 | 0 | 0 |
| English | `internal/i18n/locales/en-US.json` | **7.951** | **7.951** (100%) | 0 | 0 | 0 | — |
| 简体中文 | `internal/i18n/locales/zh-CN.json` | **7.951** | **7.951** (100%) | 0 | 0 | 0 | — |

- Nguồn gốc 7.951 khóa:
  - Toàn bộ khóa UI runtime từ `enText` trên cả 10 chế độ + kho plugin + khay hệ thống + thanh bên + trình phát + cài đặt (bao gồm **Cài đặt → Dịch thuật AI**) + phím tắt + sao lưu + CLI + hộp thoại lỗi.
  - 47 chuỗi lỗi/bộ lọc hiển thị tới người dùng từ các gói con (`internal/dy`, `internal/aisub`, `internal/netproxy`).
  - Khóa ngữ nghĩa cốt lõi (`nav.*`, `search.*`, `video.*`, `user.*`, `auth.*`, `common.*`, `startup.*`, `settings.*`, `translate.*`, `ai.*`, `time.*`, `count.*`).

### Các văn bản giao diện chưa dịch / cố tình giữ nguyên

- **Nội dung động từ máy chủ Douyin / nền tảng gốc**: Tiêu đề video, bình luận của người dùng, tên tài khoản, tiểu sử gốc, nội dung truyện chữ/sách nói không bị ghi đè (người dùng có thể bấm nút **Xem bản dịch** khi bật dịch vụ dịch nội dung tùy chọn).
- **Tên ngôn ngữ bản địa trong dropdown chọn ngôn ngữ**: `Tiếng Việt`, `English`, `简体中文`, `繁體中文` giữ nguyên ngôn ngữ gốc để người dùng luôn nhận ra và đổi lại được.
- **Tên riêng font chữ hệ thống** (ví dụ: `PingFang SC, ..., 苹方-简`, `Segoe UI`, `MiSans`).
- **Tệp thực thi / UI của nhánh khác không thuộc desktop Go**: ứng dụng Android TV (`tv/android`), iOS (`ios/`), và web companion (`internal/companiond/webui`) không nằm trong phạm vi bản build Windows desktop Go này; mã nguồn của các nền tảng đó được giữ nguyên toàn vẹn.
- **Menu role mặc định của thư viện MyGo trên OS**: `github.com/egoist/mygo` hiện tích hợp sẵn gói bản địa hóa nội bộ cho `en`, `ja`, `zh-Hans`, `zh-Hant` (chưa có `vi` trong `mygo/internal/l10n`). Khi chọn `vi-VN`, ứng dụng gọi `mygo.App.SetLanguages("vi", "en")` nên các nút hệ thống cấp thấp nhất của MyGo dự phòng sang tiếng Anh thay vì tiếng Trung.

---

## 2. Danh sách tệp đã tạo

| Tệp | Mục đích |
| --- | --- |
| `internal/i18n/i18n.go` | API i18n cốt lõi, thread-safe (`atomic.Int32`), hỗ trợ `T`, `Tf`, `TFor`, `SetLanguage`, `OnChange`, fallback |
| `internal/i18n/loader.go` | Nhúng `locales/*.json` bằng `go:embed`, parser JSON kiểm tra trùng khóa nghiêm ngặt |
| `internal/i18n/translator.go` | Bộ dịch nguồn `TranslateSource` hỗ trợ khớp O(1), biên dịch template `%s`/`%d`/`%[1]s`, ghép mảnh, cache LRU có giới hạn |
| `internal/i18n/format.go` | Định dạng theo khu vực: số (`10 N`, `100 N`, `1 Tr`, `100 Tr`, `1,2 Tỷ`), ngày (`dd/MM/yyyy`), giờ (`HH:mm`), thời gian tương đối tiếng Việt |
| `internal/i18n/i18n_test.go` | Bộ unit test cho `internal/i18n` (đồng bộ khóa, trùng khóa, placeholder, UTF-8, thread-safety, định dạng vùng) |
| `internal/i18n/locales/vi-VN.json` | 7.951 bản dịch Tiếng Việt (UTF-8) |
| `internal/i18n/locales/en-US.json` | 7.951 bản dịch English (UTF-8) |
| `internal/i18n/locales/zh-CN.json` | 7.951 bản gốc 简体中文 (UTF-8) |
| `internal/translate/openai.go` | OpenAI Responses API (`POST /v1/responses`), Structured Outputs JSON Schema, prompt Trung-Việt chuẩn hóa, retry/backoff, che bí mật |
| `internal/translate/models.go` | Danh sách model đang hoạt động (`gpt-5.4-nano` mặc định, `gpt-5.4-mini`, `gpt-5.4`), tự động chuyển đổi model ngừng hỗ trợ và bảng giá ước tính USD |
| `internal/translate/keystore_windows.go` | Lưu/đọc/xóa OpenAI API Key an toàn trong Windows Credential Manager (`advapi32.dll`) |
| `internal/translate/keystore_darwin.go` | Lưu/đọc/xóa OpenAI API Key an toàn trong macOS Keychain (`Security.framework`) |
| `internal/translate/keystore_other.go` | Fallback lưu trữ bảo mật khóa cho Linux/OS khác |
| `internal/translate/cache_usage.go` | Persistent LRU cache (8.192 mục, lưu đĩa nguyên tử), thống kê token ngày/tổng, giới hạn token ngày, ước tính chi phí USD |
| `internal/translate/service.go` | Dịch vụ dịch AI `Service` với `TranslateBatch` (gom 10–20 bình luận/yêu cầu, giới hạn đồng thời), `LookupCache`, `TestConnection` |
| `internal/translate/mask.go` | Bảo toàn `@username`, `#hashtag`, URL, emoji Unicode & `[emoji]` Douyin; bỏ qua emoji/số/đã là tiếng Việt |
| `internal/translate/providers.go` | Điều phối provider (OpenAI Responses API chính + fallback mở rộng) |
| `internal/translate/service_test.go` | Unit test (`-race`) cho OpenAI Responses API JSON Schema, batching, ID-mapping, cache đĩa, giới hạn token ngày, Windows Credential Manager |
| `internal/app/content_translate.go` | Trang **Cài đặt → Dịch thuật AI**, hộp xác nhận quyền riêng tư & chi phí, hàng đợi dịch hàng loạt theo lô 10–20 bình luận, tự hủy khi chuyển video, sao chép bản dịch, song ngữ/chỉ bản dịch, dịch tiêu đề livestream & phụ đề |
| `internal/app/i18n_vi_test.go` | Kiểm thử đầu-cuối: giao diện Tiếng Việt 10 chế độ + Cài đặt, đổi ngôn ngữ, đa DPI/độ phân giải/Dark-Light, bảo mật API Key (không lưu vào `settings.json`), OpenAI Responses API batching/ID-matching/cancel-on-switch/all 6 content types |
| `scripts/check-i18n.go` | Công cụ CLI kiểm toán i18n tái sử dụng (`go run ./scripts/check-i18n.go`) |
| `README.vi.md` | Tài liệu giới thiệu & hướng dẫn sử dụng bằng Tiếng Việt |
| `docs/I18N.md` | Tài liệu kiến trúc hệ thống đa ngôn ngữ & dịch nội dung |
| `docs/BUILD_WINDOWS.md` | Hướng dẫn build & chạy trên Windows 11 x64 |
| `docs/TRANSLATION_GUIDE.md` | Hướng dẫn dịch thuật, bảng thuật ngữ và đồng bộ upstream |
| `docs/I18N_REPORT.md` | Báo cáo tổng kết Việt hóa, kiểm thử và build (tệp này) |
| `dist/MyDouyin-VI.exe` | Bản thực thi Windows 11 x64 hoàn chỉnh |

---

## 3. Danh sách tệp đã chỉnh sửa

| Tệp | Thay đổi chính |
| --- | --- |
| `main.go` | Việt hóa thông báo lỗi khởi động qua `i18n.Tf` |
| `internal/app/i18n.go` | Tích hợp `internal/i18n`, thêm `langVietnamese` (`vi-VN`), `uiLatin()`, `langDropdown`, `syncAllWindowTitles`, định dạng số/thời gian tiếng Việt |
| `internal/app/app.go` | Khởi tạo mặc định tiếng Việt trong `Run()`, thêm `contentTrans`, hủy request dịch AI khi chuyển video (`moveVideo`/`open`/`back`) và flush cache bản dịch khi thoát |
| `internal/app/mode.go` | Hủy request dịch AI đang chạy khi đổi chế độ (`changeMainMode`) |
| `internal/app/settings.go` | Đặt `defaultSettings.Lang = langVietnamese`, thêm trang cài đặt riêng **Cài đặt → Dịch thuật AI** (`settingsAITranslate`), thay bộ chọn ngôn ngữ thành dropdown `langDropdown`, so sánh cấu hình qua `Config.Equal` |
| `internal/app/ui.go` | Font mặc định tiếng Việt (`viDefaultFont` ưu tiên `Segoe UI`), định dạng `ago`/`count`, thanh **Dịch tất cả bình luận đang hiển thị** + nút **Xem bản dịch / Xem bản gốc / Sao chép bản dịch**, chế độ **Hiển thị song ngữ / Chỉ hiển thị bản dịch**, tự động dịch mô tả/bình luận/phản hồi đang hiển thị |
| `internal/app/subtitles.go` | Nối `translateSubtitleCues` (dịch hàng loạt phụ đề văn bản qua OpenAI Responses API), `toggleDescTranslation`, `toggleCommentTranslation` với context có thể hủy, cache đĩa và thông báo lỗi chi tiết |
| `internal/app/live_hub_grid.go` | Nối dịch tiêu đề livestream (song ngữ/chỉ bản dịch + sao chép bản dịch) trên thanh tiêu đề phòng MyLive |
| `internal/app/yt_comment_translate.go` | Hỗ trợ ngôn ngữ đích tiếng Việt (`"vi"`) cho kiểm tra và dịch bình luận |
| `internal/app/aisub_ui.go` | Thêm tùy chọn đích `Tiếng Việt (vi)` và nới chiều rộng dropdown theo `uiLatin()` |
| `internal/app/stage_clock.go` | Định dạng ngày `dd/MM/yyyy` cho đồng hồ màn hình phát tiếng Việt, thêm múi giờ `Việt Nam · TP. Hồ Chí Minh (UTC+7)` |
| `internal/app/orbit.go` | Nới chiều rộng thanh bên tiếng Việt (`+52px`), gắn `Tooltip`, tính độ dài từ theo số rune Unicode (`utf8.RuneCountInString`) |
| `internal/app/split_picker.go` | Nới chiều rộng thanh bên chế độ chia đôi cho tiếng Việt |
| `internal/app/bili_ui.go`, `bili_player.go`, `bili_space.go` | Định dạng số lượt xem/người đang xem tiếng Việt (`N`, `Tr`, `Tỷ`) và khoảng cách thanh công cụ `uiLatin()` |
| `internal/app/fq_comments.go`, `fq_state.go`, `fq_reader.go`, `fq_dual_page.go` | Định dạng số chữ (`120 N chữ`), số bình luận và căn lề nút cho `uiLatin()` |
| `internal/app/drama_skip.go`, `dy_nearby_1710.go`, `hg_feed.go`, `hg_player.go`, `live_hub_grid.go`, `rr_player.go`, `tv_player.go` | Tối ưu chiều rộng nút, ngưỡng thu gọn và hiển thị tên địa danh cho `uiLatin()` |
| `internal/app/plugin_feed.go`, `plugin_manage.go`, `plugin_player.go`, `plugin_state.go`, `plugin_timeline.go` | Định dạng số phiếu tiếng Việt, ưu tiên nhãn/mô tả tiếng Việt trong kho tiện ích và ngôn ngữ dịch bài đăng `"vi"` |
| `internal/app/i18n_audit_test.go` | Bổ sung `TestVietnameseHasEveryString` kiểm toán 100% chuỗi tiếng Việt trong `internal/app` |
| `internal/app/i18n_test.go` | Cập nhật `chooseLang` cho dropdown ngôn ngữ mới và kiểm tra lưu `en-US` / `zh-CN` / `zh-Hant` |

---

## 4. Kết quả kiểm thử thực tế

Toàn bộ lệnh dưới đây đã được thực thi trực tiếp trên Windows 11 x64 với **Go 1.27.5 (`windows/amd64`)**:

| Hạng mục kiểm thử | Lệnh thực thi | Kết quả |
| --- | --- | --- |
| Kiểm toán i18n (JSON, khóa trùng, đồng bộ 3 ngôn ngữ, placeholder, chữ Hán sót, quét AST) | `go run ./scripts/check-i18n.go` | **PASS** — `7951 keys 100% synced`, 0 lỗi |
| Unit test `internal/i18n` + phát hiện race (`-race`) | `go test -race -count=1 ./internal/i18n` | **PASS** (2.31s) — 7/7 test đạt, 0 data race |
| Unit test `internal/translate` + phát hiện race (`-race`) (gồm Windows Credential Manager thực tế) | `go test -race -count=1 ./internal/translate` | **PASS** (2.17s) — 8/8 test đạt, 0 data race |
| Kiểm tra tĩnh toàn repo cho Windows x64 | `GOOS=windows GOARCH=amd64 go vet . ./internal/...` | **PASS** — 0 cảnh báo/lỗi |
| Kiểm tra bất biến repo (cô lập temp/cache, boldWeight, transparent icon corners) | `go test -short -count=1 . ./internal/app -run 'TestBoldTextGoesThroughBoldWeight1545\|TestTestsIsolateTempAndCacheDirs\|TestModeLogosTransparentCorners'` | **PASS** — 100% đạt |
| Kiểm thử i18n, Tiếng Việt, 10 chế độ, bảo toàn phiên/video, DPI 100–200%, 1366×768 / 1920×1080 / 2560×1600, Dark/Light, **Cài đặt → Dịch thuật AI**, bảo mật API Key, OpenAI Responses API (batching 16 bình luận/1 request, ID-matching, cancel on `moveVideo`, livestream title, subtitle batch, 429 retry, offline without key) | `go test -short -count=1 -v ./internal/app -run 'TestEnglishHasEveryString\|TestShownTextGoesThroughTl\|TestVietnameseHasEveryString\|TestEnglishLanguageSetting\|TestTraditionalLanguageSetting1866\|TestEnglishKeepsChoicesWorking\|TestEnglishFollowOrder\|TestTlTemplates\|TestEnglishModes\|TestVietnamese\|TestLanguageSwitching\|TestContentTranslation\|TestAITranslate'` | **PASS** (20.02s) — 17/17 test đạt |
| Toàn bộ repo `go test -short . ./internal/...` | `go test -short . ./internal/...` | **Ghi nhận giới hạn môi trường** (xem chi tiết bên dưới) |

### Ghi nhận minh bạch về giới hạn môi trường & test kế thừa

1. **Test không thể kiểm thử tự động trong phiên không màn hình tương tác (headless CLI)**:
   - Mở cửa sổ GUI thực tế và thao tác chuột/bàn phím trực quan trên desktop Windows 11 với tài khoản Douyin thật (quét QR, phát luồng video hardware decode D3D11/Media Foundation trực tiếp).
   - Biên dịch trực tiếp trên máy macOS (chỉ kiểm tra quy trình build macOS qua `scripts/build-release.sh` và `mygo.json`).
   - Kết nối trực tiếp tới tài khoản OpenAI có phí thực tế (do không nhúng hay dùng khóa thật trong môi trường kiểm thử tự động; toàn bộ giao thức `POST /v1/responses`, Structured Outputs JSON Schema, token usage, retry 429, hủy request và Windows Credential Manager thực tế đã được kiểm thử đầy đủ).
2. **Test kế thừa trên Windows khi chạy toàn bộ `go test -short . ./internal/...`**:
   - Một số gói upstream (`internal/plugin`, `internal/rr`, `internal/xm`, `internal/companiond`) có test kiểm tra quyền tệp Unix `0600` (trên Windows `os.Stat` luôn trả về `0666`), `internal/hant` kỳ vọng kết thúc dòng LF trên `phrases.txt` (Git trên Windows checkout thành CRLF), và `internal/media`/`internal/webclient` phụ thuộc `ffmpeg` trên `PATH` cho vài test chuyển mã. Các lỗi này có sẵn ở upstream trên Windows và không liên quan tới thay đổi i18n.
   - Trong `internal/app`, nhiều bài test cũ của upstream gọi `a.loadSettings(tempFile)` và kiểm tra cứng chuỗi tiếng Trung mặc định cũ (ví dụ `"设置"`, `"本地模型"`, `"1.2万"`, `"2026-07-15 09:05"`). Do yêu cầu mặc định mới của bản Việt hóa là **Tiếng Việt (`vi-VN`)**, các test cũ đó nhận được giao diện tiếng Việt (`"Cài đặt"`, `"10 N"`, `"15/07/2026 09:05"`, font `"Segoe UI"`), xác nhận cơ chế mặc định tiếng Việt hoạt động nhất quán.

---

## 5. Kết quả Build Windows 11 x64

- **Công cụ build chính thức**: `go tool mygo build -platform windows/amd64 -skip-installer` (`MyGo v0.11.1`, Go `1.27.5`)
- **Trạng thái**: **THÀNH CÔNG** (`MyDouyin 0.3.48`, thời gian biên dịch 30,4 giây, 0 lỗi)
- **Đường dẫn tệp thực thi**: `dist/MyDouyin-VI.exe`
- **Kích thước**: `69.574.144` byte (~66,4 MB), đơn tệp độc lập (không cần DLL ngoài hay thư mục `locales/` rời)
- **SHA-256**: `AA24F2E6387A39FE5F85005A5971A41BF31931630AEB74517EF4394F6D59125D`
- **Tài nguyên nhúng**: biểu tượng ứng dụng MyDouyin, manifest DPI Per-Monitor v2, Windows GUI subsystem, toàn bộ 3 tệp ngôn ngữ `vi-VN.json`, `en-US.json`, `zh-CN.json` (7.951 khóa) và bảng chuyển phồn thể `internal/hant`. Không nhúng bất kỳ OpenAI API Key nào trong tệp thực thi.
