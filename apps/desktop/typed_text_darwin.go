package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation
#import <Foundation/Foundation.h>

static void registerLiteralPunctuation(void) {
	[[NSUserDefaults standardUserDefaults] registerDefaults:@{
		@"WebAutomaticDashSubstitutionEnabled": @NO,
		@"WebAutomaticQuoteSubstitutionEnabled": @NO,
	}];
}
*/
import "C"

// WebKit otherwise follows the system setting for smart punctuation, which turns a typed
// "--flag" into "—flag". It reads these once, when the first web view is created.
func keepTypedPunctuation() {
	C.registerLiteralPunctuation()
}
