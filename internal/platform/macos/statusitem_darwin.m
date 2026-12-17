// Standard AppKit status items are published by Control Center on macOS 27.
// Keep their button standard, without custom overlay views, so the system can
// publish its image and target/action without relying on local view hosting.
#import <Cocoa/Cocoa.h>
#import "statusitem_darwin.h"
#import "popover_darwin.h"
#import "gemini_darwin.h"
#include <stdlib.h>
#include <string.h>

extern void decadeMenubarReady(void);
extern void decadeMenubarRefreshRequested(void);
extern void decadeMenubarWillTerminate(void);

static NSString * const DecadeStatusItemAutosaveName = @"Decade";

@interface DecadeMenubarDelegate : NSObject <NSApplicationDelegate, NSMenuDelegate>
@property (nonatomic, strong) NSStatusItem *statusItem;
@property (nonatomic, strong) NSMenu *menu;
@property (nonatomic, strong) NSMenuItem *refreshItem;
@property (nonatomic, strong) NSMenuItem *proxyManageItem;
@property (nonatomic, strong) NSMenuItem *proxyItem;
@property (nonatomic, strong) NSMenuItem *restartItem;
@property (nonatomic, strong) NSImage *icon;
@property (nonatomic, strong) NSImage *iconWithTitle;
@property (nonatomic, copy) NSString *title;
@property (nonatomic, copy) NSString *url;
@property (nonatomic, assign) BOOL stopping;
@end

static DecadeMenubarDelegate *DecadeMenubarOwner;

static void DecadeMenubarOnMain(dispatch_block_t block) {
    if ([NSThread isMainThread]) block();
    else dispatch_async(dispatch_get_main_queue(), block);
}

// AppKit controls the space between the image and the title. Add a trailing
// inset to the template bitmap only when there is text, keeping the title
// itself and the centered icon-only layout unchanged.
static NSImage *TokiStatusIcon(NSImage *source, BOOL withTitle) {
    const NSInteger side = 20;
    const NSInteger width = side + (withTitle ? 3 : 0);
    NSBitmapImageRep *rep = [[NSBitmapImageRep alloc]
        initWithBitmapDataPlanes:NULL pixelsWide:width * 2 pixelsHigh:side * 2
        bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO
        colorSpaceName:NSDeviceRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
    CGImageRef glyph = [source CGImageForProposedRect:NULL context:nil hints:nil];
    if (!glyph || !rep) return nil;
    CGContextRef ctx = [NSGraphicsContext graphicsContextWithBitmapImageRep:rep].CGContext;
    CGContextClearRect(ctx, CGRectMake(0, 0, width * 2, side * 2));
    CGContextSetInterpolationQuality(ctx, kCGInterpolationHigh);
    CGContextDrawImage(ctx, CGRectMake(0, 0, side * 2, side * 2), glyph);
    rep.size = NSMakeSize(width, side);
    NSImage *icon = [[NSImage alloc] initWithSize:rep.size];
    [icon addRepresentation:rep];
    icon.template = YES;
    return icon;
}

@implementation DecadeMenubarDelegate

- (void)updateButtonTitle:(NSString *)title {
    NSStatusBarButton *button = self.statusItem.button;
    NSImage *icon = title.length ? self.iconWithTitle : self.icon;
    if (button.image != icon) button.image = icon;
    button.title = title;
    button.imagePosition = icon == nil ? NSNoImage : (title.length ? NSImageLeft : NSImageOnly);
}

- (void)applicationDidFinishLaunching:(NSNotification *)notification {
    // Create one item, once the application has launched. Its identity stays
    // constant even when the optional usage title changes or the app relaunches.
    self.statusItem = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
    self.statusItem.autosaveName = DecadeStatusItemAutosaveName;
    self.statusItem.behavior = 0;
    self.statusItem.visible = YES;

    NSStatusBarButton *button = self.statusItem.button;
    [self updateButtonTitle:self.title];
    button.toolTip = @"Toki · Local AI activity";
    button.identifier = DecadeStatusItemAutosaveName;
    button.accessibilityIdentifier = DecadeStatusItemAutosaveName;
    button.accessibilityLabel = @"Toki";
    button.target = self;
    button.action = @selector(statusItemClicked:);
    [button sendActionOn:NSEventMaskLeftMouseUp | NSEventMaskRightMouseUp];

    self.menu = [[NSMenu alloc] initWithTitle:@"Toki"];
    self.menu.delegate = self;
    self.menu.autoenablesItems = NO;
    [self addMenuItem:@"Open Toki" action:@selector(openPopover:)];
    self.refreshItem = [self addMenuItem:@"Refresh Local Data" action:@selector(refresh:)];
    [self.menu addItem:[NSMenuItem separatorItem]];
    if (DecadeGemini()) {
        self.proxyManageItem = [self addMenuItem:@"Proxy Management…" action:@selector(openProxyManager:)];
        self.proxyItem = [self addMenuItem:@"Gemini Proxy" action:@selector(toggleGemini:)];
        [self.menu addItem:[NSMenuItem separatorItem]];
        [DecadeGemini() boot];
    }
    self.restartItem = [self addMenuItem:@"Restart Toki" action:@selector(restart:)];
    [self addMenuItem:@"Quit Toki" action:@selector(quit:)];
    NSLog(@"Toki menu bar initialized: bundle=%@ version=%@ item=%@ class=%@",
        [NSBundle mainBundle].bundleIdentifier,
        [[NSBundle mainBundle] objectForInfoDictionaryKey:@"CFBundleShortVersionString"],
        self.statusItem.autosaveName, NSStringFromClass(self.statusItem.class));
    decadeMenubarReady();
}

- (NSMenuItem *)addMenuItem:(NSString *)title action:(SEL)action {
    NSMenuItem *item = [[NSMenuItem alloc] initWithTitle:title action:action keyEquivalent:@""];
    item.target = self;
    [self.menu addItem:item];
    return item;
}

- (void)statusItemClicked:(id)sender {
    NSEvent *event = NSApp.currentEvent;
    if ((event.modifierFlags & NSEventModifierFlagCommand) != 0) return;
    if (event.type == NSEventTypeRightMouseUp || (event.modifierFlags & NSEventModifierFlagControl) != 0) {
        [self showContextMenu];
        return;
    }
    [self openPopover:sender];
}

- (void)openProxyManager:(id)sender {
    decadePopoverShowProxy(self.url.UTF8String);
}

- (void)toggleGemini:(id)sender {
    [DecadeGemini() toggleProxy];
}

- (void)showContextMenu {
    NSInteger status = [DecadeGemini() stateCode];
    self.proxyItem.enabled = status != 2;
    self.restartItem.enabled = status != 2 && !self.stopping;
    self.proxyItem.title = status == 1 || status == 4 ? @"Stop Gemini Proxy" :
        status == 2 ? @"Gemini Proxy…" : @"Start Gemini Proxy";
    // Use the status item's menu path so AppKit positions it in the
    // published menu bar, including replicas on secondary displays.
    self.statusItem.menu = self.menu;
    [self.statusItem.button performClick:nil];
}

- (void)menuDidClose:(NSMenu *)menu {
    self.statusItem.menu = nil;
}

- (void)openPopover:(id)sender {
    decadePopoverShow(self.url.UTF8String);
}

- (void)refresh:(id)sender {
    decadeMenubarRefreshRequested();
}

- (void)restart:(id)sender {
    NSInteger status = [DecadeGemini() stateCode];
    if (self.stopping || status == 2) return;

    // Wait for the old PID to exit before reopening this exact copy. In
    // particular, the proxy must finish removing its rules before --start.
    NSBundle *bundle = NSBundle.mainBundle;
    NSString *executable = bundle.executablePath;
    if (!executable || ![NSFileManager.defaultManager isExecutableFileAtPath:executable]) {
        NSAlert *alert = [[NSAlert alloc] init];
        alert.messageText = @"Cannot restart Toki";
        alert.informativeText = @"The application could not be found at its original location.";
        [alert runModal];
        return;
    }
    BOOL bundled = [bundle.bundlePath.pathExtension.lowercaseString isEqualToString:@"app"];
    NSMutableArray *args = [@[@"-c",
        @"while kill -0 \"$1\" 2>/dev/null; do /bin/sleep 0.1; done; shift; exec \"$@\"",
        @"toki-restart", @(NSProcessInfo.processInfo.processIdentifier).stringValue] mutableCopy];
    if (bundled) [args addObjectsFromArray:@[@"/usr/bin/open", @"-g", @"-n", bundle.bundlePath]];
    else [args addObject:executable];
    if (status == 1 || status == 4) {
        if (bundled) [args addObject:@"--args"];
        [args addObject:@"--start"];
    }

    NSTask *launcher = [[NSTask alloc] init];
    launcher.executableURL = [NSURL fileURLWithPath:@"/bin/sh"];
    launcher.arguments = args;
    NSMutableDictionary *environment = NSProcessInfo.processInfo.environment.mutableCopy;
    [environment removeObjectForKey:@"DECADE_GEMINI_START"];
    launcher.environment = environment;
    NSError *error = nil;
    if (![launcher launchAndReturnError:&error]) {
        [[NSAlert alertWithError:error] runModal];
        return;
    }
    decadeMenubarQuit();
}

- (void)quit:(id)sender {
    decadeMenubarQuit();
}

- (void)applicationWillTerminate:(NSNotification *)notification {
    [DecadeGemini() shutdown];
    // Allow system logout/restart to proceed while stopping the local server.
    decadeMenubarWillTerminate();
}

@end

NSStatusItem *decadeMenubarStatusItem(void) {
    return DecadeMenubarOwner.statusItem;
}

void decadeMenubarRun(const void *icon, size_t iconLength, const char *title, const char *url) {
    @autoreleasepool {
        NSApplication *app = [NSApplication sharedApplication];
        [app setActivationPolicy:NSApplicationActivationPolicyAccessory];
        DecadeMenubarOwner = [[DecadeMenubarDelegate alloc] init];
        if (icon != NULL && iconLength > 0) {
            NSData *data = [NSData dataWithBytes:icon length:iconLength];
            NSImage *source = [[NSImage alloc] initWithData:data];
            DecadeMenubarOwner.icon = TokiStatusIcon(source, NO);
            DecadeMenubarOwner.iconWithTitle = TokiStatusIcon(source, YES);
        }
        DecadeMenubarOwner.title = title == NULL ? @"" : [NSString stringWithUTF8String:title];
        DecadeMenubarOwner.url = url == NULL ? @"" : [NSString stringWithUTF8String:url];
        app.delegate = DecadeMenubarOwner;
        // Go owns main(), so enter through AppKit's application bootstrap
        // explicitly. Together with NSPrincipalClass and the embedded plist,
        // this registers the executable as the same Cocoa app as its bundle.
        NSArray<NSString *> *arguments = [NSProcessInfo processInfo].arguments;
        int argc = (int)arguments.count;
        const char **argv = calloc((size_t)argc + 1, sizeof(char *));
        for (int i = 0; i < argc; i++) argv[i] = strdup(arguments[(NSUInteger)i].UTF8String);
        NSApplicationMain(argc, argv);
        for (int i = 0; i < argc; i++) free((void *)argv[i]);
        free(argv);
        decadeMenubarWillTerminate();
        decadePopoverShutdown();
        [[NSStatusBar systemStatusBar] removeStatusItem:DecadeMenubarOwner.statusItem];
        app.delegate = nil;
        DecadeMenubarOwner = nil;
    }
}

int decadeGeminiDiagnostic(void) {
    @autoreleasepool {
        if (!DecadeGemini()) return 2;
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        return [DecadeGemini() runDiagnostic];
    }
}

void decadeMenubarQuit(void) {
    DecadeMenubarOnMain(^{
        if (DecadeMenubarOwner == nil || DecadeMenubarOwner.stopping) return;
        DecadeMenubarOwner.stopping = YES;
        [DecadeGemini() shutdown];
        // NSApplicationMain may exit the process when its loop ends. Run the
        // Go cleanup before stopping, rather than relying on Run returning.
        decadeMenubarWillTerminate();
        [NSApp stop:nil];
        // Wake the event loop after stop, allowing Run to return immediately.
        NSEvent *wake = [NSEvent otherEventWithType:NSEventTypeApplicationDefined
            location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0
            context:nil subtype:0 data1:0 data2:0];
        [NSApp postEvent:wake atStart:YES];
    });
}

void decadeMenubarSetTitle(const char *title) {
    NSString *value = title == NULL ? @"" : [NSString stringWithUTF8String:title];
    DecadeMenubarOnMain(^{
        [DecadeMenubarOwner updateButtonTitle:value];
    });
}

void decadeMenubarSetRefreshing(int refreshing) {
    DecadeMenubarOnMain(^{
        DecadeMenubarOwner.refreshItem.enabled = refreshing == 0;
        DecadeMenubarOwner.statusItem.button.toolTip = refreshing
            ? @"Toki · Refreshing local activity…" : @"Toki · Local AI activity";
    });
}
