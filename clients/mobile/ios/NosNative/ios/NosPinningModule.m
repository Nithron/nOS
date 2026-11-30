#import <React/RCTBridgeModule.h>
#import "NosNative-Swift.h"

/// src/native/pinning.ts on iOS: which key a host must present (NosPins).
@interface NosPinningModule : NSObject <RCTBridgeModule>
@end

@implementation NosPinningModule

RCT_EXPORT_MODULE(NosPinning)

+ (BOOL)requiresMainQueueSetup
{
  return NO;
}

RCT_EXPORT_METHOD(setPin : (NSString *)host pinHex : (NSString *)pin resolve : (RCTPromiseResolveBlock)resolve reject : (RCTPromiseRejectBlock)reject)
{
  [[NosPins shared] setPin:host :pin];
  resolve(nil);
}

RCT_EXPORT_METHOD(clearPin : (NSString *)host resolve : (RCTPromiseResolveBlock)resolve reject : (RCTPromiseRejectBlock)reject)
{
  [[NosPins shared] clearPin:host];
  resolve(nil);
}

RCT_EXPORT_METHOD(clearAll : (RCTPromiseResolveBlock)resolve reject : (RCTPromiseRejectBlock)reject)
{
  [[NosPins shared] clearAll];
  resolve(nil);
}

@end
