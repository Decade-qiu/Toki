#ifndef DECADE_STATUSITEM_H
#define DECADE_STATUSITEM_H

#include <stddef.h>

void decadeMenubarRun(const void *icon, size_t iconLength, const char *title, const char *url);
int decadeGeminiDiagnostic(void);
void decadeMenubarQuit(void);
void decadeMenubarSetTitle(const char *title);
void decadeMenubarSetRefreshing(int refreshing);

#ifdef __OBJC__
@class NSStatusItem;
// Main-thread-only access to the single, retained status item.
NSStatusItem *decadeMenubarStatusItem(void);
#endif

#endif
