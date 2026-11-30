Pod::Spec.new do |s|
  s.name         = "NosNative"
  s.version      = "1.0.0"
  s.summary      = "NithronSync's native side on iOS: pinned-key trust, the pairing, files kept on the phone, camera upload."
  s.homepage     = "https://nos.nithron.com"
  s.license      = { :type => "AGPL-3.0" }
  s.author       = "Nithron"
  s.platforms    = { :ios => "15.1" }
  s.source       = { :path => "." }
  # Sources/NosOffline is also a Swift package (Package.swift), tested on its own.
  s.source_files = "Sources/NosOffline/**/*.swift", "ios/**/*.{swift,h,m,mm}"
  s.public_header_files = "ios/NosHTTPRequestHandler.h", "ios/NosNativeSetup.h"
  # The Nithron faces (UIAppFonts in Info.plist), copied into the app bundle.
  s.resources    = "../../assets/fonts/*.{otf,ttf}"
  s.swift_version = "5.9"
  s.frameworks   = "Photos", "BackgroundTasks", "Network", "Security"
  s.pod_target_xcconfig = { "DEFINES_MODULE" => "YES" }
  s.dependency "React-Core"
end
