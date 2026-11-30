#import "NosHTTPRequestHandler.h"

#import <React/RCTNetworking.h>
#import "NosNative-Swift.h"

@implementation NosHTTPRequestHandler {
  NSMapTable<NSURLSessionTask *, id<RCTURLRequestDelegate>> *_delegates;
  NSURLSession *_session;
  NSLock *_lock;
}

RCT_EXPORT_MODULE()

- (instancetype)init
{
  if (self = [super init]) {
    _delegates = [NSMapTable strongToStrongObjectsMapTable];
    _lock = [NSLock new];
  }
  return self;
}

- (BOOL)canHandleRequest:(NSURLRequest *)request
{
  NSString *scheme = request.URL.scheme.lowercaseString;
  return [scheme isEqualToString:@"http"] || [scheme isEqualToString:@"https"];
}

// Before React Native's own HTTP handler (priority 0).
- (float)handlerPriority
{
  return 1;
}

- (NSURLSession *)session
{
  if (!_session) {
    NSURLSessionConfiguration *config = [NSURLSessionConfiguration defaultSessionConfiguration];
    config.HTTPShouldSetCookies = YES;
    config.HTTPCookieAcceptPolicy = NSHTTPCookieAcceptPolicyAlways;
    config.HTTPCookieStorage = [NSHTTPCookieStorage sharedHTTPCookieStorage];
    _session = [NSURLSession sessionWithConfiguration:config delegate:self delegateQueue:nil];
  }
  return _session;
}

- (NSURLSessionDataTask *)sendRequest:(NSURLRequest *)request withDelegate:(id<RCTURLRequestDelegate>)delegate
{
  NSURLSessionDataTask *task = [[self session] dataTaskWithRequest:request];
  [_lock lock];
  [_delegates setObject:delegate forKey:task];
  [_lock unlock];
  [task resume];
  return task;
}

- (void)cancelRequest:(NSURLSessionDataTask *)task
{
  [task cancel];
  [_lock lock];
  [_delegates removeObjectForKey:task];
  [_lock unlock];
}

- (id<RCTURLRequestDelegate>)delegateFor:(NSURLSessionTask *)task
{
  [_lock lock];
  id<RCTURLRequestDelegate> d = [_delegates objectForKey:task];
  [_lock unlock];
  return d;
}

- (void)URLSession:(NSURLSession *)session
    didReceiveChallenge:(NSURLAuthenticationChallenge *)challenge
      completionHandler:(void (^)(NSURLSessionAuthChallengeDisposition, NSURLCredential *))completionHandler
{
  [[NosPins shared] handle:challenge completion:completionHandler];
}

- (void)URLSession:(NSURLSession *)session
                          task:(NSURLSessionTask *)task
    willPerformHTTPRedirection:(NSHTTPURLResponse *)response
                    newRequest:(NSURLRequest *)request
             completionHandler:(void (^)(NSURLRequest *))completionHandler
{
  completionHandler(nil);
}

- (void)URLSession:(NSURLSession *)session
                        task:(NSURLSessionTask *)task
             didSendBodyData:(int64_t)bytesSent
              totalBytesSent:(int64_t)totalBytesSent
    totalBytesExpectedToSend:(int64_t)totalBytesExpectedToSend
{
  [[self delegateFor:task] URLRequest:task didSendDataWithProgress:totalBytesSent];
}

- (void)URLSession:(NSURLSession *)session
              dataTask:(NSURLSessionDataTask *)task
    didReceiveResponse:(NSURLResponse *)response
     completionHandler:(void (^)(NSURLSessionResponseDisposition))completionHandler
{
  [[self delegateFor:task] URLRequest:task didReceiveResponse:response];
  completionHandler(NSURLSessionResponseAllow);
}

- (void)URLSession:(NSURLSession *)session dataTask:(NSURLSessionDataTask *)task didReceiveData:(NSData *)data
{
  [[self delegateFor:task] URLRequest:task didReceiveData:data];
}

- (void)URLSession:(NSURLSession *)session task:(NSURLSessionTask *)task didCompleteWithError:(NSError *)error
{
  id<RCTURLRequestDelegate> d = [self delegateFor:task];
  [_lock lock];
  [_delegates removeObjectForKey:task];
  [_lock unlock];
  [d URLRequest:task didCompleteWithError:error];
}

@end
