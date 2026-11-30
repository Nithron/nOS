#import "NosNativeSetup.h"
#import "NosNative-Swift.h"

@implementation NosNativeSetup

+ (void)registerBackgroundTask
{
  [NosOfflineHost registerBackgroundTask];
}

@end
