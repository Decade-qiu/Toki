#pragma once
#import <Cocoa/Cocoa.h>

// The Swift object is linked into the app and the native CLI builds. Resolve
// the class lazily so plain Go tests and the menu smoke harness stay standalone.
@protocol DecadeGeminiAPI
+ (int)runDiagnostic;
+ (void)boot;
+ (NSInteger)stateCode;
+ (void)toggleProxy;
+ (void)configureVisualTheme:(NSString *)visualTheme language:(NSString *)language;
+ (void)showIn:(NSView *)container;
+ (void)showIn:(NSView *)container tab:(NSString *)tab;
+ (void)hidePage;
+ (void)shutdown;
@end
static inline Class<DecadeGeminiAPI> DecadeGemini(void) {
    return (Class<DecadeGeminiAPI>)NSClassFromString(@"DecadeGeminiController");
}

