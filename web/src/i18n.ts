// Tiny dictionary-based i18n: no dependency, same device-local pattern as theme.ts.
import { useCallback, useEffect, useState } from 'react'

export type Lang = 'en' | 'vi'
export const LANGS: Lang[] = ['en', 'vi']

const en = {
  'common.skipToContent': 'Skip to content',
  'common.loading': 'Loading',
  'common.allIdeas': 'All ideas',
  'common.ideas': 'Ideas',
  'common.roadmap': 'Roadmap',
  'common.signIn': 'Sign in',
  'common.signOut': 'Sign out',
  'common.saveChanges': 'Save changes',
  'common.settings': 'Settings',
  'common.edit': 'Edit',
  'common.delete': 'Delete',
  'common.save': 'Save',

  'status.open': 'Open',
  'status.planned': 'Planned',
  'status.in_progress': 'In progress',
  'status.done': 'Done',
  'status.declined': 'Declined',

  'notFound.pageTitle': 'Page not found',
  'notFound.title': "We couldn't find that page.",
  'notFound.body': 'It may have moved or been deleted.',
  'notFound.back': 'Back to all ideas',

  'errorBoundary.title': 'Something went wrong.',
  'errorBoundary.retry': 'Try again',
  'errorBoundary.pageTitleNotFound': 'Idea not found',
  'errorBoundary.pageTitleError': 'Something went wrong',

  'header.mainNav': 'Main',
  'header.settingsFor': 'Your settings — {email}',
  'header.themeLight': 'Switch to light theme',
  'header.themeDark': 'Switch to dark theme',

  'board.pageTitle': 'Ideas',
  'board.heroTitle': 'What should we build next?',
  'board.heroLead': 'Share an idea or vote on what matters to you. We read every one.',
  'board.shareIdea': 'Share an idea',
  'board.sortGroup': 'Sort ideas',
  'board.top': 'Top',
  'board.new': 'New',
  'board.searchLabel': 'Search ideas',
  'board.searchPlaceholder': 'Search ideas…',
  'board.clearSearch': 'Clear search',
  'board.filterStatus': 'Filter by status',
  'board.all': 'All',
  'board.noMatchTitle': 'No matching ideas.',
  'board.noMatchBody': 'Try another search, or share a new idea.',
  'board.clearFilters': 'Clear filters',
  'board.emptyTitle': 'No ideas yet.',
  'board.emptyBody': 'Be the first to share what we should build.',
  'board.loadMoreError': "We couldn't load more ideas.",
  'board.loadMore': 'Load more',

  'time.justNow': 'just now',
  'time.minutes': '{n}m ago',
  'time.hours': '{n}h ago',
  'time.days': '{n}d ago',

  'vote.closed': 'Closed',
  'vote.voted': 'Voted',
  'vote.vote': 'Vote',
  'vote.titleClosed': 'Voting is closed for this idea',
  'vote.titleRemove': 'Click to remove your vote',
  'vote.titleAdd': 'Vote for this idea',
  'vote.labelClosed': '{title}: voting closed, {n} votes',
  'vote.labelAdd': 'Vote for {title} ({n})',
  'vote.labelRemove': 'Remove vote from {title} ({n})',

  'comments.one': '{n} comment',
  'comments.other': '{n} comments',
  'ideas.one': '{n} idea',
  'ideas.other': '{n} ideas',
  'comment.deleteAria': 'Delete comment',
  'comment.confirm': 'Delete this comment?',
  'comment.confirmGroup': 'Confirm delete',
  'comment.delete': 'Delete',
  'comment.cancel': 'Cancel',
  'comment.yesDelete': 'Yes, delete',
  'toast.dismiss': 'Dismiss message',

  'new.pageTitle': 'Share an idea',
  'new.lead': 'Thanks! We read every idea.',
  'new.titleLabel': 'Title',
  'new.titlePlaceholder': 'Short, clear summary',
  'new.titleHint': 'e.g. Export reports to Excel',
  'new.titleMin': 'At least 5 characters.',
  'new.similarAria': 'Similar ideas already posted',
  'new.similarNote': 'Similar ideas already posted — want to vote on one instead?',
  'new.bodyLabel': 'Tell us more (optional)',
  'new.bodyPlaceholder': 'What are you trying to do, and how would this help?',
  'new.submit': 'Post idea',

  'post.deleteConfirm': 'Delete this idea? Comments and votes will go with it.',
  'post.deleted': 'Idea deleted.',
  'post.officialResponse': 'Official response',
  'post.team': '{site} team',
  'post.discussion': 'Discussion',
  'post.noComments': 'No comments yet. Share your thoughts below.',
  'post.closedNote': 'This idea is closed, so new comments are turned off.',
  'post.signInPrefix': 'Sign in',
  'post.signInSuffix': ' to leave a comment.',
  'post.commentsAria': 'Comments',
  'post.commentPlaceholder': 'Write a comment…',
  'post.commentLabel': 'Your comment',
  'post.sendHint': 'to send',
  'post.commentSubmit': 'Comment',
  'post.detailsLabel': 'Details',
  'post.saved': 'Saved.',

  'admin.box': 'Team controls — status & official response',
  'admin.statusLabel': 'Status (changing this emails the author and voters)',
  'admin.responseLabel': 'Official response (optional)',
  'admin.responsePlaceholder': 'Share context with everyone following this idea…',
  'admin.saveStatus': 'Save status',
  'admin.updated': 'Status updated.',

  'roadmap.lead': "What we've planned, what we're working on, and what recently shipped.",
  'roadmap.nothing': 'Nothing here right now.',
  'roadmap.move': 'Move',
  'roadmap.responseLabel': 'Official response (optional)',
  'roadmap.responsePlaceholder': 'Add context for the email…',
  'roadmap.moveTo': 'Move to',
  'roadmap.moveNote': 'Emails the author and everyone who voted.',
  'roadmap.moved': 'Moved to {status}.',
  'roadmap.loadError': 'Could not load the idea.',

  'settings.pageTitle': 'Settings',
  'settings.lead': 'Manage your profile, notifications, appearance, and activity.',
  'settings.displayName': 'Display name',
  'settings.namePlaceholder': 'e.g. Lan',
  'settings.nameHint': 'Shown next to your ideas and comments.',
  'settings.anonymous': 'Anonymous',
  'settings.admin': 'Admin',
  'settings.notifications': 'Notifications',
  'settings.notifyLabel': 'Email me when an idea I follow changes status',
  'settings.notifyHint': 'Sent to {email}. Turn it off here or from the link in any of those emails.',
  'settings.saved': 'Settings saved.',
  'settings.appearance': 'Appearance',
  'settings.appearanceHint': 'Choose how {site} looks on this device.',
  'settings.theme': 'Theme',
  'settings.themeSystem': 'System',
  'settings.themeLight': 'Light',
  'settings.themeDark': 'Dark',
  'settings.language': 'Language',
  'settings.languageHint': 'Choose the language for the interface.',
  'settings.activity': 'Your activity',
  'settings.activityHint': 'Ideas you shared and ideas you follow by voting.',
  'settings.activityTabs': 'Activity lists',
  'settings.yourIdeas': 'Your ideas',
  'settings.voted': 'Voted',
  'settings.noSubmitted': "You haven't shared any ideas yet.",
  'settings.noVoted': "You haven't voted on any ideas yet.",
  'settings.browseIdeas': 'Browse ideas',
  'settings.showingLatest': 'Showing the latest {n} only.',
  'settings.loadingActivity': 'Loading activity',

  'signin.intentIdea': 'Sign in to share your idea',
  'signin.intentVote': 'Sign in to vote',
  'signin.intentComment': 'Sign in to leave a comment',
  'signin.intentDefault': 'Sign in',
  'signin.lead': "No password needed — we'll email you a sign-in link.",
  'signin.expired': 'That sign-in link has already been used or expired. Request a fresh one below.',
  'signin.emailLabel': 'Email address',
  'signin.emailPlaceholder': 'you@example.com',
  'signin.submit': 'Email me a sign-in link',

  'check.pageTitle': 'Check your inbox',
  'check.leadPrefix': 'We sent a sign-in link to',
  'check.yourEmail': 'your email',
  'check.leadSuffix': ". Click it and you're in.",
  'check.note': "The link expires in 15 minutes. If you don't see it, check your spam folder.",
  'check.otherEmail': 'Use a different email',

  'welcome.pageTitle': 'Your name',
  'welcome.title': 'What should we call you?',
  'welcome.lead': 'This is shown next to your ideas and comments. Totally optional.',
  'welcome.nameLabel': 'Your name (optional)',
  'welcome.skip': 'Skip',
  'welcome.continue': 'Continue',

  'unsub.pageTitleOk': 'Unsubscribed',
  'unsub.pageTitleInvalid': 'Link expired',
  'unsub.okTitle': "You're unsubscribed.",
  'unsub.okBody':
    'No more update emails for ideas you voted on. You can turn them back on in settings.',
  'unsub.badTitle': 'That unsubscribe link is not valid.',
  'unsub.badBody': 'Sign in and change your email preference in settings.',
  'unsub.action': 'Email settings',

  'error.network': "We couldn't reach the server. Check your connection and try again.",
  'error.unknown': 'Something went wrong. Please try again.',
  'error.unauthorized': 'Please sign in first.',
  'error.forbidden': "You can't do that.",
  'error.not_found': 'Not found.',
  'error.post_not_found': "We couldn't find that idea.",
  'error.comment_not_found': "We couldn't find that comment.",
  'error.post_closed': 'This idea is closed, so voting and comments are locked.',
  'error.post_not_editable': "Ideas can only be changed by their author while they're open.",
  'error.invalid_link': 'This sign-in link is invalid or has expired. Please request a new one.',
  'error.invalid_unsubscribe': 'This unsubscribe link is not valid.',
  'error.too_many_posts': "You've shared a lot of ideas recently. Please try again later.",
  'error.invalid_json': 'The request body is not valid.',
  'error.internal': 'Something went wrong on our side. Please try again.',
  'error.rate_limited': 'Too many requests. Please wait a moment and try again.',
  'error.unhealthy': 'Database unavailable.',
  'error.unsupported_media_type': 'Requests must be sent as application/json.',
  'error.invalid_email': 'Please enter a valid email address.',
  'error.invalid_name': 'Please keep your name under 50 characters.',
  'error.invalid_comment': 'Comments need between 1 and 2000 characters.',
  'error.invalid_title': 'Please give your idea a title between 5 and 120 characters.',
  'error.invalid_body': 'Please keep the description under 5000 characters.',
  'error.invalid_response': 'Please keep the response under 5000 characters.',
  'error.invalid_status': 'Unknown status.',
  'error.invalid_lang': 'Unknown language.',
  'error.invalid_cursor': 'Invalid page cursor.',
}

export type MessageKey = keyof typeof en
type Vars = Record<string, string | number>

const vi: Record<MessageKey, string> = {
  'common.skipToContent': 'Chuyển đến nội dung',
  'common.loading': 'Đang tải',
  'common.allIdeas': 'Tất cả ý tưởng',
  'common.ideas': 'Ý tưởng',
  'common.roadmap': 'Lộ trình',
  'common.signIn': 'Đăng nhập',
  'common.signOut': 'Đăng xuất',
  'common.saveChanges': 'Lưu thay đổi',
  'common.settings': 'Cài đặt',
  'common.edit': 'Sửa',
  'common.delete': 'Xoá',
  'common.save': 'Lưu',

  'status.open': 'Đang mở',
  'status.planned': 'Đã lên kế hoạch',
  'status.in_progress': 'Đang thực hiện',
  'status.done': 'Hoàn thành',
  'status.declined': 'Từ chối',

  'notFound.pageTitle': 'Không tìm thấy trang',
  'notFound.title': 'Chúng tôi không tìm thấy trang đó.',
  'notFound.body': 'Có thể trang đã được di chuyển hoặc bị xoá.',
  'notFound.back': 'Về tất cả ý tưởng',

  'errorBoundary.title': 'Đã có lỗi xảy ra.',
  'errorBoundary.retry': 'Thử lại',
  'errorBoundary.pageTitleNotFound': 'Không tìm thấy ý tưởng',
  'errorBoundary.pageTitleError': 'Đã có lỗi xảy ra',

  'header.mainNav': 'Chính',
  'header.settingsFor': 'Cài đặt của bạn — {email}',
  'header.themeLight': 'Chuyển sang giao diện sáng',
  'header.themeDark': 'Chuyển sang giao diện tối',

  'board.pageTitle': 'Ý tưởng',
  'board.heroTitle': 'Tiếp theo chúng ta nên xây dựng gì?',
  'board.heroLead': 'Chia sẻ ý tưởng hoặc bình chọn cho điều bạn quan tâm. Chúng tôi đọc tất cả.',
  'board.shareIdea': 'Chia sẻ ý tưởng',
  'board.sortGroup': 'Sắp xếp ý tưởng',
  'board.top': 'Nổi bật',
  'board.new': 'Mới nhất',
  'board.searchLabel': 'Tìm ý tưởng',
  'board.searchPlaceholder': 'Tìm ý tưởng…',
  'board.clearSearch': 'Xoá tìm kiếm',
  'board.filterStatus': 'Lọc theo trạng thái',
  'board.all': 'Tất cả',
  'board.noMatchTitle': 'Không có ý tưởng phù hợp.',
  'board.noMatchBody': 'Hãy thử từ khoá khác hoặc chia sẻ ý tưởng mới.',
  'board.clearFilters': 'Xoá bộ lọc',
  'board.emptyTitle': 'Chưa có ý tưởng nào.',
  'board.emptyBody': 'Hãy là người đầu tiên chia sẻ điều chúng ta nên xây dựng.',
  'board.loadMoreError': 'Không tải thêm được ý tưởng.',
  'board.loadMore': 'Tải thêm',

  'time.justNow': 'vừa xong',
  'time.minutes': '{n} phút trước',
  'time.hours': '{n} giờ trước',
  'time.days': '{n} ngày trước',

  'vote.closed': 'Đã đóng',
  'vote.voted': 'Đã bình chọn',
  'vote.vote': 'Bình chọn',
  'vote.titleClosed': 'Ý tưởng này đã đóng bình chọn',
  'vote.titleRemove': 'Nhấn để bỏ bình chọn',
  'vote.titleAdd': 'Bình chọn cho ý tưởng này',
  'vote.labelClosed': '{title}: đã đóng bình chọn, {n} bình chọn',
  'vote.labelAdd': 'Bình chọn cho {title} ({n})',
  'vote.labelRemove': 'Bỏ bình chọn cho {title} ({n})',

  'comments.one': '{n} bình luận',
  'comments.other': '{n} bình luận',
  'ideas.one': '{n} ý tưởng',
  'ideas.other': '{n} ý tưởng',
  'comment.deleteAria': 'Xoá bình luận',
  'comment.confirm': 'Xoá bình luận này?',
  'comment.confirmGroup': 'Xác nhận xoá',
  'comment.delete': 'Xoá',
  'comment.cancel': 'Huỷ',
  'comment.yesDelete': 'Xoá',
  'toast.dismiss': 'Đóng thông báo',

  'new.pageTitle': 'Chia sẻ ý tưởng',
  'new.lead': 'Cảm ơn bạn! Chúng tôi đọc mọi ý tưởng.',
  'new.titleLabel': 'Tiêu đề',
  'new.titlePlaceholder': 'Tóm tắt ngắn gọn, rõ ràng',
  'new.titleHint': 'ví dụ: Xuất báo cáo ra Excel',
  'new.titleMin': 'Ít nhất 5 ký tự.',
  'new.similarAria': 'Ý tưởng tương tự đã được đăng',
  'new.similarNote': 'Đã có ý tưởng tương tự — bạn muốn bình chọn cho ý tưởng đó thay vì đăng mới?',
  'new.bodyLabel': 'Cho chúng tôi biết thêm (không bắt buộc)',
  'new.bodyPlaceholder': 'Bạn đang muốn làm gì và điều này sẽ giúp ích thế nào?',
  'new.submit': 'Đăng ý tưởng',

  'post.deleteConfirm': 'Xoá ý tưởng này? Bình luận và bình chọn cũng sẽ bị xoá.',
  'post.deleted': 'Đã xoá ý tưởng.',
  'post.officialResponse': 'Phản hồi chính thức',
  'post.team': 'nhóm {site}',
  'post.discussion': 'Thảo luận',
  'post.noComments': 'Chưa có bình luận nào. Hãy chia sẻ suy nghĩ của bạn bên dưới.',
  'post.closedNote': 'Ý tưởng này đã đóng nên không thể bình luận mới.',
  'post.signInPrefix': 'Đăng nhập',
  'post.signInSuffix': ' để bình luận.',
  'post.commentsAria': 'Bình luận',
  'post.commentPlaceholder': 'Viết bình luận…',
  'post.commentLabel': 'Bình luận của bạn',
  'post.sendHint': 'để gửi',
  'post.commentSubmit': 'Bình luận',
  'post.detailsLabel': 'Chi tiết',
  'post.saved': 'Đã lưu.',

  'admin.box': 'Điều khiển của nhóm — trạng thái và phản hồi chính thức',
  'admin.statusLabel': 'Trạng thái (thay đổi sẽ gửi email cho tác giả và người bình chọn)',
  'admin.responseLabel': 'Phản hồi chính thức (không bắt buộc)',
  'admin.responsePlaceholder': 'Chia sẻ thông tin với mọi người theo dõi ý tưởng này…',
  'admin.saveStatus': 'Lưu trạng thái',
  'admin.updated': 'Đã cập nhật trạng thái.',

  'roadmap.lead': 'Những gì đã lên kế hoạch, đang thực hiện và vừa hoàn thành.',
  'roadmap.nothing': 'Hiện chưa có gì ở đây.',
  'roadmap.move': 'Chuyển',
  'roadmap.responseLabel': 'Phản hồi chính thức (không bắt buộc)',
  'roadmap.responsePlaceholder': 'Thêm nội dung cho email…',
  'roadmap.moveTo': 'Chuyển sang',
  'roadmap.moveNote': 'Gửi email cho tác giả và tất cả người đã bình chọn.',
  'roadmap.moved': 'Đã chuyển sang {status}.',
  'roadmap.loadError': 'Không tải được ý tưởng.',

  'settings.pageTitle': 'Cài đặt',
  'settings.lead': 'Quản lý hồ sơ, thông báo, giao diện và hoạt động của bạn.',
  'settings.displayName': 'Tên hiển thị',
  'settings.namePlaceholder': 'ví dụ: Lan',
  'settings.nameHint': 'Hiển thị cạnh ý tưởng và bình luận của bạn.',
  'settings.anonymous': 'Ẩn danh',
  'settings.admin': 'Quản trị',
  'settings.notifications': 'Thông báo',
  'settings.notifyLabel': 'Gửi email cho tôi khi ý tưởng tôi theo dõi đổi trạng thái',
  'settings.notifyHint': 'Gửi tới {email}. Bạn có thể tắt tại đây hoặc qua liên kết trong mỗi email.',
  'settings.saved': 'Đã lưu cài đặt.',
  'settings.appearance': 'Giao diện',
  'settings.appearanceHint': 'Chọn cách {site} hiển thị trên thiết bị này.',
  'settings.theme': 'Chủ đề',
  'settings.themeSystem': 'Hệ thống',
  'settings.themeLight': 'Sáng',
  'settings.themeDark': 'Tối',
  'settings.language': 'Ngôn ngữ',
  'settings.languageHint': 'Chọn ngôn ngữ cho giao diện.',
  'settings.activity': 'Hoạt động của bạn',
  'settings.activityHint': 'Ý tưởng bạn đã chia sẻ và những ý tưởng bạn theo dõi bằng cách bình chọn.',
  'settings.activityTabs': 'Danh sách hoạt động',
  'settings.yourIdeas': 'Ý tưởng của bạn',
  'settings.voted': 'Đã bình chọn',
  'settings.noSubmitted': 'Bạn chưa chia sẻ ý tưởng nào.',
  'settings.noVoted': 'Bạn chưa bình chọn ý tưởng nào.',
  'settings.browseIdeas': 'Xem ý tưởng',
  'settings.showingLatest': 'Chỉ hiển thị {n} mục mới nhất.',
  'settings.loadingActivity': 'Đang tải hoạt động',

  'signin.intentIdea': 'Đăng nhập để chia sẻ ý tưởng',
  'signin.intentVote': 'Đăng nhập để bình chọn',
  'signin.intentComment': 'Đăng nhập để bình luận',
  'signin.intentDefault': 'Đăng nhập',
  'signin.lead': 'Không cần mật khẩu — chúng tôi sẽ gửi liên kết đăng nhập qua email.',
  'signin.expired': 'Liên kết đăng nhập đã được dùng hoặc đã hết hạn. Hãy yêu cầu liên kết mới bên dưới.',
  'signin.emailLabel': 'Địa chỉ email',
  'signin.emailPlaceholder': 'you@example.com',
  'signin.submit': 'Gửi liên kết đăng nhập qua email',

  'check.pageTitle': 'Kiểm tra hộp thư',
  'check.leadPrefix': 'Chúng tôi đã gửi liên kết đăng nhập tới',
  'check.yourEmail': 'email của bạn',
  'check.leadSuffix': '. Nhấn vào liên kết là bạn đã đăng nhập.',
  'check.note': 'Liên kết hết hạn sau 15 phút. Nếu không thấy, hãy kiểm tra thư mục thư rác.',
  'check.otherEmail': 'Dùng email khác',

  'welcome.pageTitle': 'Tên của bạn',
  'welcome.title': 'Chúng tôi nên gọi bạn là gì?',
  'welcome.lead': 'Tên này hiển thị cạnh ý tưởng và bình luận của bạn. Hoàn toàn không bắt buộc.',
  'welcome.nameLabel': 'Tên của bạn (không bắt buộc)',
  'welcome.skip': 'Bỏ qua',
  'welcome.continue': 'Tiếp tục',

  'unsub.pageTitleOk': 'Đã huỷ đăng ký',
  'unsub.pageTitleInvalid': 'Liên kết hết hạn',
  'unsub.okTitle': 'Bạn đã huỷ đăng ký.',
  'unsub.okBody':
    'Không còn email cập nhật cho những ý tưởng bạn đã bình chọn. Bạn có thể bật lại trong phần cài đặt.',
  'unsub.badTitle': 'Liên kết huỷ đăng ký này không hợp lệ.',
  'unsub.badBody': 'Hãy đăng nhập và thay đổi tuỳ chọn email trong phần cài đặt.',
  'unsub.action': 'Cài đặt email',

  'error.network': 'Không kết nối được máy chủ. Hãy kiểm tra đường truyền và thử lại.',
  'error.unknown': 'Đã có lỗi xảy ra. Vui lòng thử lại.',
  'error.unauthorized': 'Vui lòng đăng nhập trước.',
  'error.forbidden': 'Bạn không thể thực hiện thao tác này.',
  'error.not_found': 'Không tìm thấy.',
  'error.post_not_found': 'Chúng tôi không tìm thấy ý tưởng đó.',
  'error.comment_not_found': 'Chúng tôi không tìm thấy bình luận đó.',
  'error.post_closed': 'Ý tưởng này đã đóng nên không thể bình chọn hay bình luận.',
  'error.post_not_editable': 'Chỉ tác giả mới có thể sửa ý tưởng khi ý tưởng còn mở.',
  'error.invalid_link': 'Liên kết đăng nhập không hợp lệ hoặc đã hết hạn. Vui lòng yêu cầu liên kết mới.',
  'error.invalid_unsubscribe': 'Liên kết huỷ đăng ký không hợp lệ.',
  'error.too_many_posts': 'Bạn đã chia sẻ khá nhiều ý tưởng gần đây. Vui lòng thử lại sau.',
  'error.invalid_json': 'Nội dung yêu cầu không hợp lệ.',
  'error.internal': 'Đã có lỗi từ phía chúng tôi. Vui lòng thử lại.',
  'error.rate_limited': 'Quá nhiều yêu cầu. Vui lòng đợi một lát rồi thử lại.',
  'error.unhealthy': 'Cơ sở dữ liệu không khả dụng.',
  'error.unsupported_media_type': 'Yêu cầu phải được gửi dưới dạng application/json.',
  'error.invalid_email': 'Vui lòng nhập địa chỉ email hợp lệ.',
  'error.invalid_name': 'Tên tối đa 50 ký tự.',
  'error.invalid_comment': 'Bình luận phải từ 1 đến 2000 ký tự.',
  'error.invalid_title': 'Tiêu đề ý tưởng phải từ 5 đến 120 ký tự.',
  'error.invalid_body': 'Mô tả tối đa 5000 ký tự.',
  'error.invalid_response': 'Phản hồi tối đa 5000 ký tự.',
  'error.invalid_status': 'Trạng thái không hợp lệ.',
  'error.invalid_lang': 'Ngôn ngữ không hợp lệ.',
  'error.invalid_cursor': 'Con trỏ trang không hợp lệ.',
}

const dicts: Record<Lang, Record<MessageKey, string>> = { en, vi }
const STORAGE_KEY = 'lang'
const listeners = new Set<() => void>()

function detectLang(): Lang {
  try {
    const stored = localStorage.getItem(STORAGE_KEY)
    if (stored === 'en' || stored === 'vi') return stored
  } catch {
    // ignore storage errors in restricted browsing modes
  }
  if (typeof navigator !== 'undefined' && navigator.language?.toLowerCase().startsWith('vi')) return 'vi'
  return 'en'
}

let lang: Lang = detectLang()

function translate(l: Lang, key: MessageKey, vars?: Vars): string {
  let s = dicts[l][key] ?? en[key]
  if (vars) for (const [k, v] of Object.entries(vars)) s = s.replaceAll(`{${k}}`, String(v))
  return s
}

/** Translate a key in the current language. Non-component code can call this directly. */
export function t(key: MessageKey, vars?: Vars): string {
  return translate(lang, key, vars)
}

export function getLang(): Lang {
  return lang
}

export function setLang(next: Lang) {
  lang = next
  if (typeof document !== 'undefined') document.documentElement.lang = next
  try {
    localStorage.setItem(STORAGE_KEY, next)
  } catch {
    // ignore storage errors in restricted browsing modes
  }
  listeners.forEach((fn) => fn())
}

if (typeof document !== 'undefined') document.documentElement.lang = lang

/** The current language, re-rendering the caller when it changes. */
export function useLang(): Lang {
  const [current, setCurrent] = useState(lang)
  useEffect(() => {
    const sync = () => setCurrent(lang)
    listeners.add(sync)
    return () => {
      listeners.delete(sync)
    }
  }, [])
  return current
}

/** `t` bound to the current language; components use this so they re-render on a switch. */
export function useT() {
  const current = useLang()
  return useCallback((key: MessageKey, vars?: Vars) => translate(current, key, vars), [current])
}

/** Localized text for an API error code, falling back to the server's message. */
export function errorText(code: string, fallback?: string): string {
  const key = `error.${code}` as MessageKey
  if (key in en) return t(key)
  return fallback || t('error.unknown')
}
