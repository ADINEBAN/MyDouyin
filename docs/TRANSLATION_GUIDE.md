# Hướng dẫn Dịch thuật & Đồng bộ Đa ngôn ngữ — MyDouyin

Tài liệu này dành cho biên dịch viên và lập trình viên muốn chỉnh sửa bản dịch tiếng Việt, thêm ngôn ngữ mới, hoặc đồng bộ mã nguồn mới nhất từ repository gốc `margbug01/MyDouyin` mà vẫn giữ nguyên bản Việt hóa.

---

## 1. Cấu trúc tệp ngôn ngữ

Tất cả tài nguyên bản dịch được đặt trong `internal/i18n/locales/` và nhúng trực tiếp vào tệp nhị phân bằng `go:embed`:

- `internal/i18n/locales/vi-VN.json` — Tiếng Việt (mặc định)
- `internal/i18n/locales/en-US.json` — English
- `internal/i18n/locales/zh-CN.json` — 简体中文

Mỗi tệp là một đối tượng JSON phẳng UTF-8 có danh sách khóa (key) **đồng nhất 100%** giữa cả 3 tệp, sắp xếp theo bảng chữ cái và phân nhóm theo tên miền (`nav.*`, `search.*`, `video.*`, `user.*`, `auth.*`, `common.*`, `settings.*`, `translate.*`, `douyin.*`, `tiktok.*`, `bili.*`, `hongguo.*`, `fanqie.*`, `live.*`, `tvbox.*`, `youtube.*`, `renren.*`, `ximalaya.*`, `plugin.*`, `media.*`, `core.*`).

---

## 2. Quy chuẩn thuật ngữ Tiếng Việt (Phong cách TikTok / Douyin VN)

Để giao diện tự nhiên, ngắn gọn và đồng nhất, luôn tuân thủ bảng thuật ngữ chuẩn sau:

| Tiếng Trung | Tiếng Anh | Tiếng Việt chuẩn | Ghi chú ngữ cảnh |
| --- | --- | --- | --- |
| 首页 | Home | Trang chủ | Thanh điều hướng |
| 推荐 | For You | Đề xuất | Luồng video đề xuất |
| 精选 | Featured | Nổi bật | Lưới video nổi bật |
| 关注 | Following / Follow | Đang theo dõi / Theo dõi | Tab dùng "Đang theo dõi", nút hành động dùng "Theo dõi" |
| 取消关注 | Unfollow | Bỏ theo dõi | Nút hủy theo dõi |
| 朋友 | Friends | Bạn bè | Tab bạn bè |
| 发现 | Explore | Khám phá | Tab khám phá |
| 直播 | Live | LIVE / Trực tiếp | Tab ngắn dùng `LIVE`, câu mô tả dùng `Trực tiếp` |
| 搜索 | Search | Tìm kiếm | Ô tìm kiếm |
| 私信 / 消息 | Messages | Tin nhắn | Hộp thư riêng |
| 通知 | Notifications | Thông báo | Thông báo tương tác |
| 我的 | Profile | Cá nhân | Hồ sơ cá nhân |
| 设置 | Settings | Cài đặt | Bảng cài đặt |
| 喜欢 | Liked | Đã thích | Danh sách video đã thích |
| 点赞 | Like | Thích | Nút thả tim |
| 收藏 | Favorites | Yêu thích | Danh sách lưu/yêu thích |
| 评论 | Comments | Bình luận | Bảng bình luận |
| 回复 | Reply | Trả lời | Phản hồi bình luận |
| 分享 | Share | Chia sẻ | Nút chia sẻ |
| 复制链接 | Copy link | Sao chép liên kết | Menu sao chép |
| 下载 | Download | Tải xuống | Nút & trình quản lý tải |
| 播放速度 / 倍速 | Speed | Tốc độ phát | Trình phát video |
| 清晰度 | Quality | Chất lượng video | Chọn độ phân giải |
| 全屏 | Full screen | Toàn màn hình | Nút toàn màn hình |
| 字幕 | Subtitles | Phụ đề | Trình phát & cài đặt |
| 登录 / 退出登录 | Sign in / Sign out | Đăng nhập / Đăng xuất | Quản lý tài khoản |
| 扫码登录 | Scan QR to sign in | Quét mã QR để đăng nhập | Đăng nhập QR |
| 确定 / 取消 / 保存 | Confirm / Cancel / Save | Xác nhận / Hủy / Lưu | Nút hộp thoại |
| 加载中 / 重试 | Loading / Retry | Đang tải... / Thử lại | Trạng thái tải/lỗi |
| 暂无数据 | No data | Chưa có dữ liệu | Trạng thái trống |
| 网络错误 | Network error | Lỗi kết nối mạng | Lỗi mạng |
| 粉丝 / 作品 | Followers / Posts | Người theo dõi / Bài đăng | Hồ sơ tài khoản |
| 历史记录 / 观看历史 | Watch history | Lịch sử xem | Danh sách đã xem |
| 稍后再看 | Watch later | Xem sau | Danh sách xem sau |
| 检查更新 | Check for updates | Kiểm tra cập nhật | Cài đặt cập nhật |

---

## 3. Quy tắc kỹ thuật bắt buộc khi dịch

1. **Giữ nguyên 100% placeholder định dạng Go (`fmt`)**: `%s`, `%d`, `%.1f`, `%q`, `%v`, `%[1]s`, `%%`. Có thể đảo vị trí bằng `%[1]s` / `%[2]d` khi cấu trúc câu tiếng Việt yêu cầu, nhưng không được xóa hoặc đổi kiểu specifier.
2. **Ngắn gọn cho nút và tab**: Các nhãn trên thanh bên (sidebar), tab và nút trình phát nên ngắn (1–3 từ) để tránh tràn khung ở màn hình `1366x768` hoặc DPI 150%–200%.
3. **Không để sót chữ Hán** trong `vi-VN.json` (trừ tên ngôn ngữ bản địa như `简体中文`, `繁體中文` hoặc tên font hệ thống như `苹方-简`).
4. **UTF-8 chuẩn, đủ dấu tiếng Việt**: Không sử dụng tiếng Việt không dấu hoặc mã hóa Windows-1258.
5. **Không dịch tên khóa JSON API, đường dẫn endpoint, tên biến/hàm Go**.

---

## 4. Kiểm tra tự động sau khi chỉnh sửa bản dịch

Luôn chạy 3 lệnh kiểm tra sau:

```powershell
# Kiểm tra toàn bộ tệp JSON + quét AST mã nguồn app
go run ./scripts/check-i18n.go

# Chạy kiểm thử gói i18n
go test -v ./internal/i18n

# Kiểm tra không còn chuỗi tiếng Trung nào bị lọt trong ứng dụng
go test -short ./internal/app -run 'TestVietnameseHasEveryString|TestEnglishHasEveryString|TestShownTextGoesThroughTl'
```

---

## 5. Cách thêm ngôn ngữ mới (ví dụ: Tiếng Nhật `ja-JP` hoặc Tiếng Hàn `ko-KR`)

1. Sao chép `internal/i18n/locales/en-US.json` thành `internal/i18n/locales/ja-JP.json` và dịch toàn bộ giá trị.
2. Khai báo hằng số ngôn ngữ mới trong `internal/i18n/i18n.go` (`LangJA = "ja-JP"`), thêm vào `SupportedLanguages`, `NormalizeLanguage`, `TFor`, và `TranslateSourceFor`.
3. Thêm `locales/ja-JP.json` vào chỉ thị `//go:embed` trong `internal/i18n/loader.go`.
4. (Tùy chọn) Bổ sung quy tắc định dạng số/ngày trong `internal/i18n/format.go`.
5. Cập nhật `scripts/check-i18n.go` và chạy `go test ./internal/i18n`.

---

## 6. Đồng bộ phiên bản mới từ repository gốc mà vẫn giữ bản Việt hóa

Vì toàn bộ logic gốc của `MyDouyin` giữ nguyên chuỗi nguồn tiếng Trung và toàn bộ bản Việt hóa nằm gọn trong `internal/i18n/`, `internal/translate/`, `internal/app/content_translate.go` và một vài điểm nối nhỏ trong `internal/app`, việc cập nhật từ upstream rất sạch sẽ:

```powershell
# 1. Lấy mã nguồn mới nhất từ upstream
git fetch origin main

# 2. Chuyển sang nhánh Việt hóa và merge/rebase từ main
git checkout feature/vietnamese-localization
git rebase origin/main
# (hoặc: git merge origin/main)

# 3. Quét tìm các chuỗi giao diện tiếng Trung mới mà upstream vừa thêm
go test -short ./internal/app -run TestVietnameseHasEveryString "-i18n.vi_missing=missing_vi.tsv"

# 4. Bổ sung các khóa mới tìm thấy trong missing_vi.tsv vào cả 3 tệp:
#    - internal/i18n/locales/zh-CN.json
#    - internal/i18n/locales/en-US.json
#    - internal/i18n/locales/vi-VN.json

# 5. Xác minh toàn bộ bộ kiểm thử và build lại
go run ./scripts/check-i18n.go
go test -short . ./internal/...
go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/MyDouyin-VI.exe .
```
