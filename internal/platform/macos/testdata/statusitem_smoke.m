// Exercise the production status-item implementation in a real AppKit loop.
// Run with scripts/check_menubar.sh in a logged-in macOS desktop session.
#import "../statusitem_darwin.m"
#include <assert.h>

static int opened = 0;
static int refreshed = 0;
static int menusOpened = 0;
static int menusClosed = 0;
static int terminated = 0;

@interface DecadeMenuSmokeDelegate : NSObject <NSMenuDelegate>
@end

@implementation DecadeMenuSmokeDelegate
- (void)menuWillOpen:(NSMenu *)menu {
    menusOpened++;
    NSInteger index = [menu indexOfItemWithTitle:@"Restart Toki"];
    assert(index >= 0 && index + 1 == [menu indexOfItemWithTitle:@"Quit Toki"]);
    assert([menu itemAtIndex:index].action == @selector(restart:));
    assert([menu itemAtIndex:index].enabled);
    // Menu tracking runs a nested event loop and can suspend the main queue.
    // Schedule dismissal in its run-loop mode so this test needs no user input.
    NSTimer *dismiss = [NSTimer timerWithTimeInterval:0.1 repeats:NO block:^(NSTimer *timer) {
        [menu cancelTracking];
    }];
    [[NSRunLoop mainRunLoop] addTimer:dismiss forMode:NSEventTrackingRunLoopMode];
}
- (void)menuDidClose:(NSMenu *)menu {
    menusClosed++;
    [DecadeMenubarOwner menuDidClose:menu];
    assert(decadeMenubarStatusItem().menu == nil);
    [menu performActionForItemAtIndex:[menu indexOfItemWithTitle:@"Restart Toki"]];
}
@end

static DecadeMenuSmokeDelegate *menuDelegate;

void decadePopoverShow(const char *url) {
    assert(strcmp(url, "http://127.0.0.1/statusitem-smoke") == 0);
    opened++;
}

void decadePopoverShowProxy(const char *url) {
    (void)url;
}

void decadePopoverShutdown(void) {}

void decadeMenubarWillTerminate(void) {
    terminated++;
    assert(opened == 1 && refreshed == 1);
    assert(menusOpened == 1 && menusClosed == 1);
    if (terminated == 1) puts("native menu bar smoke test passed");
}

void decadeMenubarRefreshRequested(void) {
    refreshed++;
}

void decadeMenubarReady(void) {
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC / 4), dispatch_get_main_queue(), ^{
        NSStatusItem *item = decadeMenubarStatusItem();
        assert([[NSBundle mainBundle].bundleIdentifier isEqualToString:@"io.github.decade-app.menubar-smoke"]);
        assert(item != nil && item.isVisible);
        assert(item.button.image.isTemplate);
        assert(NSEqualSizes(item.button.image.size, NSMakeSize(20, 20)));
        assert(item.button.subviews.count == 0);
        assert([item.autosaveName isEqualToString:@"Decade"]);
        assert([item.button.accessibilityLabel isEqualToString:@"Toki"]);
        assert([item.button.accessibilityIdentifier isEqualToString:@"Decade"]);

        decadeMenubarSetTitle("42K");
        assert(decadeMenubarStatusItem() == item);
        assert([item.autosaveName isEqualToString:@"Decade"]);
        assert([item.button.title isEqualToString:@"42K"]);
        assert(item.button.imagePosition == NSImageLeft);
        assert(item.button.image.isTemplate);
        assert(NSEqualSizes(item.button.image.size, NSMakeSize(23, 20)));
        NSBitmapImageRep *rep = (NSBitmapImageRep *)item.button.image.representations.firstObject;
        assert(rep.pixelsWide == 46 && rep.pixelsHigh == 40);
        BOOL hasInk = NO;
        for (NSInteger y = 0; y < rep.pixelsHigh; y++) {
            for (NSInteger x = 0; x < rep.pixelsWide; x++) {
                CGFloat alpha = [rep colorAtX:x y:y].alphaComponent;
                if (x >= 40) assert(alpha == 0);
                if (alpha > 0.8) hasInk = YES;
            }
        }
        assert(hasInk);
        decadeMenubarSetTitle("");
        assert(item.button.imagePosition == NSImageOnly);
        assert(NSEqualSizes(item.button.image.size, NSMakeSize(20, 20)));

        decadeMenubarSetRefreshing(1);
        assert(!DecadeMenubarOwner.refreshItem.enabled);
        decadeMenubarSetRefreshing(0);
        assert(DecadeMenubarOwner.refreshItem.enabled);
        [DecadeMenubarOwner refresh:nil];
        // Target/action must work without an overlay view or mouse monitor.
        [item.button performClick:nil];
        assert(opened == 1 && refreshed == 1);

        printf("status item: %s; button: %s; subviews: %lu; frame: %s\n",
            NSStringFromClass(item.class).UTF8String,
            NSStringFromClass(item.button.class).UTF8String,
            (unsigned long)item.button.subviews.count,
            NSStringFromRect(item.button.window.frame).UTF8String);
        menuDelegate = [[DecadeMenuSmokeDelegate alloc] init];
        DecadeMenubarOwner.menu.delegate = menuDelegate;
        [DecadeMenubarOwner showContextMenu];
    });
}

int main(int argc, const char *argv[]) {
    @autoreleasepool {
        if (argc == 1) {
            // The restarted test bundle must not enter the menu test again.
            NSString *dir = NSBundle.mainBundle.bundlePath.stringByDeletingLastPathComponent;
            NSString *marker = [dir stringByAppendingPathComponent:@"restarted"];
            assert([@"ok" writeToFile:marker atomically:YES encoding:NSUTF8StringEncoding error:nil]);
            return 0;
        }
        assert(argc == 2);
        NSData *icon = [NSData dataWithContentsOfFile:[NSString stringWithUTF8String:argv[1]]];
        assert(icon.length > 0);
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 5 * NSEC_PER_SEC), dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
            fputs("native menu did not complete within five seconds\n", stderr);
            abort();
        });
        decadeMenubarRun(icon.bytes, icon.length, "", "http://127.0.0.1/statusitem-smoke");
        assert(menusOpened == 1 && menusClosed == 1);
        assert(terminated >= 1);
        assert(decadeMenubarStatusItem() == nil);
        puts("native menu bar smoke test passed");
    }
    return 0;
}
