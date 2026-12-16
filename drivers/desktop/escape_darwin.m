#import <AppKit/AppKit.h>
#import <objc/runtime.h>
#include "escape_darwin.h"

static void ignoreCancel(id self, SEL command, id sender) {}

void scvKeepPanelOnEscape(void) {
	Class panel = NSClassFromString(@"WebviewPanel");
	if (panel == Nil) {
		return;
	}
	class_replaceMethod(panel, @selector(cancelOperation:), (IMP)ignoreCancel, "v@:@");
}
