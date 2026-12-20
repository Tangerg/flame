#include "webview_darwin.h"
#include "preview_darwin.h"

static BOOL webAddress(NSURL *url) {
    NSString *scheme = url.scheme.lowercaseString;
    return ([scheme isEqual:@"https"] || [scheme isEqual:@"http"]) &&
        url.host.length && !url.user && !url.password && url.absoluteString.length <= 8192;
}

static NSString *shortText(NSString *text, NSUInteger length) {
    if (!text) return @"";
    if (text.length <= length) return text;
    if (CFStringIsSurrogateHighCharacter([text characterAtIndex:length - 1])) length--;
    return [text substringToIndex:length];
}

static NSArray<NSString *> *observedProperties(void) {
    return @[@"URL", @"title", @"loading", @"canGoBack", @"canGoForward"];
}

@interface FlamePreview : WKWebView <WKNavigationDelegate, WKUIDelegate>
@property(copy) NSString *eventName;
@property NSUInteger document;
@end

@implementation FlamePreview

- (void)publish:(NSDictionary *)change {
    WKWebView *host = (WKWebView *)self.superview;
    if (!host) return;
    NSMutableDictionary *state = [@{
        @"id": self.identifier,
        @"url": webAddress(self.URL) ? self.URL.absoluteString : @"",
        @"title": shortText(self.title, 1024),
        @"loading": @(self.loading),
        @"back": @(self.canGoBack),
        @"forward": @(self.canGoForward)
    } mutableCopy];
    [state addEntriesFromDictionary:change];
    // The preview has no script handler. Pass page data as structured arguments
    // only to the workbench, never as source or to the loaded site.
    [host callAsyncJavaScript:@"window.dispatchEvent(new CustomEvent(name, {detail: state}))"
                    arguments:@{@"name": self.eventName, @"state": state}
                      inFrame:nil inContentWorld:WKContentWorld.pageWorld
            completionHandler:nil];
}

- (void)observeValueForKeyPath:(NSString *)keyPath ofObject:(id)object
                       change:(NSDictionary *)change context:(void *)context {
    if (context != (__bridge void *)self) {
        [super observeValueForKeyPath:keyPath ofObject:object change:change context:context];
        return;
    }
    // Same-document navigation can change the source of a pending capture without a commit.
    if ([keyPath isEqualToString:@"URL"]) self.document++;
    [self publish:@{}];
}

- (void)webView:(WKWebView *)view decidePolicyForNavigationAction:(WKNavigationAction *)action
                 decisionHandler:(void (^)(WKNavigationActionPolicy))decision {
    BOOL allow = action.targetFrame && !action.shouldPerformDownload && webAddress(action.request.URL);
    decision(allow ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
    if (!allow && (!action.targetFrame || action.targetFrame.mainFrame)) {
        [self publish:@{@"error": @"only HTTP and HTTPS pages in this view are allowed"}];
    }
}

- (void)webView:(WKWebView *)view decidePolicyForNavigationResponse:(WKNavigationResponse *)response
                 decisionHandler:(void (^)(WKNavigationResponsePolicy))decision {
    NSHTTPURLResponse *http = (NSHTTPURLResponse *)response.response;
    NSString *disposition = [http isKindOfClass:NSHTTPURLResponse.class]
        ? [http valueForHTTPHeaderField:@"Content-Disposition"] : nil;
    BOOL allow = response.canShowMIMEType && webAddress(response.response.URL) &&
        ![disposition.lowercaseString hasPrefix:@"attachment"];
    decision(allow ? WKNavigationResponsePolicyAllow : WKNavigationResponsePolicyCancel);
    if (!allow && response.forMainFrame) [self publish:@{@"error": @"the preview cannot open this response"}];
}

- (void)webView:(WKWebView *)view requestMediaCapturePermissionForOrigin:(WKSecurityOrigin *)origin
                initiatedByFrame:(WKFrameInfo *)frame type:(WKMediaCaptureType)type
                decisionHandler:(void (^)(WKPermissionDecision))decision {
    decision(WKPermissionDecisionDeny);
}

- (void)webView:(WKWebView *)view didCommitNavigation:(WKNavigation *)navigation {
    self.document++;
    [self publish:@{@"error": @""}];
}

- (void)webView:(WKWebView *)view didFinishNavigation:(WKNavigation *)navigation {
    [self publish:@{}];
}

- (void)webView:(WKWebView *)view didFailNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    if (![error.domain isEqual:NSURLErrorDomain] || error.code != NSURLErrorCancelled)
        [self publish:@{@"error": error.localizedDescription}];
}

- (void)webView:(WKWebView *)view didFailProvisionalNavigation:(WKNavigation *)navigation withError:(NSError *)error {
    [self webView:view didFailNavigation:navigation withError:error];
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)view {
    self.document++;
    [self publish:@{@"error": @"web content process ended, reload the page"}];
}

- (BOOL)performKeyEquivalent:(NSEvent *)event {
    if ((event.modifierFlags & NSEventModifierFlagCommand) && [event.charactersIgnoringModifiers isEqual:@"l"]) {
        [self.window makeFirstResponder:self.superview];
        [self publish:@{@"focusAddress": @YES}];
        return YES;
    }
    return [super performKeyEquivalent:event];
}

- (void)captureSelection {
    NSUInteger document = self.document;
    [self evaluateJavaScript:@"String(getSelection() || '').slice(0, 12000)" inFrame:nil
              inContentWorld:WKContentWorld.defaultClientWorld completionHandler:^(id result, NSError *error) {
        if (document != self.document || !self.superview) return;
        if (error || ![result isKindOfClass:NSString.class])
            [self publish:@{@"error": @"could not read this selection"}];
        else [self publish:@{@"selection": result}];
    }];
}

- (void)captureViewport {
    NSUInteger document = self.document;
    WKSnapshotConfiguration *config = [WKSnapshotConfiguration new];
    config.snapshotWidth = @(MIN(NSWidth(self.bounds), 1280));
    [self takeSnapshotWithConfiguration:config completionHandler:^(NSImage *image, NSError *error) {
        if (document != self.document || !self.superview) return;
        CGImageRef pixels = [image CGImageForProposedRect:NULL context:nil hints:nil];
        NSData *bytes = nil;
        if (pixels && !error) {
            NSBitmapImageRep *bitmap = [[NSBitmapImageRep alloc] initWithCGImage:pixels];
            bytes = [bitmap representationUsingType:NSBitmapImageFileTypeJPEG
                                        properties:@{NSImageCompressionFactor: @0.9}];
        }
        if (!bytes.length || bytes.length > 4 * 1024 * 1024)
            [self publish:@{@"error": @"could not capture this viewport"}];
        else [self publish:@{@"screenshot": [bytes base64EncodedStringWithOptions:0]}];
    }];
}

- (void)place:(NSRect)rect {
    WKWebView *host = (WKWebView *)self.superview;
    CGFloat scale = host.pageZoom;
    rect = NSMakeRect(rect.origin.x * scale, rect.origin.y * scale, rect.size.width * scale, rect.size.height * scale);
    if (!host.isFlipped) rect.origin.y = NSHeight(host.bounds) - NSMaxY(rect);
    if (NSIsEmptyRect(rect) || !NSContainsRect(host.bounds, rect)) {
        NSResponder *focused = self.window.firstResponder;
        if ([focused isKindOfClass:NSView.class] && [(NSView *)focused isDescendantOf:self])
            [self.window makeFirstResponder:host];
        self.hidden = YES;
        return;
    }
    self.frame = [host backingAlignedRect:rect options:NSAlignAllEdgesInward];
    self.hidden = NO;
}

- (void)discard {
    [self place:NSZeroRect];
    [self stopLoading];
    self.navigationDelegate = nil;
    self.UIDelegate = nil;
    for (NSString *property in observedProperties()) {
        [self removeObserver:self forKeyPath:property context:(__bridge void *)self];
    }
    [self removeFromSuperview];
}

- (BOOL)apply:(NSString *)action value:(NSString *)value rect:(NSRect)rect {
    if ([action isEqual:@"place"]) [self place:rect];
    else if ([action isEqual:@"close"]) [self discard];
    else if ([action isEqual:@"navigate"]) {
        NSURL *address = [NSURL URLWithString:value];
        if (!webAddress(address)) return NO;
        [self loadRequest:[NSURLRequest requestWithURL:address]];
    } else if ([action isEqual:@"back"]) [self goBack];
    else if ([action isEqual:@"forward"]) [self goForward];
    else if ([action isEqual:@"reload"]) [self reload];
    else if ([action isEqual:@"stop"]) [self stopLoading];
    else if ([action isEqual:@"selection"]) [self captureSelection];
    else if ([action isEqual:@"screenshot"]) [self captureViewport];
    else if ([action isEqual:@"find"]) {
        NSUInteger document = self.document;
        [self findString:value withConfiguration:[WKFindConfiguration new] completionHandler:^(WKFindResult *result) {
            if (document == self.document) [self publish:@{@"found": @(result.matchFound)}];
        }];
    } else return NO;
    return YES;
}
@end

static FlamePreviewResult updatePreview(WKWebView *host, NSString *key, NSString *action, NSString *value, NSRect rect) {
    if (!host) return FlamePreviewUnavailable;
    for (NSView *child in [host.subviews copy]) {
        if (![child isKindOfClass:FlamePreview.class]) continue;
        FlamePreview *preview = (FlamePreview *)child;
        if ([action isEqual:@"discard"]) [preview discard];
        else if ([preview.identifier isEqual:key])
            return [preview apply:action value:value rect:rect] ? FlamePreviewOK : FlamePreviewDenied;
    }
    if (![action isEqual:@"open"])
        return [action isEqual:@"discard"] ? FlamePreviewOK : FlamePreviewMissing;

    // An independent configuration excludes Wails scripts, URL scheme handlers,
    // cookies, and the persistent storage of both the host and other previews.
    WKWebViewConfiguration *config = [WKWebViewConfiguration new];
    config.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore;
    config.preferences.javaScriptCanOpenWindowsAutomatically = NO;
    FlamePreview *preview = [[FlamePreview alloc] initWithFrame:NSZeroRect configuration:config];
    if (!preview) return FlamePreviewUnavailable;
    preview.identifier = key;
    preview.eventName = value;
    preview.hidden = YES;
    preview.navigationDelegate = preview;
    preview.UIDelegate = preview;
    preview.allowsBackForwardNavigationGestures = YES;
    [host addSubview:preview];
    for (NSString *property in observedProperties()) {
        [preview addObserver:preview forKeyPath:property options:0 context:(__bridge void *)preview];
    }
    return FlamePreviewOK;
}

FlamePreviewResult flamePreview(void *window, const char *key, const char *action, const char *value,
                  double x, double y, double width, double height) {
    __block FlamePreviewResult result = FlamePreviewUnavailable;
    void (^apply)(void) = ^{
        @autoreleasepool {
            result = updatePreview(windowWebView(window), @(key), @(action), @(value), NSMakeRect(x,y,width,height));
        }
    };
    if (NSThread.isMainThread) apply();
    else dispatch_sync(dispatch_get_main_queue(), apply);
    return result;
}
