#import <Foundation/Foundation.h>

/// What the app's AppDelegate calls at launch (the pod's Swift header isn't
/// visible to the app target, so it goes through here).
@interface NosNativeSetup : NSObject
/// Registers the background task for files kept on the phone and camera upload.
+ (void)registerBackgroundTask;
@end
