#import "AppDelegate.h"

#import <RCTAppDelegate+Protected.h>

#import <React/RCTBundleURLProvider.h>
#import <React/RCTDataRequestHandler.h>
#import <React/RCTFileRequestHandler.h>
#import <React/RCTNetworking.h>
#import <NosNative/NosHTTPRequestHandler.h>
#import <NosNative/NosNativeSetup.h>

@implementation AppDelegate

- (BOOL)application:(UIApplication *)application didFinishLaunchingWithOptions:(NSDictionary *)launchOptions
{
  self.moduleName = @"NithronSync";
  // You can add your custom initial props in the dictionary below.
  // They will be passed down to the ViewController used by React Native.
  self.initialProps = @{};
  // Files kept on the phone and camera upload, in the background.
  [NosNativeSetup registerBackgroundTask];

  return [super application:application didFinishLaunchingWithOptions:launchOptions];
}

// React Native's networking with the pinned-key handler first, so fetch
// trusts the paired nOS by its key (NosHTTPRequestHandler).
- (id<RCTTurboModule>)getModuleInstanceFromClass:(Class)moduleClass
{
  if (moduleClass == RCTNetworking.class) {
    return (id<RCTTurboModule>)[[RCTNetworking alloc] initWithHandlersProvider:^NSArray<id<RCTURLRequestHandler>> *(RCTModuleRegistry *moduleRegistry) {
      return @[
        [NosHTTPRequestHandler new],
        [RCTDataRequestHandler new],
        [RCTFileRequestHandler new],
        [moduleRegistry moduleForName:"BlobModule"],
      ];
    }];
  }
  return [super getModuleInstanceFromClass:moduleClass];
}

- (NSURL *)sourceURLForBridge:(RCTBridge *)bridge
{
  return [self bundleURL];
}

- (NSURL *)bundleURL
{
#if DEBUG
  return [[RCTBundleURLProvider sharedSettings] jsBundleURLForBundleRoot:@"index"];
#else
  return [[NSBundle mainBundle] URLForResource:@"main" withExtension:@"jsbundle"];
#endif
}

@end
