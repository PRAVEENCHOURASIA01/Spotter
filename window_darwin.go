package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

static void hideFullScreenBar(void) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[[NSNotificationCenter defaultCenter] addObserverForName:NSWindowDidEnterFullScreenNotification object:nil queue:nil usingBlock:^(NSNotification *note) {
			for (NSWindow *window in NSApp.windows) {
				if (![window.className isEqualToString:@"NSToolbarFullScreenWindow"]) continue;
				// macOS shows this window again each time, but leaves what is inside it hidden.
				window.contentView.hidden = YES;
				window.opaque = NO;
				window.backgroundColor = NSColor.clearColor;
				window.hasShadow = NO;
				window.ignoresMouseEvents = YES;
			}
		}];
	});
}
*/
import "C"

// In full screen macOS slides down a bar with the window buttons when the pointer touches the top. The sidebar already has
// them there, and the bar would cover the search box.
func hideFullScreenBar() { C.hideFullScreenBar() }
