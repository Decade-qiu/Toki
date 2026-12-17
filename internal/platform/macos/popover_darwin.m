// menubar_popover_darwin.m implements the native macOS popover.
//
// Architecture mirrors the public AppKit + WebKit pattern any tutorial
// covers: an NSPanel hosting a WKWebView pointed at the loopback popover
// server, anchored against the real NSStatusItem button frame. We never
// copy OnWatch's GPL source — this file is written from scratch against
// the public AppKit / WebKit APIs.
//
// Key decisions:
//   * Anchor to our retained standard NSStatusItem button so the popover
//     lines up with the icon on the clicked display. Fall back to the recent
//     click point when macOS publishes a replica on another display.
//   * Outside-click dismissal goes through three signals: a global mouse
//     monitor (clicks in other apps), a local mouse monitor (clicks
//     inside our process, e.g. another Decade window), and an
//     NSApplicationDidResignActiveNotification observer (Cmd-Tab away).
//     The "is the click inside us?" check intentionally treats the
//     status item button frame as part of the popover, so the second
//     click on the icon doesn't race the status-button toggle and immediately
//     reopen / reclose the panel.
//   * WKNavigationDelegate only allows the exact popover origin inside
//     WKWebView. Other loopback URLs are rejected and external URLs route to
//     NSWorkspace, so the process-scoped cookie never leaves the popover
//     server origin. The same external routing covers target=_blank popups
//     via createWebViewWithConfiguration.
//   * WKScriptMessageHandler exposes two channels for the embedded HTML:
//     `decadeResize` (clamped to the current screen) and `decadeAction`
//     (close, screenshot capture).
//
// Auth model: the Go side passes a process-scoped cookie via
// decadePopoverConfigure, and we set it on the in-memory WKHTTPCookieStore
// before triggering the first load. No token ever appears in the URL bar.

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <Carbon/Carbon.h>
#import "popover_darwin.h"
#import "gemini_darwin.h"
#import "statusitem_darwin.h"

extern void decadePopoverNavigationDidFinish(void);
extern void decadePopoverDidPaintFirstFrame(void);

static NSString * const DecadeSurfaceModePopover = @"popover";
static NSString * const DecadeSurfaceModeDesktopFloating = @"desktop_floating";
static NSString * const DecadeFloatingFrameDefaultsKey = @"DecadeMenubarFloatingFrame";
static NSString * const DecadePopoverHeightDefaultsKey = @"DecadeMenubarPopoverHeight";
static const OSType DecadeHotKeySignature = 'Dcde';
static const UInt32 DecadeHotKeyPrimaryID = 1;
static const UInt32 DecadeHotKeySecondaryID = 2;
static const UInt32 DecadeHotKeyValidationID = 3;
static const NSTimeInterval DecadePopoverRevealAnimationDuration = 0.06;
static const CGFloat DecadePopoverWidth = 372.0;
static const CGFloat DecadePopoverDefaultHeight = 600.0;
static const CGFloat DecadePopoverMinimumUserHeight = 420.0;

typedef NS_ENUM(NSInteger, DecadePopoverOpeningSource) {
    DecadePopoverOpeningSourceNone = 0,
    DecadePopoverOpeningSourceStatusButton,
    DecadePopoverOpeningSourceStatusFallback,
    DecadePopoverOpeningSourceHotKey,
};

typedef NS_ENUM(NSInteger, DecadePopoverActivationPhase) {
    DecadePopoverActivationPhaseHidden = 0,
    DecadePopoverActivationPhaseOpening,
    DecadePopoverActivationPhaseVisibleInactive,
    DecadePopoverActivationPhaseVisibleActive,
};

static void DecadeDispatchOnMain(dispatch_block_t block) {
    if (block == nil) return;
    if ([NSThread isMainThread]) {
        block();
        return;
    }
    dispatch_async(dispatch_get_main_queue(), block);
}

static void DecadeDispatchOnMainSync(dispatch_block_t block) {
    if (block == nil) return;
    if ([NSThread isMainThread]) {
        block();
        return;
    }
    dispatch_sync(dispatch_get_main_queue(), block);
}

// Borderless non-activating panels are not key-eligible by default. We need
// keyboard input to reach the settings drawer so we override the standard
// "no" answers. Pairing this with becomesKeyOnlyIfNeeded keeps the panel
// from stealing focus until an interactive control actually demands it.
@interface DecadePopoverPanel : NSPanel
@end

@implementation DecadePopoverPanel
- (BOOL)canBecomeKeyWindow { return YES; }
- (BOOL)canBecomeMainWindow { return NO; }
- (BOOL)acceptsFirstMouse:(NSEvent *)event { return YES; }
@end

@interface DecadeMenubarPopover : NSObject <WKNavigationDelegate, WKUIDelegate, WKScriptMessageHandler, NSWindowDelegate>
@property (nonatomic, strong) DecadePopoverPanel *panel;
@property (nonatomic, strong) NSView *panelShellView;
@property (nonatomic, strong) NSView *panelPlaceholderView;
@property (nonatomic, strong) WKWebView *webView;
@property (nonatomic, strong) DecadePopoverPanel *floatingPanel;
@property (nonatomic, strong) WKWebView *floatingWebView;
@property (nonatomic, copy)   NSString *cookieName;
@property (nonatomic, copy)   NSString *cookieValue;
@property (nonatomic, copy)   NSString *pendingURL;
@property (nonatomic, copy)   NSString *loadedURL;
@property (nonatomic, copy)   NSString *floatingLoadedURL;
@property (nonatomic, copy)   NSString *lastPopoverURL;
@property (nonatomic, strong) WKNavigation *popoverNavigation;
@property (nonatomic, strong) WKNavigation *floatingNavigation;
@property (nonatomic, copy)   NSString *popoverOrigin;
@property (nonatomic, copy)   NSString *statusClickFallbackURL;
@property (nonatomic, copy)   NSString *surfaceMode;
@property (nonatomic, assign) BOOL cookieReady;
@property (nonatomic, assign) BOOL popoverContentReady;
@property (nonatomic, assign) NSUInteger popoverPresentationGeneration;
@property (nonatomic, assign) NSUInteger popoverPendingShownGeneration;
@property (nonatomic, assign) NSUInteger popoverDispatchedShownGeneration;
@property (nonatomic, assign) NSUInteger popoverDispatchingShownGeneration;
@property (nonatomic, assign) NSInteger popoverShownDispatchAttempts;
@property (nonatomic, assign) BOOL hasLastStatusClickPoint;
@property (nonatomic, assign) BOOL popoverHasUserHeight;
@property (nonatomic, assign) BOOL popoverLiveResizeInProgress;
@property (nonatomic, assign) CGFloat width;
@property (nonatomic, assign) CGFloat height;
@property (nonatomic, assign) NSPoint lastStatusClickPoint;
@property (nonatomic, assign) NSTimeInterval lastStatusClickAt;
@property (nonatomic, assign) NSInteger lastStatusToggleEventNumber;
@property (nonatomic, assign) NSTimeInterval lastStatusToggleEventTimestamp;
@property (nonatomic, assign) BOOL hasLastStatusToggleEvent;
@property (nonatomic, assign) DecadePopoverOpeningSource statusOpeningSource;
@property (nonatomic, assign) DecadePopoverActivationPhase popoverActivationPhase;
@property (nonatomic, assign) NSUInteger popoverActivationGeneration;
@property (nonatomic, assign) pid_t openingFrontmostApplicationPID;
@property (nonatomic, assign) BOOL openingFrontmostActivationPending;
@property (nonatomic, assign) BOOL screenshotInProgress;
@property (nonatomic, assign) NSInteger screenshotRequestSeq;
@property (nonatomic, assign) NSInteger webContentRecoveryAttempts;
@property (nonatomic, assign) BOOL webContentRecoveryScheduled;
@property (nonatomic, assign) NSInteger floatingWebContentRecoveryAttempts;
@property (nonatomic, assign) BOOL floatingWebContentRecoveryScheduled;
@property (nonatomic, strong) id globalMonitor;
@property (nonatomic, strong) id localMonitor;
@property (nonatomic, strong) id statusClickFallbackMonitor;
@property (nonatomic, strong) id applicationActivationObserver;
@property (nonatomic, strong) id deactivationObserver;
@property (nonatomic, strong) id workspaceActivationObserver;
@property (nonatomic, strong) id systemAppearanceObserver;
@property (nonatomic, strong) id workspaceWakeObserver;
@property (nonatomic, assign) EventHotKeyRef hotKeyRef;
@property (nonatomic, copy)   NSString *hotKeyURL;
@property (nonatomic, assign) BOOL hotKeyHandlerInstalled;
@property (nonatomic, assign) UInt32 hotKeyCode;
@property (nonatomic, assign) UInt32 hotKeyModifiers;
@property (nonatomic, assign) UInt32 hotKeyIdentifier;
@property (nonatomic, copy)   NSString *lastProxyTheme;
@property (nonatomic, copy)   NSString *lastProxyVisualTheme;
@property (nonatomic, copy)   NSString *lastProxyLanguage;
+ (instancetype)shared;
- (void)assignShownGenerationForPopoverSurface;
- (void)beginStatusOpeningTransitionForEvent:(NSEvent *)event
                                      source:(DecadePopoverOpeningSource)source;
- (void)markPopoverVisibleActive;
- (void)completeStatusOpeningTransition;
- (BOOL)consumeStatusOpeningDeactivation;
- (void)clearStatusOpeningTransition;
- (void)startApplicationActivationMonitoring;
- (void)stopMouseCloseMonitoring;
- (BOOL)isManagedWebView:(WKWebView *)webView;
- (void)prepareWebViewForLoad:(WKWebView *)webView;
- (void)revealReadyWebView:(WKWebView *)webView;
- (WKWebView *)webViewForUserContentController:(WKUserContentController *)controller;
- (WKNavigation *)trackedNavigationForWebView:(WKWebView *)webView;
- (void)setTrackedNavigation:(WKNavigation *)navigation forWebView:(WKWebView *)webView;
- (void)clearNavigationStateForWebView:(WKWebView *)webView;
- (void)clearFailedNavigationStateForWebView:(WKWebView *)webView navigation:(WKNavigation *)navigation;
- (void)notifyPopoverShownIfReadyForWebView:(WKWebView *)webView;
- (void)notifyPopoverShownForWebView:(WKWebView *)webView generation:(NSUInteger)generation;
- (void)dismissPopoverFromOutsideSignal;
- (CGFloat)maxAutomaticPopoverHeight;
- (CGFloat)maxUserPopoverHeight;
- (CGFloat)clampedUserPopoverHeight:(CGFloat)height;
- (void)positionPanelAnchored;
- (BOOL)shouldAcceptStatusToggleEvent:(NSEvent *)event;
- (void)showURL:(NSString *)url
     statusEvent:(NSEvent *)event
   openingSource:(DecadePopoverOpeningSource)source;
- (void)configureHotKeyWithURL:(NSString *)url keyCode:(UInt32)keyCode modifiers:(UInt32)modifiers;
- (BOOL)canRegisterHotKeyWithKeyCode:(UInt32)keyCode modifiers:(UInt32)modifiers;
- (OSStatus)handleHotKeyEvent:(EventRef)event;
@end

static OSStatus DecadeHotKeyEventHandler(EventHandlerCallRef nextHandler, EventRef event, void *userData) {
    (void)nextHandler;
    (void)userData;
    return [[DecadeMenubarPopover shared] handleHotKeyEvent:event];
}

@implementation DecadeMenubarPopover

+ (instancetype)shared {
    static DecadeMenubarPopover *instance;
    static dispatch_once_t once;
    dispatch_once(&once, ^{ instance = [[self alloc] init]; });
    return instance;
}

- (instancetype)init {
    self = [super init];
    if (self != nil) {
        [[NSNotificationCenter defaultCenter] addObserver:self selector:@selector(proxyChanged:)
            name:@"DecadeGeminiStatus" object:nil];
        // Keep OnWatch's compact width, but let the height grow after the
        // first snapshot. Decade shows token summary plus provider quotas, so
        // a fixed 600pt panel cuts off the third provider on many Retina
        // displays.
        self.width = DecadePopoverWidth;
        self.height = DecadePopoverDefaultHeight;
        NSNumber *savedHeight = [[NSUserDefaults standardUserDefaults] objectForKey:DecadePopoverHeightDefaultsKey];
        if ([savedHeight respondsToSelector:@selector(doubleValue)]) {
            CGFloat value = [savedHeight doubleValue];
            if (value >= DecadePopoverMinimumUserHeight && value <= 10000.0) {
                self.height = value;
                self.popoverHasUserHeight = YES;
            }
        }
        self.surfaceMode = DecadeSurfaceModePopover;
    }
    return self;
}

- (void)installHotKeyHandlerIfNeeded {
    if (self.hotKeyHandlerInstalled) return;
    EventTypeSpec eventType;
    eventType.eventClass = kEventClassKeyboard;
    eventType.eventKind = kEventHotKeyPressed;
    OSStatus status = InstallApplicationEventHandler(&DecadeHotKeyEventHandler, 1, &eventType, NULL, NULL);
    if (status == noErr) {
        self.hotKeyHandlerInstalled = YES;
    }
}

- (void)unregisterHotKey {
    if (self.hotKeyRef == NULL) return;
    UnregisterEventHotKey(self.hotKeyRef);
    self.hotKeyRef = NULL;
    self.hotKeyCode = 0;
    self.hotKeyModifiers = 0;
    self.hotKeyIdentifier = 0;
}

- (BOOL)canRegisterHotKeyWithKeyCode:(UInt32)keyCode modifiers:(UInt32)modifiers {
    __block BOOL available = NO;
    DecadeDispatchOnMainSync(^{
        if (modifiers == 0) return;
        if (self.hotKeyRef != NULL && self.hotKeyCode == keyCode && self.hotKeyModifiers == modifiers) {
            available = YES;
            return;
        }
        EventHotKeyID hotKeyID;
        hotKeyID.signature = DecadeHotKeySignature;
        hotKeyID.id = DecadeHotKeyValidationID;
        EventHotKeyRef validationRef = NULL;
        OSStatus status = RegisterEventHotKey(keyCode, modifiers, hotKeyID, GetApplicationEventTarget(), 0, &validationRef);
        if (status == noErr) {
            available = YES;
            UnregisterEventHotKey(validationRef);
        }
    });
    return available;
}

- (void)configureHotKeyWithURL:(NSString *)url keyCode:(UInt32)keyCode modifiers:(UInt32)modifiers {
    DecadeDispatchOnMain(^{
        if (url.length == 0 || modifiers == 0) {
            [self unregisterHotKey];
            self.hotKeyURL = nil;
            return;
        }
        if (self.hotKeyRef != NULL && self.hotKeyCode == keyCode && self.hotKeyModifiers == modifiers) {
            self.hotKeyURL = [url copy];
            return;
        }
        [self installHotKeyHandlerIfNeeded];
        if (!self.hotKeyHandlerInstalled) return;
        EventHotKeyID hotKeyID;
        hotKeyID.signature = DecadeHotKeySignature;
        hotKeyID.id = (self.hotKeyIdentifier == DecadeHotKeyPrimaryID)
            ? DecadeHotKeySecondaryID
            : DecadeHotKeyPrimaryID;
        EventHotKeyRef ref = NULL;
        OSStatus status = RegisterEventHotKey(keyCode, modifiers, hotKeyID, GetApplicationEventTarget(), 0, &ref);
        if (status == noErr) {
            EventHotKeyRef previousRef = self.hotKeyRef;
            self.hotKeyRef = ref;
            self.hotKeyURL = [url copy];
            self.hotKeyCode = keyCode;
            self.hotKeyModifiers = modifiers;
            self.hotKeyIdentifier = hotKeyID.id;
            if (previousRef != NULL) {
                UnregisterEventHotKey(previousRef);
            }
        } else {
            NSLog(@"Toki menu bar could not register global shortcut (status=%d)", (int)status);
        }
    });
}

- (OSStatus)handleHotKeyEvent:(EventRef)event {
    EventHotKeyID hotKeyID;
    OSStatus status = GetEventParameter(event, kEventParamDirectObject, typeEventHotKeyID, NULL, sizeof(hotKeyID), NULL, &hotKeyID);
    if (status != noErr) return eventNotHandledErr;
    if (hotKeyID.signature != DecadeHotKeySignature || hotKeyID.id != self.hotKeyIdentifier) return eventNotHandledErr;
    NSString *url = self.hotKeyURL;
    if (url.length == 0) return noErr;
    [self showURL:url
       statusEvent:nil
     openingSource:DecadePopoverOpeningSourceHotKey];
    return noErr;
}

- (void)addSurfaceModeScript:(NSString *)mode toController:(WKUserContentController *)controller {
    NSString *source = [NSString stringWithFormat:
        @"(function(){var r=document.documentElement;if(!r)return;r.dataset.nativeSurfaceMode='%@';r.dataset.surfaceMode='%@';})();",
        mode, mode];
    WKUserScript *script = [[WKUserScript alloc]
        initWithSource:source
        injectionTime:WKUserScriptInjectionTimeAtDocumentStart
        forMainFrameOnly:YES];
    [controller addUserScript:script];
}

- (NSColor *)popoverShellColor {
    return [self systemUsesDarkAppearance]
        ? [NSColor colorWithCalibratedWhite:0.12 alpha:1.0]
        : [NSColor colorWithCalibratedWhite:0.98 alpha:1.0];
}

- (NSView *)placeholderViewWithFrame:(NSRect)frame {
    NSView *placeholder = [[NSView alloc] initWithFrame:frame];
    placeholder.translatesAutoresizingMaskIntoConstraints = YES;
    placeholder.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;

    NSTextField *label = [NSTextField labelWithString:@"Toki"];
    label.alignment = NSTextAlignmentCenter;
    label.font = [NSFont systemFontOfSize:15.0 weight:NSFontWeightSemibold];
    label.textColor = [NSColor secondaryLabelColor];
    label.frame = NSMakeRect(0, floor((NSHeight(frame) - 24.0) / 2.0), NSWidth(frame), 24.0);
    label.autoresizingMask = NSViewWidthSizable | NSViewMinYMargin | NSViewMaxYMargin;
    [placeholder addSubview:label];
    return placeholder;
}

- (void)refreshPopoverShellAppearance {
    if (self.panelShellView.layer != nil) {
        self.panelShellView.layer.backgroundColor = [self popoverShellColor].CGColor;
    }
}

- (BOOL)isReadyWebView:(WKWebView *)webView {
    return webView == self.webView && self.popoverContentReady;
}

- (void)setReady:(BOOL)ready forWebView:(WKWebView *)webView {
    if (webView == self.webView) {
        self.popoverContentReady = ready;
    }
}

- (BOOL)isManagedWebView:(WKWebView *)webView {
    return webView != nil && (webView == self.webView || webView == self.floatingWebView);
}

- (WKWebView *)webViewForUserContentController:(WKUserContentController *)controller {
    if (controller == nil) return nil;
    if (self.webView != nil && self.webView.configuration.userContentController == controller) return self.webView;
    if (self.floatingWebView != nil && self.floatingWebView.configuration.userContentController == controller) return self.floatingWebView;
    return nil;
}

- (void)prepareWebViewForLoad:(WKWebView *)webView {
    if (webView == nil) return;
    [self setReady:NO forWebView:webView];
    webView.alphaValue = 0.0;
    if (webView == self.webView && self.panelPlaceholderView != nil) {
        self.panelPlaceholderView.hidden = NO;
        self.panelPlaceholderView.alphaValue = 1.0;
    }
}

- (void)revealReadyWebView:(WKWebView *)webView {
    if (webView == nil) return;
    [self setReady:YES forWebView:webView];
    if (webView != self.webView || self.panelPlaceholderView == nil) {
        webView.alphaValue = 1.0;
        return;
    }
    if (webView.alphaValue >= 1.0) {
        self.panelPlaceholderView.hidden = YES;
        return;
    }
    [NSAnimationContext runAnimationGroup:^(NSAnimationContext *context) {
        context.duration = DecadePopoverRevealAnimationDuration;
        context.allowsImplicitAnimation = YES;
        webView.animator.alphaValue = 1.0;
        self.panelPlaceholderView.animator.alphaValue = 0.0;
    } completionHandler:^{
        if (![self isManagedWebView:webView] || ![self isReadyWebView:webView]) return;
        webView.alphaValue = 1.0;
        self.panelPlaceholderView.alphaValue = 0.0;
        self.panelPlaceholderView.hidden = YES;
    }];
}

- (void)setupShellIfNeeded {
    if (self.panel != nil) return;

    [self ensureApplicationCanPresentUI];

    NSRect frame = NSMakeRect(0, 0, self.width, self.height);
    NSRect bounds = NSMakeRect(0, 0, self.width, self.height);

    NSView *shell = [[NSView alloc] initWithFrame:bounds];
    shell.translatesAutoresizingMaskIntoConstraints = YES;
    shell.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    shell.wantsLayer = YES;
    shell.layer.backgroundColor = [self popoverShellColor].CGColor;
    shell.layer.cornerRadius = 12.0;
    shell.layer.masksToBounds = YES;
    NSView *placeholder = [self placeholderViewWithFrame:bounds];
    [shell addSubview:placeholder];

    NSWindowStyleMask mask = NSWindowStyleMaskBorderless
        | NSWindowStyleMaskNonactivatingPanel
        | NSWindowStyleMaskResizable;
    DecadePopoverPanel *panel = [[DecadePopoverPanel alloc]
        initWithContentRect:frame
                  styleMask:mask
                    backing:NSBackingStoreBuffered
                      defer:YES];
    panel.floatingPanel = YES;
    panel.becomesKeyOnlyIfNeeded = YES;
    // hidesOnDeactivate must stay NO. A non-activating panel never owns app
    // activation, and YES would race with our explicit deactivation observer
    // below — letting AppKit hide the panel before we capture the dismissal
    // signal we want to act on.
    panel.hidesOnDeactivate = NO;
    panel.releasedWhenClosed = NO;
    panel.opaque = NO;
    panel.backgroundColor = [NSColor clearColor];
    panel.hasShadow = YES;
    panel.level = NSStatusWindowLevel;
    panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces
        | NSWindowCollectionBehaviorFullScreenAuxiliary;
    panel.contentView = shell;
    panel.delegate = self;

    self.panel = panel;
    self.panelShellView = shell;
    self.panelPlaceholderView = placeholder;
    [self installSystemAppearanceObserverIfNeeded];
    [self installWorkspaceWakeObserverIfNeeded];
}

- (void)setupIfNeeded {
    [self setupShellIfNeeded];
    if (self.webView != nil || self.panelShellView == nil) return;

    NSRect frame = self.panelShellView.bounds;

    WKWebViewConfiguration *config = [[WKWebViewConfiguration alloc] init];
    // Use a non-persistent data store so cookies never reach disk.
    config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];

    WKUserContentController *userContent = [[WKUserContentController alloc] init];
    [userContent addScriptMessageHandler:self name:@"decadeResize"];
    [userContent addScriptMessageHandler:self name:@"decadeAction"];
    [self addSurfaceModeScript:DecadeSurfaceModePopover toController:userContent];
    config.userContentController = userContent;

    WKWebView *web = [[WKWebView alloc] initWithFrame:frame configuration:config];
    web.translatesAutoresizingMaskIntoConstraints = YES;
    web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    web.navigationDelegate = self;
    web.UIDelegate = self;
    web.wantsLayer = YES;
    web.alphaValue = 0.0;
    web.layer.backgroundColor = [NSColor clearColor].CGColor;
    web.layer.cornerRadius = 12.0;
    web.layer.masksToBounds = YES;
    web.layer.opaque = NO;
    web.enclosingScrollView.drawsBackground = NO;
    if ([web respondsToSelector:@selector(setValue:forKey:)]) {
        @try {
            [web setValue:@NO forKey:@"drawsBackground"];
        } @catch (__unused NSException *exception) {
            // Older WebKit builds do not expose drawsBackground on WKWebView.
        }
    }

    if (self.panelPlaceholderView != nil) {
        [self.panelShellView addSubview:web positioned:NSWindowBelow relativeTo:self.panelPlaceholderView];
    } else {
        [self.panelShellView addSubview:web];
    }
    self.webView = web;
    self.popoverContentReady = NO;
}

- (void)setupFloatingIfNeeded {
    if (self.floatingPanel != nil) return;

    [self ensureApplicationCanPresentUI];

    NSRect frame = [self clampedFloatingFrame:[self savedFloatingFrame]];

    WKWebViewConfiguration *config = [[WKWebViewConfiguration alloc] init];
    config.websiteDataStore = [WKWebsiteDataStore nonPersistentDataStore];

    WKUserContentController *userContent = [[WKUserContentController alloc] init];
    [userContent addScriptMessageHandler:self name:@"decadeResize"];
    [userContent addScriptMessageHandler:self name:@"decadeAction"];
    [self addSurfaceModeScript:DecadeSurfaceModeDesktopFloating toController:userContent];
    config.userContentController = userContent;

    WKWebView *web = [[WKWebView alloc] initWithFrame:NSMakeRect(0, 0, NSWidth(frame), NSHeight(frame)) configuration:config];
    web.translatesAutoresizingMaskIntoConstraints = YES;
    web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    web.navigationDelegate = self;
    web.UIDelegate = self;
    web.wantsLayer = YES;
    web.layer.backgroundColor = [NSColor clearColor].CGColor;
    web.layer.opaque = NO;
    web.enclosingScrollView.drawsBackground = NO;
    if ([web respondsToSelector:@selector(setValue:forKey:)]) {
        @try {
            [web setValue:@NO forKey:@"drawsBackground"];
        } @catch (__unused NSException *exception) {
            // Older WebKit builds do not expose drawsBackground on WKWebView.
        }
    }

    NSWindowStyleMask mask = NSWindowStyleMaskTitled
        | NSWindowStyleMaskClosable
        | NSWindowStyleMaskResizable
        | NSWindowStyleMaskNonactivatingPanel;
    DecadePopoverPanel *panel = [[DecadePopoverPanel alloc]
        initWithContentRect:frame
                  styleMask:mask
                    backing:NSBackingStoreBuffered
                      defer:YES];
    panel.title = @"Toki";
    panel.floatingPanel = NO;
    panel.becomesKeyOnlyIfNeeded = YES;
    panel.hidesOnDeactivate = NO;
    panel.releasedWhenClosed = NO;
    panel.opaque = NO;
    panel.backgroundColor = [NSColor clearColor];
    panel.hasShadow = YES;
    panel.level = NSNormalWindowLevel;
    panel.collectionBehavior = NSWindowCollectionBehaviorCanJoinAllSpaces
        | NSWindowCollectionBehaviorFullScreenAuxiliary;
    // Supply a sibling host for the SwiftUI page in floating mode as well.
    NSView *container = [[NSView alloc] initWithFrame:web.frame];
    container.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
    [container addSubview:web];
    panel.contentView = container;
    panel.delegate = self;
    panel.minSize = NSMakeSize(320.0, 420.0);

    self.floatingPanel = panel;
    self.floatingWebView = web;
    [self installSystemAppearanceObserverIfNeeded];
}

#pragma mark - System appearance

- (BOOL)systemUsesDarkAppearance {
    NSString *style = [[NSUserDefaults standardUserDefaults] stringForKey:@"AppleInterfaceStyle"];
    return style != nil && [style caseInsensitiveCompare:@"Dark"] == NSOrderedSame;
}

- (void)pushSystemAppearanceToWebView:(WKWebView *)webView {
    if (webView == nil) return;
    NSString *theme = [self systemUsesDarkAppearance] ? @"dark" : @"light";
    NSString *script = [NSString stringWithFormat:
        @"(function(){"
         "var root=document.documentElement;"
         "if(root)root.dataset.systemTheme='%@';"
         "window.dispatchEvent(new CustomEvent('decadeSystemThemeChanged',{detail:{theme:'%@'}}));"
         "})();",
        theme, theme];
    [webView evaluateJavaScript:script completionHandler:nil];
}

- (void)pushSystemAppearance {
    [self refreshPopoverShellAppearance];
    [self pushSystemAppearanceToWebView:self.webView];
    if (self.floatingWebView != self.webView) {
        [self pushSystemAppearanceToWebView:self.floatingWebView];
    }
}

- (void)installSystemAppearanceObserverIfNeeded {
    if (self.systemAppearanceObserver != nil) return;
    __weak typeof(self) weakSelf = self;
    self.systemAppearanceObserver = [[NSDistributedNotificationCenter defaultCenter]
        addObserverForName:@"AppleInterfaceThemeChangedNotification"
                    object:nil
                     queue:[NSOperationQueue mainQueue]
                usingBlock:^(__unused NSNotification *notification) {
                    [weakSelf pushSystemAppearance];
                }];
}

- (void)installWorkspaceWakeObserverIfNeeded {
    if (self.workspaceWakeObserver != nil) return;
    __weak typeof(self) weakSelf = self;
    NSNotificationCenter *center = [[NSWorkspace sharedWorkspace] notificationCenter];
    self.workspaceWakeObserver = [center
        addObserverForName:NSWorkspaceDidWakeNotification
                    object:nil
                     queue:[NSOperationQueue mainQueue]
                usingBlock:^(__unused NSNotification *notification) {
                    [weakSelf ensurePopoverContentWarm];
                }];
}

- (void)ensureApplicationCanPresentUI {
    // CLI LaunchAgents start as background-only processes. That is enough for
    // an NSStatusItem, but AppKit can refuse to present windows for that
    // activation policy. Accessory keeps the app out of the Dock while allowing
    // the popover panel to appear.
    if (NSApp.activationPolicy == NSApplicationActivationPolicyProhibited) {
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
    }
}

#pragma mark - Floating frame persistence

- (NSRect)defaultFloatingFrame {
    NSScreen *screen = [NSScreen mainScreen];
    if (screen == nil) return NSMakeRect(160.0, 160.0, self.width, self.height);
    NSRect visible = screen.visibleFrame;
    CGFloat width = self.width;
    CGFloat height = MIN(self.height, MAX(420.0, NSHeight(visible) - 80.0));
    return NSMakeRect(round(NSMidX(visible) - width / 2.0),
                      round(NSMidY(visible) - height / 2.0),
                      width,
                      height);
}

- (NSRect)savedFloatingFrame {
    NSString *raw = [[NSUserDefaults standardUserDefaults] stringForKey:DecadeFloatingFrameDefaultsKey];
    if (raw.length == 0) return [self defaultFloatingFrame];
    NSRect frame = NSRectFromString(raw);
    if (NSWidth(frame) < 120.0 || NSHeight(frame) < 120.0) return [self defaultFloatingFrame];
    return frame;
}

- (NSRect)clampedFloatingFrame:(NSRect)frame {
    NSScreen *screen = [self screenForRect:frame];
    if (screen == nil) screen = [NSScreen mainScreen];
    if (screen == nil) return frame;
    NSRect visible = screen.visibleFrame;
    CGFloat width = MIN(MAX(NSWidth(frame), 320.0), MAX(320.0, NSWidth(visible)));
    CGFloat height = MIN(MAX(NSHeight(frame), 420.0), MAX(420.0, NSHeight(visible)));
    CGFloat x = NSMinX(frame);
    CGFloat y = NSMinY(frame);
    CGFloat maxX = NSMaxX(visible) - width;
    CGFloat maxY = NSMaxY(visible) - height;
    if (maxX < NSMinX(visible)) maxX = NSMinX(visible);
    if (maxY < NSMinY(visible)) maxY = NSMinY(visible);
    x = MIN(MAX(x, NSMinX(visible)), maxX);
    y = MIN(MAX(y, NSMinY(visible)), maxY);
    return NSMakeRect(round(x), round(y), round(width), round(height));
}

- (void)saveFloatingFrame {
    if (self.floatingPanel == nil) return;
    NSRect frame = [self clampedFloatingFrame:self.floatingPanel.frame];
    [[NSUserDefaults standardUserDefaults] setObject:NSStringFromRect(frame) forKey:DecadeFloatingFrameDefaultsKey];
}

#pragma mark - Status item anchoring

- (NSRect)statusButtonScreenRect {
    NSStatusItem *item = decadeMenubarStatusItem();
    NSStatusBarButton *button = item.button;
    if (button == nil || button.window == nil) return NSZeroRect;
    NSRect rectInWindow = [button convertRect:button.bounds toView:nil];
    return [button.window convertRectToScreen:rectInWindow];
}

- (NSScreen *)screenForRect:(NSRect)rect {
    NSPoint center = NSMakePoint(NSMidX(rect), NSMidY(rect));
    return [self screenForPoint:center];
}

- (NSScreen *)screenForPoint:(NSPoint)point {
    for (NSScreen *s in [NSScreen screens]) {
        if (NSPointInRect(point, s.frame)) return s;
    }
    return [NSScreen mainScreen];
}

- (BOOL)isMenuBarScreenPoint:(NSPoint)point {
    NSScreen *screen = [self screenForPoint:point];
    if (screen == nil) return NO;
    return point.y >= NSMaxY(screen.frame) - 40.0;
}

- (BOOL)hasFreshStatusClickPoint {
    if (!self.hasLastStatusClickPoint) return NO;
    return [NSDate timeIntervalSinceReferenceDate] - self.lastStatusClickAt < 2.0;
}

- (NSRect)recentStatusClickRect {
    if (![self hasFreshStatusClickPoint]) return NSZeroRect;
    NSPoint p = self.lastStatusClickPoint;
    return NSMakeRect(p.x - 12.0, p.y - 11.0, 24.0, 22.0);
}

- (void)rememberStatusClickPoint:(NSPoint)point {
    if (![self isMenuBarScreenPoint:point]) return;
    self.lastStatusClickPoint = point;
    self.lastStatusClickAt = [NSDate timeIntervalSinceReferenceDate];
    self.hasLastStatusClickPoint = YES;
}

- (NSRect)normalizedStatusButtonRect:(NSRect)button {
    if (NSIsEmptyRect(button) || [self hasFreshStatusClickPoint]) return button;
    NSScreen *mainScreen = [NSScreen mainScreen];
    if (mainScreen == nil || [self isMenuBarScreenPoint:NSMakePoint(NSMidX(button), NSMidY(button))]) return button;

    NSRect visible = mainScreen.visibleFrame;
    CGFloat buttonWidth = MAX(24.0, NSWidth(button));
    CGFloat midX = NSMidX(button);
    CGFloat minMidX = NSMinX(visible) + buttonWidth / 2.0;
    CGFloat maxMidX = NSMaxX(visible) - buttonWidth / 2.0;
    if (maxMidX < minMidX) maxMidX = minMidX;
    if (midX < minMidX) midX = minMidX;
    if (midX > maxMidX) midX = maxMidX;

    return NSMakeRect(midX - buttonWidth / 2.0, NSMaxY(visible), buttonWidth, 22.0);
}

- (void)positionPanelAnchored {
    NSRect button = [self normalizedStatusButtonRect:[self statusButtonScreenRect]];
    NSRect recentClick = [self recentStatusClickRect];
    if (!NSIsEmptyRect(recentClick)) {
        NSScreen *buttonScreen = NSIsEmptyRect(button) ? nil : [self screenForRect:button];
        NSScreen *clickScreen = [self screenForRect:recentClick];
        if (buttonScreen == nil || buttonScreen != clickScreen || !NSPointInRect(self.lastStatusClickPoint, button)) {
            button = recentClick;
        }
    }
    NSScreen *screen = nil;
    NSRect visible;
    CGFloat width = self.width;
    CGFloat height = self.popoverHasUserHeight
        ? [self clampedUserPopoverHeight:self.height]
        : MIN(self.height, [self maxAutomaticPopoverHeight]);
    CGFloat targetX;
    CGFloat targetY;

    if (NSIsEmptyRect(button)) {
        // Fall back when the status item has no usable local button frame —
        // we still want to land on whatever screen the cursor is on so a
        // multi-monitor user does not see the popover on the wrong display.
        NSPoint cursor = [NSEvent mouseLocation];
        for (NSScreen *s in [NSScreen screens]) {
            if (NSPointInRect(cursor, s.frame)) { screen = s; break; }
        }
        if (screen == nil) screen = [NSScreen mainScreen];
        if (screen == nil) return;
        visible = screen.visibleFrame;
        targetX = NSMidX(visible) - width / 2.0;
        targetY = NSMaxY(visible) - height - 6.0;
    } else {
        screen = [self screenForRect:button];
        if (screen == nil) return;
        visible = screen.visibleFrame;
        targetX = NSMidX(button) - width / 2.0;
        targetY = NSMinY(button) - height - 6.0;
    }

    CGFloat minX = NSMinX(visible);
    CGFloat maxX = NSMaxX(visible) - width;
    if (maxX < minX) maxX = minX;
    if (targetX < minX) targetX = minX;
    if (targetX > maxX) targetX = maxX;

    CGFloat minY = NSMinY(visible);
    CGFloat maxY = NSMaxY(visible) - height;
    if (maxY < minY) maxY = minY;
    if (targetY < minY) targetY = minY;
    if (targetY > maxY) targetY = maxY;

    NSRect frame = NSMakeRect(round(targetX), round(targetY), width, height);
    [self.panel setFrame:frame display:YES];
}

- (void)applyHeight:(CGFloat)height {
    // Once the user has resized the anchored panel, their chosen viewport is
    // authoritative. Content measurement keeps driving the compact automatic
    // height until that first native resize, then the WebView scrolls inside
    // the persisted user height instead of snapping back after every render.
    if (self.popoverHasUserHeight || self.popoverLiveResizeInProgress) return;
    CGFloat maxHeight = [self maxAutomaticPopoverHeight];
    CGFloat clamped = MAX(140.0, MIN(maxHeight, height));
    if (fabs(clamped - self.height) < 0.5) return;
    self.height = clamped;
    NSSize size = NSMakeSize(self.width, clamped);
    [self.panel setContentSize:size];
    if (self.panel.isVisible) {
        [self positionPanelAnchored];
    }
}

- (CGFloat)maxAutomaticPopoverHeight {
    return MIN(DecadePopoverDefaultHeight, [self maxUserPopoverHeight]);
}

- (CGFloat)maxUserPopoverHeight {
    NSScreen *screen = nil;
    NSRect button = [self statusButtonScreenRect];
    if (!NSIsEmptyRect(button)) {
        screen = [self screenForRect:button];
    }
    if (screen == nil) {
        NSPoint cursor = [NSEvent mouseLocation];
        for (NSScreen *s in [NSScreen screens]) {
            if (NSPointInRect(cursor, s.frame)) { screen = s; break; }
        }
    }
    if (screen == nil) screen = [NSScreen mainScreen];
    if (screen == nil) return DecadePopoverDefaultHeight;
    CGFloat available = NSHeight(screen.visibleFrame) - 18.0;
    return MAX(140.0, available);
}

- (CGFloat)clampedUserPopoverHeight:(CGFloat)height {
    CGFloat maxHeight = [self maxUserPopoverHeight];
    CGFloat minHeight = MIN(DecadePopoverMinimumUserHeight, maxHeight);
    return MAX(minHeight, MIN(maxHeight, height));
}

#pragma mark - Outside dismissal

- (BOOL)containsScreenPoint:(NSPoint)point {
    if (self.panel.isVisible && NSPointInRect(point, self.panel.frame)) return YES;
    NSRect recentClick = [self recentStatusClickRect];
    if (!NSIsEmptyRect(recentClick) && NSPointInRect(point, recentClick)) return YES;
    // Treat the status item button as "inside" so a second click on the icon
    // doesn't race with the status-button toggle: if both fire, the toggle wins
    // cleanly without the global monitor reopening / reclosing the panel.
    return [self isStatusButtonScreenPoint:point];
}

- (BOOL)isStatusButtonScreenPoint:(NSPoint)point {
    NSRect button = [self statusButtonScreenRect];
    return !NSIsEmptyRect(button) && NSPointInRect(point, button);
}

- (NSPoint)screenPointForEvent:(NSEvent *)event {
    NSPoint p = event.locationInWindow;
    if (event.window != nil) {
        p = [event.window convertPointToScreen:p];
    }
    return p;
}

- (void)closeIfOutside:(NSPoint)point {
    if (!self.panel.isVisible) return;
    if ([self containsScreenPoint:point]) return;
    [self dismissPopoverFromOutsideSignal];
}

- (void)dismissPopoverFromOutsideSignal {
    if (!self.panel.isVisible) return;
    [self stopCloseMonitoring];
    [self notifyPopoverHidden];
    [self.panel orderOut:nil];
}

- (void)startCloseMonitoring {
    [self stopMouseCloseMonitoring];
    NSEventMask mask = NSEventMaskLeftMouseDown
        | NSEventMaskRightMouseDown
        | NSEventMaskOtherMouseDown;

    __weak typeof(self) weakSelf = self;

    self.globalMonitor = [NSEvent addGlobalMonitorForEventsMatchingMask:mask
        handler:^(NSEvent *event) {
            __strong typeof(weakSelf) self_ = weakSelf;
            if (self_ == nil) return;
            // Global monitors fire only for events outside our process, so
            // event.window is nil and we use the live cursor location.
            NSPoint screenPoint = [NSEvent mouseLocation];
            dispatch_async(dispatch_get_main_queue(), ^{
                [self_ closeIfOutside:screenPoint];
            });
        }];

    self.localMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:mask
        handler:^NSEvent *(NSEvent *event) {
            __strong typeof(weakSelf) self_ = weakSelf;
            if (self_ == nil) return event;
            NSPoint screenPoint = [self_ screenPointForEvent:event];
            [self_ closeIfOutside:screenPoint];
            return event;
        }];
}

- (void)startApplicationActivationMonitoring {
    __weak typeof(self) weakSelf = self;
    if (self.applicationActivationObserver == nil) {
        self.applicationActivationObserver = [[NSNotificationCenter defaultCenter]
            addObserverForName:NSApplicationDidBecomeActiveNotification
                        object:NSApp
                         queue:nil
                    usingBlock:^(__unused NSNotification *note) {
                        __strong typeof(weakSelf) self_ = weakSelf;
                        if (self_ == nil) return;
                        if (self_.popoverActivationPhase != DecadePopoverActivationPhaseHidden) {
                            [self_ markPopoverVisibleActive];
                        }
                    }];
    }
    if (self.deactivationObserver == nil) {
        self.deactivationObserver = [[NSNotificationCenter defaultCenter]
            addObserverForName:NSApplicationDidResignActiveNotification
                        object:NSApp
                         queue:nil
                    usingBlock:^(__unused NSNotification *note) {
                        __strong typeof(weakSelf) self_ = weakSelf;
                        if (self_ == nil) return;
                        if ([self_ consumeStatusOpeningDeactivation]) return;
                        [self_ dismissPopoverFromOutsideSignal];
                    }];
    }
    if (self.workspaceActivationObserver == nil) {
        NSNotificationCenter *workspaceCenter = [[NSWorkspace sharedWorkspace] notificationCenter];
        self.workspaceActivationObserver = [workspaceCenter
            addObserverForName:NSWorkspaceDidActivateApplicationNotification
                        object:nil
                         queue:[NSOperationQueue mainQueue]
                    usingBlock:^(NSNotification *note) {
                        __strong typeof(weakSelf) self_ = weakSelf;
                        if (self_ == nil || !self_.panel.isVisible) return;
                        NSRunningApplication *application = note.userInfo[NSWorkspaceApplicationKey];
                        if (application == nil) return;
                        pid_t activatedPID = application.processIdentifier;
                        pid_t ownPID = [[NSProcessInfo processInfo] processIdentifier];
                        if (activatedPID == ownPID) {
                            [self_ markPopoverVisibleActive];
                            return;
                        }
                        if (self_.openingFrontmostActivationPending &&
                            activatedPID == self_.openingFrontmostApplicationPID) {
                            self_.openingFrontmostActivationPending = NO;
                            return;
                        }
                        [self_ dismissPopoverFromOutsideSignal];
                    }];
    }
}

- (void)stopMouseCloseMonitoring {
    if (self.globalMonitor != nil) {
        [NSEvent removeMonitor:self.globalMonitor];
        self.globalMonitor = nil;
    }
    if (self.localMonitor != nil) {
        [NSEvent removeMonitor:self.localMonitor];
        self.localMonitor = nil;
    }
}

- (void)stopCloseMonitoring {
    [self stopMouseCloseMonitoring];
    if (self.applicationActivationObserver != nil) {
        [[NSNotificationCenter defaultCenter] removeObserver:self.applicationActivationObserver];
        self.applicationActivationObserver = nil;
    }
    if (self.deactivationObserver != nil) {
        [[NSNotificationCenter defaultCenter] removeObserver:self.deactivationObserver];
        self.deactivationObserver = nil;
    }
    if (self.workspaceActivationObserver != nil) {
        [[[NSWorkspace sharedWorkspace] notificationCenter] removeObserver:self.workspaceActivationObserver];
        self.workspaceActivationObserver = nil;
    }
    [self clearStatusOpeningTransition];
}

- (void)installStatusClickFallback:(NSString *)url {
    self.statusClickFallbackURL = url ? [url copy] : @"";
    if (self.statusClickFallbackURL.length == 0) {
        [self removeStatusClickFallback];
        return;
    }
    if (self.statusClickFallbackMonitor != nil) return;

    __weak typeof(self) weakSelf = self;
    self.statusClickFallbackMonitor = [NSEvent addLocalMonitorForEventsMatchingMask:NSEventMaskLeftMouseDown
        handler:^NSEvent *(NSEvent *event) {
            __strong typeof(weakSelf) self_ = weakSelf;
            if (self_ == nil) return event;
            // AppKit owns Command-drag reordering for NSStatusItem. The
            // Control Center click fallback must pass reordering and context
            // menu gestures through to the standard status bar button.
            if ((event.modifierFlags & (NSEventModifierFlagCommand | NSEventModifierFlagControl)) != 0) return event;
            NSPoint screenPoint = [self_ screenPointForEvent:event];
            if (event.window != self_.panel) {
                [self_ rememberStatusClickPoint:screenPoint];
            }
            if (![self_ isStatusButtonScreenPoint:screenPoint]) return event;

            NSString *target = [self_.statusClickFallbackURL copy];
            if (target.length == 0) return event;

            // The native monitor and button action observe the same AppKit mouse
            // event. Once native hit testing recognizes the status item, consume
            // the event so one click reaches exactly one toggle path.
            [self_ showURL:target
               statusEvent:event
             openingSource:DecadePopoverOpeningSourceStatusFallback];
            return nil;
        }];
}

- (void)removeStatusClickFallback {
    if (self.statusClickFallbackMonitor != nil) {
        [NSEvent removeMonitor:self.statusClickFallbackMonitor];
        self.statusClickFallbackMonitor = nil;
    }
    self.statusClickFallbackURL = @"";
}

#pragma mark - Public API

- (void)configureCookie:(NSString *)name value:(NSString *)value {
    self.cookieName = name ? [name copy] : nil;
    self.cookieValue = value ? [value copy] : nil;
    self.cookieReady = NO;
}

- (BOOL)popoverHasLoadedOrPendingURL:(NSString *)url {
    if (url.length == 0) return NO;
    if ([self.pendingURL isEqualToString:url]) return YES;
    if (![self.loadedURL isEqualToString:url]) return NO;
    if (self.popoverContentReady) return YES;
    return self.webView != nil && [self trackedNavigationForWebView:self.webView] != nil;
}

- (void)clearLoadedButUnreadyPopoverURL:(NSString *)url {
    if (url.length == 0 || self.webView == nil) return;
    if (![self.loadedURL isEqualToString:url]) return;
    if (self.popoverContentReady) return;
    if ([self trackedNavigationForWebView:self.webView] != nil) return;
    [self clearNavigationStateForWebView:self.webView];
}

- (void)setCookieForWebView:(WKWebView *)web completion:(dispatch_block_t)completion {
    if (web == nil) {
        if (completion != nil) completion();
        return;
    }
    if (self.cookieName.length > 0 && self.cookieValue.length > 0) {
        NSDictionary *props = @{
            NSHTTPCookieName:    self.cookieName,
            NSHTTPCookieValue:   self.cookieValue,
            NSHTTPCookieDomain:  @"127.0.0.1",
            NSHTTPCookiePath:    @"/",
            NSHTTPCookieDiscard: @YES,
        };
        NSHTTPCookie *cookie = [NSHTTPCookie cookieWithProperties:props];
        if (cookie != nil) {
            [web.configuration.websiteDataStore.httpCookieStore
                setCookie:cookie
                completionHandler:^{
                    if (completion != nil) completion();
                }];
            return;
        }
    }
    if (completion != nil) completion();
}

- (void)prewarmPopoverURL:(NSString *)url {
    if (NSClassFromString(@"WKWebView") == nil || url.length == 0) return;
    NSURL *u = [NSURL URLWithString:url];
    if (u == nil) return;

    self.lastPopoverURL = [url copy];

    [self setupIfNeeded];
    if (self.webView == nil) return;
    self.popoverOrigin = [self originForURL:u];
    [self clearLoadedButUnreadyPopoverURL:url];
    if ([self popoverHasLoadedOrPendingURL:url]) return;
    self.pendingURL = [url copy];

    WKWebView *targetWebView = self.webView;
    NSString *targetURL = [url copy];
    __weak typeof(self) weakSelf = self;
    [self setCookieForWebView:targetWebView completion:^{
        __strong typeof(weakSelf) self_ = weakSelf;
        if (self_ == nil) return;
        dispatch_async(dispatch_get_main_queue(), ^{
            if (![self_ isManagedWebView:targetWebView] || self_.webView != targetWebView) return;
            self_.cookieReady = YES;
            if (![self_.pendingURL isEqualToString:targetURL] && ![self_.loadedURL isEqualToString:targetURL]) return;
            if ([self_.loadedURL isEqualToString:targetURL]) return;
            NSURLRequest *req = [NSURLRequest requestWithURL:u
                cachePolicy:NSURLRequestUseProtocolCachePolicy
                timeoutInterval:8.0];
            [self_ prepareWebViewForLoad:targetWebView];
            self_.loadedURL = [targetURL copy];
            WKNavigation *navigation = [targetWebView loadRequest:req];
            [self_ setTrackedNavigation:navigation forWebView:targetWebView];
            if (navigation == nil) {
                [self_ clearNavigationStateForWebView:targetWebView];
            }
        });
    }];
}

- (void)presentPopover {
    [self ensureApplicationCanPresentUI];
    if (self.panel == nil) return;
    [self hideFloatingOnly];
    [self positionPanelAnchored];
    BOOL wasVisible = self.panel.isVisible;
    if (!self.panel.isVisible) {
        // LaunchAgent-started CLI binaries are registered as background-only
        // apps. On newer macOS builds makeKeyAndOrderFront can create the
        // WebKit view without making the non-activating panel visible, so we
        // explicitly order it above other windows and then make it key for
        // settings inputs.
        self.panel.alphaValue = 1.0;
        [self.panel orderFrontRegardless];
        [self.panel makeKeyWindow];
        [self assignShownGenerationForPopoverSurface];
        // Paint the native shell before WebKit setup or navigation can occupy
        // the main thread. A click must always produce visible feedback first.
        [self.panel.contentView displayIfNeeded];
        [self.panel displayIfNeeded];
    }
    if (!wasVisible) {
        [self notifyPopoverShownIfReadyForWebView:self.webView];
    }
    [self startCloseMonitoring];
}

- (void)clearStatusOpeningTransition {
    self.popoverActivationGeneration += 1;
    self.popoverActivationPhase = DecadePopoverActivationPhaseHidden;
    self.statusOpeningSource = DecadePopoverOpeningSourceNone;
    self.openingFrontmostApplicationPID = 0;
    self.openingFrontmostActivationPending = NO;
}

- (void)beginStatusOpeningTransitionForEvent:(__unused NSEvent *)event
                                      source:(DecadePopoverOpeningSource)source {
    [self clearStatusOpeningTransition];
    [self startApplicationActivationMonitoring];
    if (source != DecadePopoverOpeningSourceStatusButton &&
        source != DecadePopoverOpeningSourceStatusFallback &&
        source != DecadePopoverOpeningSourceHotKey) return;
    self.popoverActivationPhase = DecadePopoverActivationPhaseOpening;
    self.statusOpeningSource = source;
    NSRunningApplication *frontmost = [[NSWorkspace sharedWorkspace] frontmostApplication];
    pid_t ownPID = [[NSProcessInfo processInfo] processIdentifier];
    if (frontmost != nil && frontmost.processIdentifier != ownPID) {
        self.openingFrontmostApplicationPID = frontmost.processIdentifier;
        self.openingFrontmostActivationPending = YES;
    }
}

- (void)markPopoverVisibleActive {
    self.popoverActivationPhase = DecadePopoverActivationPhaseVisibleActive;
    self.openingFrontmostApplicationPID = 0;
    self.openingFrontmostActivationPending = NO;
}

- (void)completeStatusOpeningTransition {
    NSUInteger generation = self.popoverActivationGeneration;
    __weak typeof(self) weakSelf = self;
    dispatch_async(dispatch_get_main_queue(), ^{
        __strong typeof(weakSelf) self_ = weakSelf;
        if (self_ == nil ||
            self_.popoverActivationGeneration != generation ||
            self_.popoverActivationPhase != DecadePopoverActivationPhaseOpening) return;
        if (NSApp.isActive) {
            [self_ markPopoverVisibleActive];
            return;
        }
        self_.popoverActivationPhase = DecadePopoverActivationPhaseVisibleInactive;
    });
}

- (BOOL)consumeStatusOpeningDeactivation {
    if (NSApp.isActive) {
        [self markPopoverVisibleActive];
        return YES;
    }
    switch (self.popoverActivationPhase) {
        case DecadePopoverActivationPhaseOpening:
            if (self.statusOpeningSource == DecadePopoverOpeningSourceNone) return NO;
            self.popoverActivationPhase = DecadePopoverActivationPhaseVisibleInactive;
            return YES;
        case DecadePopoverActivationPhaseVisibleInactive:
        case DecadePopoverActivationPhaseHidden:
            return YES;
        case DecadePopoverActivationPhaseVisibleActive:
            return NO;
    }
    return NO;
}

- (BOOL)shouldAcceptStatusToggleEvent:(NSEvent *)event {
    if (event == nil) return YES;
    NSInteger eventNumber = event.eventNumber;
    NSTimeInterval timestamp = event.timestamp;
    if (self.hasLastStatusToggleEvent &&
        self.lastStatusToggleEventNumber == eventNumber &&
        self.lastStatusToggleEventTimestamp == timestamp) {
        return NO;
    }
    self.lastStatusToggleEventNumber = eventNumber;
    self.lastStatusToggleEventTimestamp = timestamp;
    self.hasLastStatusToggleEvent = YES;
    return YES;
}

- (void)showURL:(NSString *)url {
    [self showURL:url
       statusEvent:NSApp.currentEvent
     openingSource:DecadePopoverOpeningSourceStatusButton];
}

- (void)showURL:(NSString *)url
     statusEvent:(NSEvent *)event
   openingSource:(DecadePopoverOpeningSource)source {
    if (NSClassFromString(@"WKWebView") == nil) return;
    // A status-bar mouse event can be observed by both the button action and the
    // native Control Center fallback. NSEvent identity coalesces only the same
    // physical event, so a real second click always toggles normally.
    if (![self shouldAcceptStatusToggleEvent:event]) return;
    if ([self.surfaceMode isEqualToString:DecadeSurfaceModeDesktopFloating]) {
        [self showFloatingURL:url];
        return;
    }
    if (url.length == 0) return;
    self.lastPopoverURL = [url copy];

    if (self.panel == nil) {
        [self setupShellIfNeeded];
    }
    if (self.panel == nil) return;

    // Click-to-toggle: a second click on the icon hides the popover. We
    // tear monitoring down explicitly so a closed popover doesn't keep an
    // NSEvent handler alive in the background.
    if (self.panel.isVisible) {
        [self stopCloseMonitoring];
        [self notifyPopoverHidden];
        [self.panel orderOut:nil];
        return;
    }

    // Multi-monitor anchor: the status button action does not capture the
    // click point, and the local event monitor may not receive system menu-bar
    // clicks (they are delivered to the WindowServer-owned NSStatusBarWindow,
    // not our app's windows). Without a fresh click point, positionPanelAnchored
    // falls back to the local statusItem button rect, which can be empty
    // or off the menu bar on extended displays — landing the popover at the
    // wrong screen corner instead of below the button. Capture the live cursor
    // as the click anchor when it sits on a menu bar so recentStatusClickRect
    // drives positioning onto the correct display.
    if (![self hasFreshStatusClickPoint]) {
        NSPoint cursor = [NSEvent mouseLocation];
        if ([self isMenuBarScreenPoint:cursor]) {
            [self rememberStatusClickPoint:cursor];
        }
    }

    [self beginStatusOpeningTransitionForEvent:event source:source];
    [self presentPopover];
    [self completeStatusOpeningTransition];
    NSString *targetURL = [url copy];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(0.016 * NSEC_PER_SEC)),
                   dispatch_get_main_queue(), ^{
        [self prewarmPopoverURL:targetURL];
    });
}

- (void)loadAndShowFloating:(NSString *)url {
    NSURL *u = [NSURL URLWithString:url];
    if (u == nil) return;
    [self ensureApplicationCanPresentUI];
    [self hidePopoverOnly];
    self.popoverOrigin = [self originForURL:u];
    if (![self.floatingLoadedURL isEqualToString:url]) {
        NSURLRequest *req = [NSURLRequest requestWithURL:u
            cachePolicy:NSURLRequestUseProtocolCachePolicy
            timeoutInterval:8.0];
        self.floatingLoadedURL = [url copy];
        WKNavigation *navigation = [self.floatingWebView loadRequest:req];
        [self setTrackedNavigation:navigation forWebView:self.floatingWebView];
        if (navigation == nil) {
            [self clearNavigationStateForWebView:self.floatingWebView];
        }
    }
    NSRect clamped = [self clampedFloatingFrame:self.floatingPanel.frame];
    [self.floatingPanel setFrame:clamped display:YES];
    if (!self.floatingPanel.isVisible) {
        [self.floatingPanel orderFrontRegardless];
        [self.floatingPanel makeKeyWindow];
    }
    [self notifyPopoverShown];
}

- (void)showFloatingURL:(NSString *)url {
    if (NSClassFromString(@"WKWebView") == nil) return;
    [self setupFloatingIfNeeded];
    self.surfaceMode = DecadeSurfaceModeDesktopFloating;
    __weak typeof(self) weakSelf = self;
    [self setCookieForWebView:self.floatingWebView completion:^{
        __strong typeof(weakSelf) self_ = weakSelf;
        if (self_ == nil) return;
        dispatch_async(dispatch_get_main_queue(), ^{
            [self_ loadAndShowFloating:url];
        });
    }];
}

- (void)setSurfaceMode:(NSString *)mode url:(NSString *)url {
    NSString *normalized = [mode isEqualToString:DecadeSurfaceModeDesktopFloating]
        ? DecadeSurfaceModeDesktopFloating
        : DecadeSurfaceModePopover;
    self.surfaceMode = normalized;
    if ([normalized isEqualToString:DecadeSurfaceModeDesktopFloating]) {
        if (url.length > 0) [self showFloatingURL:url];
        return;
    }
    [self hideFloatingOnly];
}

- (void)hidePopoverOnly {
    [self stopCloseMonitoring];
    if (self.panel != nil && self.panel.isVisible) {
        [self notifyPopoverHidden];
        [self.panel orderOut:nil];
    }
}

- (void)hideFloatingOnly {
    if (self.floatingPanel != nil && self.floatingPanel.isVisible) {
        [self saveFloatingFrame];
        [self notifyPopoverHidden];
        [self.floatingPanel orderOut:nil];
    }
}

- (void)hide {
    [self hidePopoverOnly];
    [self hideFloatingOnly];
}

- (void)assignShownGenerationForPopoverSurface {
    self.popoverPresentationGeneration += 1;
    self.popoverPendingShownGeneration = self.popoverPresentationGeneration;
    self.popoverDispatchingShownGeneration = 0;
    self.popoverShownDispatchAttempts = 0;
}

- (void)shutdown {
    [self stopCloseMonitoring];
    [self removeStatusClickFallback];
    [self unregisterHotKey];
    self.hotKeyURL = nil;
    [self hide];
    [self configureCookie:@"" value:@""];
}

- (void)notifyPopoverShown {
    [[self activeWebView] evaluateJavaScript:@"window.dispatchEvent(new Event('decadePopoverShown'));" completionHandler:nil];
}

- (void)notifyPopoverShownIfReadyForWebView:(WKWebView *)webView {
    if (webView == nil) return;
    if (webView == self.webView) {
        if (![self isReadyWebView:webView]) return;
        NSUInteger generation = self.popoverPendingShownGeneration;
        if (generation == 0 ||
            generation <= self.popoverDispatchedShownGeneration ||
            generation == self.popoverDispatchingShownGeneration ||
            self.popoverShownDispatchAttempts >= 3) return;
        self.popoverDispatchingShownGeneration = generation;
        self.popoverShownDispatchAttempts += 1;
        [self notifyPopoverShownForWebView:webView generation:generation];
        return;
    }
    if (webView == self.floatingWebView) {
        [self notifyPopoverShown];
    }
}

- (void)notifyPopoverShownForWebView:(WKWebView *)webView generation:(NSUInteger)generation {
    if (webView == nil) return;
    NSString *script = [NSString stringWithFormat:
        @"window.dispatchEvent(new CustomEvent('decadePopoverShown',{detail:{generation:%lu}}));",
        (unsigned long)generation];
    __weak typeof(self) weakSelf = self;
    [webView evaluateJavaScript:script completionHandler:^(__unused id result, NSError *error) {
        DecadeDispatchOnMain(^{
            __strong typeof(weakSelf) self_ = weakSelf;
            if (self_ == nil || ![self_ isManagedWebView:webView]) return;
            if (self_.popoverDispatchingShownGeneration == generation) {
                self_.popoverDispatchingShownGeneration = 0;
            }
            if (error == nil) {
                self_.popoverDispatchedShownGeneration = MAX(
                    self_.popoverDispatchedShownGeneration,
                    generation
                );
                self_.popoverShownDispatchAttempts = 0;
                return;
            }
            if (self_.popoverPendingShownGeneration != generation ||
                self_.popoverShownDispatchAttempts >= 3 ||
                ![self_ isVisibleWebView:webView] ||
                ![self_ isReadyWebView:webView]) return;

            NSTimeInterval delay = self_.popoverShownDispatchAttempts == 1 ? 0.05 : 0.15;
            dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(delay * NSEC_PER_SEC)),
                           dispatch_get_main_queue(), ^{
                if (self_.popoverPendingShownGeneration != generation) return;
                [self_ notifyPopoverShownIfReadyForWebView:webView];
            });
        });
    }];
}

- (void)notifyPopoverHidden {
    [DecadeGemini() hidePage];
    [[self activeWebView] evaluateJavaScript:@"window.dispatchEvent(new Event('decadePopoverHidden'));" completionHandler:nil];
}

- (WKWebView *)activeWebView {
    if (self.floatingPanel != nil && self.floatingPanel.isVisible && self.floatingWebView != nil) {
        return self.floatingWebView;
    }
    return self.webView;
}

- (NSPanel *)activePanel {
    if (self.floatingPanel != nil && self.floatingPanel.isVisible) {
        return self.floatingPanel;
    }
    return self.panel;
}

- (void)dispatchScreenshotResult:(BOOL)ok seq:(NSInteger)seq toWebView:(WKWebView *)web {
    if (web == nil) return;
    NSString *script = [NSString stringWithFormat:
        @"window.dispatchEvent(new CustomEvent('decadeScreenshotCopied', { detail: { ok: %@, seq: %ld } }));",
        ok ? @"true" : @"false",
        (long)seq];
    [web evaluateJavaScript:script completionHandler:nil];
}

- (void)restoreAfterScreenshotForWebView:(WKWebView *)web oldFrame:(NSRect)oldFrame ok:(BOOL)ok seq:(NSInteger)seq {
    self.screenshotInProgress = NO;
    self.screenshotRequestSeq = 0;
    [web setFrame:oldFrame];
    __weak typeof(self) weakSelf = self;
    [web evaluateJavaScript:@"(function(){"
                         "var root = document.documentElement;"
                         "delete root.dataset.screenshotting;"
                         "root.style.removeProperty('--decade-screenshot-panel-height');"
                         "root.style.removeProperty('--decade-screenshot-body-height');"
                         "var clone = document.querySelector('[data-decade-screenshot-clone=\"1\"]');"
                         "if (clone) clone.remove();"
                         "})();"
                   completionHandler:^(__unused id result, __unused NSError *error) {
        __strong typeof(weakSelf) self_ = weakSelf;
        if (self_ == nil) return;
        [self_ dispatchScreenshotResult:ok seq:seq toWebView:web];
    }];
}

- (BOOL)copyImageToPasteboard:(NSImage *)image {
    if (image == nil) return NO;
    CGImageRef cgImage = [image CGImageForProposedRect:NULL context:nil hints:nil];
    if (cgImage == nil) return NO;
    NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithCGImage:cgImage];
    NSData *pngData = [rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
    if (pngData.length == 0) return NO;
    NSPasteboard *pasteboard = [NSPasteboard generalPasteboard];
    [pasteboard clearContents];
    BOOL ok = [pasteboard setData:pngData forType:NSPasteboardTypePNG];
    if (!ok) {
        ok = [pasteboard writeObjects:@[image]];
    }
    return ok;
}

- (void)copyFullScreenshotToPasteboardForWebView:(WKWebView *)sourceWebView seq:(NSInteger)seq {
    if (self.screenshotInProgress) {
        [self dispatchScreenshotResult:NO seq:seq toWebView:sourceWebView];
        return;
    }
    WKWebView *targetWebView = sourceWebView;
    if (targetWebView == nil) {
        return;
    }
    self.screenshotInProgress = YES;
    self.screenshotRequestSeq = seq;
    NSRect oldFrame = targetWebView.frame;
    NSString *script =
        @"(function() {"
        "var root = document.documentElement;"
        "var oldClone = document.querySelector('[data-decade-screenshot-clone=\"1\"]');"
        "if (oldClone) oldClone.remove();"
        "var panel = document.querySelector('.menubar-panel') || document.body;"
        "var panelRect = panel.getBoundingClientRect();"
        "var width = Math.ceil(Math.max(panelRect.width, panel.scrollWidth, 372));"
        "var cloneY = Math.ceil(Math.max(panelRect.height, 600) + 32);"
        "var clone = panel.cloneNode(true);"
        "clone.removeAttribute('id');"
        "clone.dataset.decadeScreenshotClone = '1';"
        "clone.setAttribute('aria-hidden', 'true');"
        "if (clone.classList) clone.classList.add('decade-screenshot-clone');"
        "clone.style.cssText = 'position:absolute;left:0;top:' + cloneY + 'px;width:' + width + 'px;height:auto;max-height:none;overflow:visible;pointer-events:none;transform:none;';"
        "var cloneBody = clone.querySelector('[data-region=\"body-scroll\"]');"
        "if (cloneBody) {"
        "cloneBody.scrollTop = 0;"
        "cloneBody.scrollLeft = 0;"
        "cloneBody.style.maxHeight = 'none';"
        "cloneBody.style.height = 'auto';"
        "cloneBody.style.overflow = 'visible';"
        "}"
        "var cloneDrawer = clone.querySelector('[data-region=\"settings\"]');"
        "if (clone.classList) clone.classList.remove('is-settings-open');"
        "if (cloneDrawer) {"
        "cloneDrawer.classList.add('hidden');"
        "cloneDrawer.setAttribute('aria-hidden', 'true');"
        "cloneDrawer.setAttribute('inert', '');"
        "}"
        "document.body.appendChild(clone);"
        "var cloneRect = clone.getBoundingClientRect();"
        "var drawerHeight = cloneDrawer ? cloneDrawer.scrollHeight : 0;"
        "var bodyHeight = cloneBody ? cloneBody.scrollHeight : 0;"
        "var height = Math.ceil(Math.max(clone.scrollHeight, bodyHeight, drawerHeight, 600));"
        "return { x: Math.floor(cloneRect.left), y: Math.floor(cloneRect.top), width: width, height: height, viewWidth: width, viewHeight: Math.ceil(cloneRect.top + height) };"
        "})();";

    __weak typeof(self) weakSelf = self;
    [targetWebView evaluateJavaScript:script completionHandler:^(id result, NSError *error) {
        __strong typeof(weakSelf) self_ = weakSelf;
        if (self_ == nil) return;
        if (error != nil || ![result isKindOfClass:[NSDictionary class]]) {
            [self_ restoreAfterScreenshotForWebView:targetWebView oldFrame:oldFrame ok:NO seq:seq];
            return;
        }
        NSDictionary *dims = (NSDictionary *)result;
        CGFloat x = 0.0;
        CGFloat y = 0.0;
        CGFloat width = 372.0;
        CGFloat height = self_.height;
        CGFloat viewWidth = 372.0;
        CGFloat viewHeight = self_.height;
        id xValue = [dims objectForKey:@"x"];
        id yValue = [dims objectForKey:@"y"];
        id widthValue = [dims objectForKey:@"width"];
        id heightValue = [dims objectForKey:@"height"];
        id viewWidthValue = [dims objectForKey:@"viewWidth"];
        id viewHeightValue = [dims objectForKey:@"viewHeight"];
        if ([xValue respondsToSelector:@selector(doubleValue)]) x = [xValue doubleValue];
        if ([yValue respondsToSelector:@selector(doubleValue)]) y = [yValue doubleValue];
        if ([widthValue respondsToSelector:@selector(doubleValue)]) width = [widthValue doubleValue];
        if ([heightValue respondsToSelector:@selector(doubleValue)]) height = [heightValue doubleValue];
        if ([viewWidthValue respondsToSelector:@selector(doubleValue)]) viewWidth = [viewWidthValue doubleValue];
        if ([viewHeightValue respondsToSelector:@selector(doubleValue)]) viewHeight = [viewHeightValue doubleValue];
        viewWidth = MAX(viewWidth, x + width);
        viewHeight = MAX(viewHeight, y + height);
        if (x < 0.0 || y < 0.0 || width < 120.0 || height < 120.0 || width > 1200.0 || height > 12000.0 || viewWidth > 2400.0 || viewHeight > 12000.0) {
            [self_ restoreAfterScreenshotForWebView:targetWebView oldFrame:oldFrame ok:NO seq:seq];
            return;
        }

        [targetWebView setFrame:NSMakeRect(0, 0, viewWidth, viewHeight)];
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(0.08 * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
            WKSnapshotConfiguration *snapshotConfig = [[WKSnapshotConfiguration alloc] init];
            snapshotConfig.rect = NSMakeRect(x, y, width, height);
            CGFloat scale = 2.0;
            if (targetWebView.window != nil && targetWebView.window.backingScaleFactor > 0) {
                scale = targetWebView.window.backingScaleFactor;
            } else if (NSScreen.mainScreen.backingScaleFactor > 0) {
                scale = NSScreen.mainScreen.backingScaleFactor;
            }
            scale = MIN(MAX(scale, 1.0), 2.0);
            snapshotConfig.snapshotWidth = @(width * scale);
            [targetWebView takeSnapshotWithConfiguration:snapshotConfig completionHandler:^(NSImage *image, NSError *snapshotError) {
                BOOL ok = snapshotError == nil && [self_ copyImageToPasteboard:image];
                [self_ restoreAfterScreenshotForWebView:targetWebView oldFrame:oldFrame ok:ok seq:seq];
            }];
        });
    }];
}

#pragma mark - WKNavigationDelegate

- (NSString *)originForURL:(NSURL *)url {
    if (url == nil || url.scheme.length == 0 || url.host.length == 0) return nil;
    NSString *scheme = [url.scheme lowercaseString];
    NSString *host = [url.host lowercaseString];
    NSNumber *port = url.port;
    NSString *portPart = port != nil ? [NSString stringWithFormat:@":%@", port] : @"";
    return [NSString stringWithFormat:@"%@://%@%@", scheme, host, portPart];
}

- (BOOL)isTrustedPopoverURL:(NSURL *)url {
    if (url == nil) return NO;
    NSString *scheme = [url.scheme lowercaseString];
    if ([scheme isEqualToString:@"about"]) return YES;
    NSString *origin = [self originForURL:url];
    return origin.length > 0 && self.popoverOrigin.length > 0 && [origin isEqualToString:self.popoverOrigin];
}

- (BOOL)isLoopbackHostURL:(NSURL *)url {
    if (url == nil) return NO;
    NSString *host = [url.host lowercaseString];
    if ([host isEqualToString:@"127.0.0.1"]) return YES;
    if ([host isEqualToString:@"::1"]) return YES;
    if ([host isEqualToString:@"localhost"]) return YES;
    return NO;
}

- (BOOL)isVisibleWebView:(WKWebView *)webView {
    if (webView == self.webView) {
        return self.panel != nil && self.panel.isVisible;
    }
    if (webView == self.floatingWebView) {
        return self.floatingPanel != nil && self.floatingPanel.isVisible;
    }
    return NO;
}

- (NSString *)loadedURLForWebView:(WKWebView *)webView {
    if (webView == self.floatingWebView) return self.floatingLoadedURL;
    return self.loadedURL;
}

- (void)setLoadedURL:(NSString *)url forWebView:(WKWebView *)webView {
    if (webView == self.floatingWebView) {
        self.floatingLoadedURL = [url copy];
    } else if (webView == self.webView) {
        self.loadedURL = [url copy];
    }
}

- (void)invalidateLoadedURLForWebView:(WKWebView *)webView {
    [self setLoadedURL:nil forWebView:webView];
}

- (WKNavigation *)trackedNavigationForWebView:(WKWebView *)webView {
    if (webView == self.floatingWebView) return self.floatingNavigation;
    if (webView == self.webView) return self.popoverNavigation;
    return nil;
}

- (void)setTrackedNavigation:(WKNavigation *)navigation forWebView:(WKWebView *)webView {
    if (webView == self.floatingWebView) {
        self.floatingNavigation = navigation;
    } else if (webView == self.webView) {
        self.popoverNavigation = navigation;
    }
}

- (void)clearNavigationStateForWebView:(WKWebView *)webView {
    NSString *failedURL = [[self loadedURLForWebView:webView] copy];
    [self setTrackedNavigation:nil forWebView:webView];
    [self invalidateLoadedURLForWebView:webView];
    [self setReady:NO forWebView:webView];
    if (webView == self.webView && [self.pendingURL isEqualToString:failedURL]) {
        self.pendingURL = nil;
    }
}

- (void)clearFailedNavigationStateForWebView:(WKWebView *)webView navigation:(WKNavigation *)navigation {
    WKNavigation *tracked = [self trackedNavigationForWebView:webView];
    if (tracked == nil || tracked != navigation) return;
    [self clearNavigationStateForWebView:webView];
}

- (void)scheduleRecoveryForWebView:(WKWebView *)webView URL:(NSString *)url immediate:(BOOL)immediate {
    if (![self isManagedWebView:webView] || url.length == 0) return;
    NSInteger attempt = [self recoveryAttemptsForWebView:webView];
    if ([self recoveryScheduledForWebView:webView] || attempt >= 3) return;

    attempt += 1;
    [self setRecoveryAttempts:attempt forWebView:webView];
    [self setRecoveryScheduled:YES forWebView:webView];
    NSTimeInterval delay = immediate && attempt == 1
        ? 0.0
        : (attempt == 1 ? 0.25 : (attempt == 2 ? 0.75 : 1.5));

    __weak typeof(self) weakSelf = self;
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, (int64_t)(delay * NSEC_PER_SEC)), dispatch_get_main_queue(), ^{
        __strong typeof(weakSelf) self_ = weakSelf;
        if (self_ == nil || ![self_ isManagedWebView:webView]) return;
        [self_ setRecoveryScheduled:NO forWebView:webView];
        if ([self_ loadedURLForWebView:webView].length > 0 || [self_ trackedNavigationForWebView:webView] != nil) return;

        if (webView == self_.webView) {
            self_.pendingURL = nil;
            [self_ prewarmPopoverURL:url];
            return;
        }

        NSURL *u = [NSURL URLWithString:url];
        if (u == nil) return;
        __weak typeof(self_) recoverySelf = self_;
        [self_ setCookieForWebView:webView completion:^{
            dispatch_async(dispatch_get_main_queue(), ^{
                __strong typeof(recoverySelf) self_ = recoverySelf;
                if (self_ == nil || ![self_ isManagedWebView:webView] ||
                    [self_ loadedURLForWebView:webView].length > 0 ||
                    [self_ trackedNavigationForWebView:webView] != nil) return;
                NSURLRequest *request = [NSURLRequest requestWithURL:u
                    cachePolicy:NSURLRequestReloadIgnoringLocalCacheData
                    timeoutInterval:8.0];
                [self_ setLoadedURL:url forWebView:webView];
                WKNavigation *navigation = [webView loadRequest:request];
                [self_ setTrackedNavigation:navigation forWebView:webView];
                if (navigation == nil) [self_ clearNavigationStateForWebView:webView];
            });
        }];
    });
}

- (void)ensurePopoverContentWarm {
    if ([self.surfaceMode isEqualToString:DecadeSurfaceModeDesktopFloating]) return;
    NSString *url = self.lastPopoverURL.length > 0 ? self.lastPopoverURL : self.loadedURL;
    if (url.length == 0) return;
    BOOL navigationInFlight = self.webView != nil &&
        [self trackedNavigationForWebView:self.webView] != nil;
    if (navigationInFlight) return;
    if (self.webView != nil && self.loadedURL.length > 0 && !self.popoverContentReady) {
        [self clearNavigationStateForWebView:self.webView];
        self.pendingURL = nil;
        [self prepareWebViewForLoad:self.webView];
    }
    if (self.webView == nil || self.loadedURL.length == 0 || !self.popoverContentReady) {
        [self prewarmPopoverURL:url];
    }
}

- (NSInteger)recoveryAttemptsForWebView:(WKWebView *)webView {
    if (webView == self.floatingWebView) return self.floatingWebContentRecoveryAttempts;
    return self.webContentRecoveryAttempts;
}

- (void)setRecoveryAttempts:(NSInteger)attempts forWebView:(WKWebView *)webView {
    if (webView == self.floatingWebView) {
        self.floatingWebContentRecoveryAttempts = attempts;
    } else if (webView == self.webView) {
        self.webContentRecoveryAttempts = attempts;
    }
}

- (BOOL)recoveryScheduledForWebView:(WKWebView *)webView {
    if (webView == self.floatingWebView) return self.floatingWebContentRecoveryScheduled;
    return self.webContentRecoveryScheduled;
}

- (void)setRecoveryScheduled:(BOOL)scheduled forWebView:(WKWebView *)webView {
    if (webView == self.floatingWebView) {
        self.floatingWebContentRecoveryScheduled = scheduled;
    } else if (webView == self.webView) {
        self.webContentRecoveryScheduled = scheduled;
    }
}

- (void)webView:(WKWebView *)webView didFinishNavigation:(WKNavigation *)navigation {
    if ([self trackedNavigationForWebView:webView] == navigation) {
        [self setTrackedNavigation:nil forWebView:webView];
        NSString *loadedURL = [self loadedURLForWebView:webView];
        if (webView == self.webView && [self.pendingURL isEqualToString:loadedURL]) {
            self.pendingURL = nil;
        }
    }
    [self pushSystemAppearanceToWebView:webView];
    if (![self isTrustedPopoverURL:webView.URL] || ![self isLoopbackHostURL:webView.URL]) return;

    [webView evaluateJavaScript:
        @"Boolean(document.querySelector('.menubar-panel')) && typeof renderSummary === 'function'"
        completionHandler:^(id result, NSError *error) {
            if (error != nil || ![result respondsToSelector:@selector(boolValue)] || ![result boolValue]) {
                NSString *failedURL = [[self loadedURLForWebView:webView] copy];
                [self clearNavigationStateForWebView:webView];
                [self scheduleRecoveryForWebView:webView
                                              URL:failedURL
                                        immediate:[self isVisibleWebView:webView]];
                return;
            }
            [self setRecoveryAttempts:0 forWebView:webView];
            [self setRecoveryScheduled:NO forWebView:webView];
            [self revealReadyWebView:webView];
            if ([self isVisibleWebView:webView]) {
                [self notifyPopoverShownIfReadyForWebView:webView];
            } else {
                [webView evaluateJavaScript:@"window.dispatchEvent(new Event('decadePopoverHidden'));" completionHandler:nil];
            }
            decadePopoverNavigationDidFinish();
        }];
}

- (void)webView:(WKWebView *)webView
    didFailProvisionalNavigation:(WKNavigation *)navigation
                       withError:(NSError *)error {
    (void)error;
    NSString *failedURL = [[self loadedURLForWebView:webView] copy];
    if ([self trackedNavigationForWebView:webView] != navigation) return;
    [self clearFailedNavigationStateForWebView:webView navigation:navigation];
    [self scheduleRecoveryForWebView:webView
                                  URL:failedURL
                            immediate:[self isVisibleWebView:webView]];
}

- (void)webView:(WKWebView *)webView
    didFailNavigation:(WKNavigation *)navigation
             withError:(NSError *)error {
    (void)error;
    NSString *failedURL = [[self loadedURLForWebView:webView] copy];
    if ([self trackedNavigationForWebView:webView] != navigation) return;
    [self clearFailedNavigationStateForWebView:webView navigation:navigation];
    [self scheduleRecoveryForWebView:webView
                                  URL:failedURL
                            immediate:[self isVisibleWebView:webView]];
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)webView {
    NSString *url = [[self loadedURLForWebView:webView] copy];
    if (url.length == 0 && webView == self.webView) url = [self.lastPopoverURL copy];
    [self setTrackedNavigation:nil forWebView:webView];
    [self invalidateLoadedURLForWebView:webView];
    [self setReady:NO forWebView:webView];
    if (webView == self.webView) {
        self.pendingURL = nil;
        [self prepareWebViewForLoad:webView];
    }
    if (url.length == 0) return;
    [self scheduleRecoveryForWebView:webView URL:url immediate:YES];
}

- (void)webView:(WKWebView *)webView
    decidePolicyForNavigationAction:(WKNavigationAction *)navigationAction
                    decisionHandler:(void (^)(WKNavigationActionPolicy))decisionHandler {
    NSURL *url = navigationAction.request.URL;
    if ([self isTrustedPopoverURL:url]) {
        decisionHandler(WKNavigationActionPolicyAllow);
        return;
    }
    if ([self isLoopbackHostURL:url]) {
        decisionHandler(WKNavigationActionPolicyCancel);
        return;
    }
    if (url != nil) {
        [[NSWorkspace sharedWorkspace] openURL:url];
    }
    decisionHandler(WKNavigationActionPolicyCancel);
}

#pragma mark - WKUIDelegate

- (WKWebView *)webView:(WKWebView *)webView
    createWebViewWithConfiguration:(WKWebViewConfiguration *)configuration
               forNavigationAction:(WKNavigationAction *)navigationAction
                    windowFeatures:(WKWindowFeatures *)windowFeatures {
    NSURL *url = navigationAction.request.URL;
    if ([self isLoopbackHostURL:url]) {
        return nil;
    }
    if (url != nil) {
        [[NSWorkspace sharedWorkspace] openURL:url];
    }
    return nil;
}

#pragma mark - NSWindowDelegate

- (NSSize)windowWillResize:(NSWindow *)sender toSize:(NSSize)frameSize {
    if (sender != self.panel) return frameSize;
    // The anchored surface keeps its compact status-item width. Only vertical
    // resizing is user-controlled, bounded by a useful minimum and the active
    // display's visible height.
    return NSMakeSize(self.width, [self clampedUserPopoverHeight:frameSize.height]);
}

- (void)windowWillStartLiveResize:(NSNotification *)notification {
    if (notification.object == self.panel) {
        self.popoverLiveResizeInProgress = YES;
    }
}

- (void)windowDidEndLiveResize:(NSNotification *)notification {
    if (notification.object != self.panel) return;
    self.popoverLiveResizeInProgress = NO;
    CGFloat height = [self clampedUserPopoverHeight:NSHeight(self.panel.frame)];
    self.height = height;
    self.popoverHasUserHeight = YES;
    [[NSUserDefaults standardUserDefaults] setDouble:height forKey:DecadePopoverHeightDefaultsKey];
    [self positionPanelAnchored];
}

- (void)windowDidMove:(NSNotification *)notification {
    if (notification.object == self.floatingPanel) {
        [self saveFloatingFrame];
    }
}

- (void)windowDidResize:(NSNotification *)notification {
    if (notification.object == self.floatingPanel) {
        [self saveFloatingFrame];
    }
}

- (void)windowWillClose:(NSNotification *)notification {
    if (notification.object == self.floatingPanel) {
        [self saveFloatingFrame];
        [self notifyPopoverHidden];
    }
}

#pragma mark - Gemini status and navigation

- (void)syncProxyBadge:(WKWebView *)web {
    if (!DecadeGemini() || !web || ![[self originForURL:web.URL] isEqualToString:self.popoverOrigin]) return;
    // Only publish a status code. Control and log access stay in the native page.
    NSString *js = [NSString stringWithFormat:@"window.decadeProxyBadge?.(%ld)", (long)[DecadeGemini() stateCode]];
    [web evaluateJavaScript:js completionHandler:nil];
}

- (void)proxyChanged:(NSNotification *)note {
    [self syncProxyBadge:self.webView];
    [self syncProxyBadge:self.floatingWebView];
}

- (void)applyProxyContextFromBody:(id)body {
    if (![body isKindOfClass:[NSDictionary class]]) return;
    NSDictionary *dict = (NSDictionary *)body;
    id theme = dict[@"theme"];
    if ([theme isKindOfClass:[NSString class]] && [(NSString *)theme length] > 0) {
        self.lastProxyTheme = (NSString *)theme;
    }
    id visualTheme = dict[@"visualTheme"];
    if ([visualTheme isKindOfClass:[NSString class]] && [(NSString *)visualTheme length] > 0) {
        self.lastProxyVisualTheme = (NSString *)visualTheme;
    }
    id language = dict[@"language"];
    if ([language isKindOfClass:[NSString class]] && [(NSString *)language length] > 0) {
        self.lastProxyLanguage = (NSString *)language;
    }
    if (DecadeGemini() && [(id)DecadeGemini() respondsToSelector:@selector(configureVisualTheme:language:)]) {
        [DecadeGemini() configureVisualTheme:(self.lastProxyVisualTheme ?: @"default")
                                    language:(self.lastProxyLanguage ?: @"en")];
    }
}

- (void)presentProxyPageInContainer:(NSView *)container tab:(NSString *)tab {
    if (!DecadeGemini() || !container) return;
    if ([(id)DecadeGemini() respondsToSelector:@selector(configureVisualTheme:language:)]) {
        [DecadeGemini() configureVisualTheme:(self.lastProxyVisualTheme ?: @"default")
                                    language:(self.lastProxyLanguage ?: @"en")];
    }
    if (tab.length > 0 && [(id)DecadeGemini() respondsToSelector:@selector(showIn:tab:)]) {
        [DecadeGemini() showIn:container tab:tab];
    } else {
        [DecadeGemini() showIn:container];
    }
    NSView *host = container.subviews.lastObject;
    if ([host.identifier isEqualToString:@"DecadeGeminiPage"]) {
        NSString *theme = self.lastProxyTheme;
        if ([theme isEqualToString:@"dark"]) {
            host.appearance = [NSAppearance appearanceNamed:NSAppearanceNameDarkAqua];
        } else if ([theme isEqualToString:@"light"]) {
            host.appearance = [NSAppearance appearanceNamed:NSAppearanceNameAqua];
        } else {
            host.appearance = nil;
        }
    }
}

- (void)showProxyWithURL:(NSString *)url {
    if (!DecadeGemini()) return;
    if ([self.surfaceMode isEqualToString:DecadeSurfaceModeDesktopFloating]) {
        if (!self.floatingPanel.isVisible) {
            [self showFloatingURL:url];
        }
        [self presentProxyPageInContainer:self.floatingPanel.contentView tab:nil];
        return;
    }
    if (!self.panel.isVisible) {
        [self showURL:url];
    }
    [self presentProxyPageInContainer:self.panel.contentView tab:nil];
}

#pragma mark - WKScriptMessageHandler

- (void)userContentController:(WKUserContentController *)userContentController
      didReceiveScriptMessage:(WKScriptMessage *)message {
    if ([message.name isEqualToString:@"decadeResize"]) {
        CGFloat next = self.height;
        id body = message.body;
        if ([body isKindOfClass:[NSNumber class]]) {
            next = [body doubleValue];
        } else if ([body isKindOfClass:[NSDictionary class]]) {
            id v = [(NSDictionary *)body objectForKey:@"height"];
            if ([v respondsToSelector:@selector(doubleValue)]) {
                next = [v doubleValue];
            }
        }
        [self applyHeight:next];
        return;
    }

    if ([message.name isEqualToString:@"decadeAction"]) {
        NSString *action = nil;
        id body = message.body;
        if ([body isKindOfClass:[NSString class]]) {
            action = (NSString *)body;
        } else if ([body isKindOfClass:[NSDictionary class]]) {
            id v = [(NSDictionary *)body objectForKey:@"action"];
            if ([v isKindOfClass:[NSString class]]) action = (NSString *)v;
        }
        if (![action isKindOfClass:[NSString class]]) return;

        if ([action isEqualToString:@"proxy_page"] || [action isEqualToString:@"proxy_status"] || [action isEqualToString:@"proxy_context"]) {
            WKWebView *source = [self webViewForUserContentController:userContentController];
            if (!source || !message.frameInfo.isMainFrame ||
                ![[self originForURL:message.frameInfo.request.URL] isEqualToString:self.popoverOrigin] ||
                ![[self originForURL:source.URL] isEqualToString:self.popoverOrigin]) return;
            [self applyProxyContextFromBody:body];
            if ([action isEqualToString:@"proxy_status"]) {
                [self syncProxyBadge:source];
            } else if ([action isEqualToString:@"proxy_page"] && [self isVisibleWebView:source]) {
                NSString *tab = nil;
                if ([body isKindOfClass:[NSDictionary class]] && [body[@"tab"] isKindOfClass:[NSString class]]) {
                    tab = (NSString *)body[@"tab"];
                }
                [self presentProxyPageInContainer:source.window.contentView tab:tab];
            }
            return;
        }
        if ([action isEqualToString:@"first_paint"]) {
            WKWebView *sourceWebView = [self webViewForUserContentController:userContentController];
            [self syncProxyBadge:sourceWebView];
            [self revealReadyWebView:sourceWebView];
            if ([self isVisibleWebView:sourceWebView]) {
                [self notifyPopoverShownIfReadyForWebView:sourceWebView];
            }
            decadePopoverDidPaintFirstFrame();
            return;
        }
        if ([action isEqualToString:@"close"]) {
            [self hide];
            return;
        }
        if ([action hasPrefix:@"copy_full_screenshot"]) {
            WKWebView *sourceWebView = [self webViewForUserContentController:userContentController];
            NSInteger seq = 0;
            NSRange colon = [action rangeOfString:@":"];
            if (colon.location != NSNotFound && colon.location + 1 < action.length) {
                NSString *suffix = [action substringFromIndex:(colon.location + 1)];
                seq = [suffix integerValue];
            }
            [self copyFullScreenshotToPasteboardForWebView:sourceWebView seq:seq];
            return;
        }
    }
}

@end

void decadePopoverConfigure(const char *cookieName, const char *cookieValue) {
    NSString *n = (cookieName != NULL) ? [NSString stringWithUTF8String:cookieName] : @"";
    NSString *v = (cookieValue != NULL) ? [NSString stringWithUTF8String:cookieValue] : @"";
    DecadeDispatchOnMain(^{
        [[DecadeMenubarPopover shared] configureCookie:n value:v];
    });
}

void decadePopoverShow(const char *url) {
    NSString *u = (url != NULL) ? [NSString stringWithUTF8String:url] : @"";
    DecadeDispatchOnMain(^{
        [[DecadeMenubarPopover shared] showURL:u];
    });
}

void decadePopoverShowProxy(const char *url) {
    NSString *u = (url != NULL) ? [NSString stringWithUTF8String:url] : @"";
    DecadeDispatchOnMain(^{
        [[DecadeMenubarPopover shared] showProxyWithURL:u];
    });
}

void decadePopoverPrewarm(const char *url) {
    NSString *u = (url != NULL) ? [NSString stringWithUTF8String:url] : @"";
    DecadeDispatchOnMain(^{
        [[DecadeMenubarPopover shared] prewarmPopoverURL:u];
    });
}

void decadePopoverSetSurfaceMode(const char *mode, const char *url) {
    NSString *m = (mode != NULL) ? [NSString stringWithUTF8String:mode] : @"";
    NSString *u = (url != NULL) ? [NSString stringWithUTF8String:url] : @"";
    DecadeDispatchOnMain(^{
        [[DecadeMenubarPopover shared] setSurfaceMode:m url:u];
    });
}

void decadePopoverInstallStatusClickFallback(const char *url) {
    NSString *u = (url != NULL) ? [NSString stringWithUTF8String:url] : @"";
    DecadeDispatchOnMain(^{
        [[DecadeMenubarPopover shared] installStatusClickFallback:u];
    });
}

void decadePopoverConfigureHotKey(const char *url, unsigned int keyCode, unsigned int modifiers) {
    NSString *u = (url != NULL) ? [NSString stringWithUTF8String:url] : @"";
    [[DecadeMenubarPopover shared] configureHotKeyWithURL:u keyCode:(UInt32)keyCode modifiers:(UInt32)modifiers];
}

int decadePopoverCanRegisterHotKey(unsigned int keyCode, unsigned int modifiers) {
    return [[DecadeMenubarPopover shared] canRegisterHotKeyWithKeyCode:(UInt32)keyCode modifiers:(UInt32)modifiers] ? 1 : 0;
}

void decadePopoverHide(void) {
    DecadeDispatchOnMain(^{
        [[DecadeMenubarPopover shared] hide];
    });
}

void decadePopoverShutdown(void) {
    DecadeDispatchOnMain(^{
        [[DecadeMenubarPopover shared] shutdown];
    });
}

int decadePopoverIsSupported(void) {
    Class wk = NSClassFromString(@"WKWebView");
    return wk != nil ? 1 : 0;
}
