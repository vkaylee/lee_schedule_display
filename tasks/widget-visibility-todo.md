# Checklist: Rà soát thành phần widget display

Chi tiết, nghiệm thu và phụ thuộc: [widget-visibility-plan.md](widget-visibility-plan.md).

- [x] 1. Đã sửa múi giờ preview và CSS; browser kiểm tra múi giờ mock khác UTC, lỗi API và bật/tắt.
- [x] 2. Đã sửa CSS widget kết nối và lịch tiếp theo; browser kiểm tra các ngưỡng rộng/hẹp bằng dữ liệu thử.
- [x] Checkpoint A: test tập trung và browser cho 1–2, so sánh múi giờ preview/public.
- [x] 3. Nhãn Sắp tới của widget trạng thái hoạt động độc lập với tiêu đề/người tổ chức; đã có test SSR cho trạng thái và riêng tư.
- [ ] 4. Đã thêm test SSR bật/tắt phần phụ và cảnh báo nội dung tràn; còn kiểm tra style, i18n và các trạng thái đầy đủ trên browser.
- [ ] Checkpoint B: chạy `leedevkit test all --json`, kiểm thử browser và báo cáo phần chưa xác minh.
