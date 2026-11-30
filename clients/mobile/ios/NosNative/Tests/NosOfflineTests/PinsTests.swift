import Foundation
import XCTest
@testable import NosOffline

/// The pin is the SHA-256 of the certificate's SubjectPublicKeyInfo (as on
/// Android, KeyPinTest); the parser must give exactly those bytes. The
/// certificates are the Android tests' (one EC, one RSA); the expected SPKI
/// is what openssl extracts from them.
final class PinsTests: XCTestCase {
    let nas = Data(base64Encoded: "MIIBXzCCAQSgAwIBAgIUS2Xri095ZgS/taYNU8MUrfFaeB0wCgYIKoZIzj0EAwIwFDESMBAGA1UEAwwJbm9zLmxvY2FsMCAXDTI2MTEyNzExMDczNloYDzIxMjYxMTAzMTEwNzM2WjAUMRIwEAYDVQQDDAlub3MubG9jYWwwWTATBgcqhkjOPQIBBggqhkjOPQMBBwNCAAQXAzT5mhxr5k0EM2n7QBg0+6YdlmBchEv3oX/LMBqf63UbsXs7Vk3YLnRGi+gJ5Erjwc/DnKK7s5rGe/96RCc4ozIwMDAdBgNVHQ4EFgQU6ea81BcLR6fDjL8xZxaWvFCUj3AwDwYDVR0TAQH/BAUwAwEB/zAKBggqhkjOPQQDAgNJADBGAiEAmWTlR/iH6uRNmkxy4oz5mRHj+3iIxVhc/6jaSHJW0bcCIQDZcEqySsMcSxHOrSvhOKfnT6xa89jnCbPd0G2VyzYxwg==")!
    let nasSPKI = Data(base64Encoded: "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEFwM0+Zoca+ZNBDNp+0AYNPumHZZgXIRL96F/yzAan+t1G7F7O1ZN2C50RovoCeRK48HPw5yiu7Oaxnv/ekQnOA==")!
    let other = Data(base64Encoded: "MIIC6jCCAdKgAwIBAgIUFtNCJvTevZTKqGZWoiSMoLil8uIwDQYJKoZIhvcNAQELBQAwFDESMBAGA1UEAwwJbm9zLmxvY2FsMCAXDTI2MTEyNzExMDczNloYDzIxMjYxMTAzMTEwNzM2WjAUMRIwEAYDVQQDDAlub3MubG9jYWwwggEiMA0GCSqGSIb3DQEBAQUAA4IBDwAwggEKAoIBAQDAxy5RGPsepMrX9+y2KSL8VHMsUW4f+BdnrgZc5bgei5oxcdTEfHNiBhgqvoiHOjEfbWwGGptW9Ko+qGxc9DDOh6/qSd0OJXYtPJ7wCYEPMIwPIi49mbQS1iOnINGcheLaPRh8LM7XaSoZjVCGvMVV5yH+aaX0hx1RSXb2Wyl7HHCVn2TSH4w9iHUxPz0/z0L2Ns/0gG8ExHC6nrDrD7Y5E8maOKxQUhiz8hJOW0woPv0pxnlOEVmoso+6ntICYtTiEAMaxosXG7MnqjubhfN1LmGeGjE3haXhVJ/FEl95RTK9d4LneRrRY7jdt7XuMcaXXY/gengk0mL0el1NX23ZAgMBAAGjMjAwMB0GA1UdDgQWBBQdek2gJxj2efa3OV32nPKvC7gg1zAPBgNVHRMBAf8EBTADAQH/MA0GCSqGSIb3DQEBCwUAA4IBAQArAk0orEYrxSAGUJZFlXUdPWdCtVX0Rn4DTTAkSiksOcNu4RYHfP8shwzH7Cs/nGjUdye1dmhaGdrS3kYkF0ut9fipCa+FZtTuKK1VPPFoCP7Y0WISXsYjPu2V3VWl2fjpCzSS/a7yAzzE9H/7sdK6zrWuzLzNMaTAzjw/OEmEEXU8WJpfML8LxK5JKzIvCT0wG3Y6STWu500fTnTM0ZKMvCcMaS25voL1PKACX+T3c2RcJPZz6Jk6iqC2eW/1Y+xUemySIcehPqgl9vcFGdK9TeOhQpwbYkL5KoFt6YMVYq4sLJcl0iaOnytYWwE1oiJDCbgBYuFgZu7UFJpIxcRF")!
    let otherSPKI = Data(base64Encoded: "MIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEAwMcuURj7HqTK1/fstiki/FRzLFFuH/gXZ64GXOW4HouaMXHUxHxzYgYYKr6IhzoxH21sBhqbVvSqPqhsXPQwzoev6kndDiV2LTye8AmBDzCMDyIuPZm0EtYjpyDRnIXi2j0YfCzO12kqGY1QhrzFVech/mml9IcdUUl29lspexxwlZ9k0h+MPYh1MT89P89C9jbP9IBvBMRwup6w6w+2ORPJmjisUFIYs/ISTltMKD79KcZ5ThFZqLKPup7SAmLU4hADGsaLFxuzJ6o7m4XzdS5hnhoxN4Wl4VSfxRJfeUUyvXeC53ka0WO43be17jHGl12P4Hp4JNJi9HpdTV9t2QIDAQAB")!

    func testTheSPKIOfAnECAndAnRSACertificate() {
        XCTAssertEqual(subjectPublicKeyInfo(nas), nasSPKI)
        XCTAssertEqual(subjectPublicKeyInfo(other), otherSPKI)
    }

    func testGarbageIsNoKey() {
        XCTAssertNil(subjectPublicKeyInfo(Data()))
        XCTAssertNil(subjectPublicKeyInfo(Data([0x30, 0x82, 0xff])))
        XCTAssertNil(subjectPublicKeyInfo(nas.prefix(40)))
    }

    func testPinsAreNormalized() {
        XCTAssertEqual(normalizePin(" 01:EB a3 "), "01eba3")
    }
}
