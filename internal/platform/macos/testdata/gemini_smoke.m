// Local fixture only. No network configuration is changed by this test.
#import "../popover_darwin.m"
#include <assert.h>

NSStatusItem *decadeMenubarStatusItem(void) { return nil; }
void decadePopoverNavigationDidFinish(void) {}
void decadePopoverDidPaintFirstFrame(void) {}

@interface TestPopover : DecadeMenubarPopover
@end
@implementation TestPopover
- (BOOL)isVisibleWebView:(WKWebView *)web { return web == self.webView || web == self.floatingWebView; }
- (void)saveFloatingFrame {}
@end

static void spin(double seconds) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:seconds];
    while (deadline.timeIntervalSinceNow > 0)
        [[NSRunLoop currentRunLoop] runMode:NSDefaultRunLoopMode beforeDate:deadline];
}
static void capture(NSView *v, NSString *path) {
    [v layoutSubtreeIfNeeded];
    NSBitmapImageRep *rep = [v bitmapImageRepForCachingDisplayInRect:v.bounds];
    [v cacheDisplayInRect:v.bounds toBitmapImageRep:rep];
    assert([[rep representationUsingType:NSBitmapImageFileTypePNG properties:@{}] writeToFile:path atomically:YES]);
}
// Inline the shipped markup, styles and scripts without a live account or server.
static NSString *asset(NSString *name) {
    NSString *value = [NSString stringWithContentsOfFile:[@"ui/assets" stringByAppendingPathComponent:name]
        encoding:NSUTF8StringEncoding error:NULL];
    assert(value.length > 0);
    return value;
}

static NSString *fixture(BOOL legacy) {
    NSString *page = asset(legacy ? @"legacy.html" : @"index.html");
    for (NSString *sheet in @[legacy ? @"legacy.css" : @"styles.css", @"gemini.css"]) {
        NSString *link = [NSString stringWithFormat:@"<link rel=\"stylesheet\" href=\"./%@\" />", sheet];
        page = [page stringByReplacingOccurrencesOfString:link
            withString:[NSString stringWithFormat:@"<style>%@</style>",asset(sheet)]];
    }
    for (NSString *name in @[@"quota-cards.js", legacy ? @"legacy.js" : @"app.js", @"gemini.js"]) {
        NSString *tag = [NSString stringWithFormat:@"<script src=\"./%@\"></script>", name];
        page = [page stringByReplacingOccurrencesOfString:tag
            withString:[NSString stringWithFormat:@"<script>%@</script>",asset(name)]];
    }
    return [page stringByReplacingOccurrencesOfString:@"<head>" withString:
        @"<head><meta http-equiv='Content-Security-Policy' content=\"default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:\">"
        "<script>window.fetch=async()=>new Response('{}',{status:200});</script>"];
}

int main(int argc, char **argv) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        assert(DecadeGemini() != nil);
        for (NSString *sel in @[@"runDiagnostic", @"boot", @"stateCode", @"toggleProxy", @"configureVisualTheme:language:", @"showIn:", @"showIn:tab:", @"hidePage", @"shutdown"]) {
            if (![(id)DecadeGemini() respondsToSelector:NSSelectorFromString(sel)]) {
                NSLog(@"Missing selector %@", sel); return 2;
            }
        }
        // Ignore preferences from an earlier independent menu app during this fixture.
        [[NSUserDefaults standardUserDefaults] registerDefaults:@{@"GeminiProxy.follow":@NO}];
        [DecadeGemini() boot];
        assert([DecadeGemini() stateCode] == 0);
        TestPopover *popover = [TestPopover new];
        [popover setupIfNeeded];
        popover.popoverOrigin = @"http://127.0.0.1:23001";
        [popover setupFloatingIfNeeded];
        for (int variant = 0; variant < 2; variant++) {
            WKWebView *web = variant ? popover.floatingWebView : popover.webView;
            NSPanel *panel = variant ? popover.floatingPanel : popover.panel;
            [panel setContentSize:NSMakeSize(372, 600)];
            [web loadHTMLString:fixture(variant) baseURL:[NSURL URLWithString:popover.popoverOrigin]];
            for (int i=0; i<60 && web.isLoading; i++) spin(0.1);
            spin(0.4);
            __block BOOL activated = NO;
            NSString *check = @"(() => {const b=document.querySelector('#gemini-proxy-entry');"
                "if(!b || b.hidden || b.dataset.status!=='0' || !b.offsetHeight || b.offsetWidth>innerWidth) return false;"
                "if (!document.querySelector('[data-region=providers]'))return false;"
                "if (b.closest('.menubar-header') === null || b.getBoundingClientRect().right > innerWidth) return false;"
                "const detail = document.querySelector('[data-view=detail]');"
                "if (detail) {"
                " detail.click();"
                " if (detail.getAttribute('aria-pressed') !== 'true' || document.querySelector('.tokens-strip').offsetHeight) return false;"
                " document.querySelector('[data-view=overview]').click();"
                " if (detail.getAttribute('aria-pressed') !== 'false') return false;"
                "}"
                "document.documentElement.dataset.theme = 'light';"
                "document.documentElement.dataset.visualTheme = 'cobalt';"
                "document.documentElement.lang = 'zh';"
                "if (document.documentElement.dataset.proxyAvailable !== '1') return false;"
                "b.click(); return true;})()";
            [web evaluateJavaScript:check completionHandler:^(id result, NSError *err) {
                activated = [result boolValue];
                if (!activated) NSLog(@"Web fixture failed (%d): %@", variant, err);
            }];
            for (int i=0; i<40 && !activated; i++) spin(0.1);
            assert(activated);
            spin(0.25);
            NSView *container = panel.contentView;
            NSView *host = container.subviews.lastObject;
            assert([host.identifier isEqualToString:@"DecadeGeminiPage"]);
            assert([host.appearance.name isEqualToString:NSAppearanceNameAqua]);
            for (NSNumber *height in (variant ? @[@420] : @[@600, @420, @270])) {
                [panel setContentSize:NSMakeSize(variant ? 320 : 372, height.doubleValue)];
                spin(0.18);
                assert(NSEqualRects(container.bounds,host.frame));
                capture(host, [NSString stringWithFormat:@"bin/native/%@-%@.png",variant?@"floating":@"preview",height]);
            }
            [DecadeGemini() hidePage];
            assert(host.superview == nil);
            assert(web.superview == container);
        }
        [DecadeGemini() shutdown];
        puts("PASS: WebKit entry, AppKit bridge, adaptive SwiftUI page, back to original WebView");
    }
    return 0;
}


