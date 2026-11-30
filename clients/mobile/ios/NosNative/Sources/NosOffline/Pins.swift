import Foundation

/// "aa:BB cc" -> "aabbcc": how a pin from the pairing link is kept.
public func normalizePin(_ pin: String) -> String {
    pin.lowercased().filter { $0.isHexDigit }
}

/// The DER of the SubjectPublicKeyInfo of an X.509 certificate:
/// Certificate ::= SEQUENCE { tbsCertificate SEQUENCE { [0] version
/// OPTIONAL, serial, signature, issuer, validity, subject, spki, ... } }.
public func subjectPublicKeyInfo(_ der: Data) -> Data? {
    let b = [UInt8](der)
    // (header length, content length) of the element at i.
    func element(_ i: Int) -> (Int, Int)? {
        guard i + 1 < b.count else { return nil }
        let first = Int(b[i + 1])
        if first < 0x80 { return (2, first) }
        let n = first & 0x7f
        guard n >= 1, n <= 4, i + 1 + n < b.count else { return nil }
        var len = 0
        for k in 0..<n { len = len << 8 | Int(b[i + 2 + k]) }
        return (2 + n, len)
    }
    guard let (certHead, _) = element(0) else { return nil }
    let tbs = certHead
    guard let (tbsHead, _) = element(tbs) else { return nil }
    var i = tbs + tbsHead
    if i < b.count, b[i] == 0xA0, let (h, l) = element(i) { i += h + l } // version
    for _ in 0..<5 { // serial, signature, issuer, validity, subject
        guard let (h, l) = element(i) else { return nil }
        i += h + l
    }
    guard let (h, l) = element(i), i + h + l <= b.count else { return nil }
    return Data(b[i..<(i + h + l)])
}
