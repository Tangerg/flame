#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

static WKWebView *findWebView(NSView *view) {
	if ([view isKindOfClass:[WKWebView class]]) return (WKWebView *)view;
	for (NSView *subview in view.subviews) {
		WKWebView *found = findWebView(subview);
		if (found != nil) return found;
	}
	return nil;
}

static WKWebView *windowWebView(void *windowHandle) {
	NSWindow *window = (__bridge NSWindow *)windowHandle;
	if (window == nil || window.contentView == nil) return nil;
	return findWebView(window.contentView);
}
