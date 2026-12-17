// menubar_popover_darwin.h declares the C entry points used by the Go cgo
// bindings to drive the NSPanel + WKWebView popover. Keeping the surface
// tiny lets the Go runtime stay platform-agnostic and the Cocoa code stay
// in one .m file.

#ifndef DECADE_MENUBAR_POPOVER_H
#define DECADE_MENUBAR_POPOVER_H

#ifdef __cplusplus
extern "C" {
#endif

// decadePopoverConfigure registers the cookie name/value used to authenticate
// loopback requests issued by the WKWebView. Both arguments must be UTF-8
// nul-terminated strings; passing empty strings clears the credential.
void decadePopoverConfigure(const char *cookieName, const char *cookieValue);

// decadePopoverShow displays the popover and loads the supplied URL. If the
// popover is already visible, it is hidden instead, so the same call
// implements click-to-toggle behavior.
void decadePopoverShow(const char *url);

// decadePopoverShowProxy ensures the Toki surface is visible and opens the
// native Proxy management page directly.
void decadePopoverShowProxy(const char *url);

// decadePopoverPrewarm creates the hidden panel/WKWebView and starts loading
// the supplied local popover URL without presenting the panel.
void decadePopoverPrewarm(const char *url);

// decadePopoverSetSurfaceMode applies the current surface mode. "popover"
// hides the desktop floating panel and waits for an anchored click; "desktop_floating"
// hides the anchored popover and shows the persistent floating panel.
void decadePopoverSetSurfaceMode(const char *mode, const char *url);

// decadePopoverInstallStatusClickFallback installs a native click monitor that
// toggles the popover when Control Center status-item replicas do not invoke
// the status button action. Recognized native clicks are consumed so they do
// not also flow through the button action. Pass an empty URL to remove the monitor.
void decadePopoverInstallStatusClickFallback(const char *url);

// decadePopoverConfigureHotKey registers or clears the global shortcut that
// toggles the popover. Passing an empty URL or zero key/modifier clears it.
void decadePopoverConfigureHotKey(const char *url, unsigned int keyCode, unsigned int modifiers);

// decadePopoverCanRegisterHotKey checks whether a global shortcut can be
// registered without changing the currently active shortcut.
int decadePopoverCanRegisterHotKey(unsigned int keyCode, unsigned int modifiers);

// decadePopoverHide hides the popover if it is visible.
void decadePopoverHide(void);

// decadePopoverShutdown removes native monitors and hides all menubar surfaces.
void decadePopoverShutdown(void);

// decadePopoverIsSupported reports whether WKWebView is available on the
// current macOS version. Returns 1 on success, 0 otherwise.
int decadePopoverIsSupported(void);

#ifdef __cplusplus
}
#endif

#endif
