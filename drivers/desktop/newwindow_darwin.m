#import <AppKit/AppKit.h>
#import <WebKit/WebKit.h>
#import <objc/runtime.h>
#include "newwindow_darwin.h"

typedef void (*WillOpenMenu)(id, SEL, NSMenu *, NSEvent *);
static WillOpenMenu willOpenMenu;

static void withoutNewWindows(id self, SEL command, NSMenu *menu, NSEvent *event) {
	willOpenMenu(self, command, menu, event);
	for (NSMenuItem *item in menu.itemArray.copy) {
		if ([item.identifier hasPrefix:@"WKMenuItemIdentifierOpen"] && [item.identifier hasSuffix:@"InNewWindow"]) {
			[menu removeItem:item];
		}
	}
	while (menu.itemArray.firstObject.isSeparatorItem) {
		[menu removeItemAtIndex:0];
	}
}

void scvDropNewWindowMenuItems(void) {
	SEL selector = @selector(willOpenMenu:withEvent:);
	Method method = class_getInstanceMethod(WKWebView.class, selector);
	willOpenMenu = (WillOpenMenu)method_getImplementation(method);
	class_replaceMethod(WKWebView.class, selector, (IMP)withoutNewWindows, method_getTypeEncoding(method));
}
