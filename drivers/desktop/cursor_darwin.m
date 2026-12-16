#import <AppKit/AppKit.h>
#include "cursor_darwin.h"

void scvShowArrowCursor(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[[NSCursor arrowCursor] set];
	});
}
