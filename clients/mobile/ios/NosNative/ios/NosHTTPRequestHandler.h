#import <Foundation/Foundation.h>
#import <React/RCTURLRequestHandler.h>

/// React Native's HTTP handler with the pinned-key check (NosPins): the
/// AppDelegate puts it before RCTHTTPRequestHandler in RCTNetworking, so
/// fetch and XMLHttpRequest trust the paired nOS by its key. Redirects are
/// not followed, as on Android (a refresh token must not reach another host).
@interface NosHTTPRequestHandler : NSObject <RCTURLRequestHandler, NSURLSessionDataDelegate>
@end
